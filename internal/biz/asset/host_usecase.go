// Copyright (c) 2026 DYCloud J.
//
// Permission is hereby granted, free of charge, to any person obtaining a copy of
// this software and associated documentation files (the "Software"), to deal in
// the Software without restriction, including without limitation the rights to
// use, copy, modify, merge, publish, distribute, sublicense, and/or sell copies of
// the Software, and to permit persons to whom the Software is furnished to do so,
// subject to the following conditions:
//
// The above copyright notice and this permission notice shall be included in all
// copies or substantial portions of the Software.
//
// THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
// IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY, FITNESS
// FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE AUTHORS OR
// COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER LIABILITY, WHETHER
// IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM, OUT OF OR IN
// CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE SOFTWARE.

package asset

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/aliyun/alibaba-cloud-sdk-go/sdk/requests"
	"github.com/aliyun/alibaba-cloud-sdk-go/services/ecs"
	"github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/common"
	"github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/common/profile"
	"github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/cvm/v20170312"
	"github.com/xuri/excelize/v2"
	"github.com/ydcloud-dy/opshub/pkg/collector"
	sshclient "github.com/ydcloud-dy/opshub/pkg/ssh"
	"github.com/ydcloud-dy/opshub/pkg/utils"
)

type HostUseCase struct {
	hostRepo       HostRepo
	credentialRepo CredentialRepo
	groupRepo      AssetGroupRepo
	cloudRepo      CloudAccountRepo
}

const (
	defaultAgentIntervalSeconds  = 30
	minAgentIntervalSeconds      = 10
	maxAgentIntervalSeconds      = 3600
	agentInstallTokenTTL         = 24 * time.Hour
	agentOfflineAfter            = 2 * time.Minute
	cloudHostAgentDisabledReason = "云主机仅支持SSH采集，不允许部署Agent"
)

func NewHostUseCase(hostRepo HostRepo, credentialRepo CredentialRepo, groupRepo AssetGroupRepo, cloudRepo CloudAccountRepo) *HostUseCase {
	return &HostUseCase{
		hostRepo:       hostRepo,
		credentialRepo: credentialRepo,
		groupRepo:      groupRepo,
		cloudRepo:      cloudRepo,
	}
}

func isCloudManagedHost(host *Host) bool {
	return host != nil && (host.Type == "cloud" || host.CloudProvider != "" || host.CloudInstanceID != "" || host.CloudAccountID > 0)
}

func isAgentSupportedHost(host *Host) bool {
	return !isCloudManagedHost(host)
}

func resetAgentState(host *Host) {
	host.AgentID = ""
	host.AgentVersion = ""
	host.AgentStatus = ""
	host.AgentLastSeen = nil
	host.AgentLastCollectAt = nil
	host.AgentTokenHash = ""
	host.AgentInstallTokenHash = ""
	host.AgentInstallTokenExpiresAt = nil
}

// Create 创建主机
func (uc *HostUseCase) Create(ctx context.Context, req *HostRequest) (*Host, error) {
	if err := uc.prepareInlinePasswordCredential(ctx, req); err != nil {
		return nil, err
	}
	host := req.ToModel()

	if err := uc.hostRepo.CreateOrUpdate(ctx, host); err != nil {
		return nil, err
	}

	return host, nil
}

// Update 更新主机
func (uc *HostUseCase) Update(ctx context.Context, req *HostRequest) error {
	host, err := uc.hostRepo.GetByID(ctx, req.ID)
	if err != nil {
		return fmt.Errorf("主机不存在")
	}

	// 检查IP是否被其他主机使用
	existHost, err := uc.hostRepo.GetByIP(ctx, req.IP)
	if err == nil && existHost != nil && existHost.ID != req.ID {
		return fmt.Errorf("IP地址 %s 已被其他主机使用", req.IP)
	}
	if err := uc.prepareInlinePasswordCredential(ctx, req); err != nil {
		return err
	}

	host.Name = req.Name
	host.GroupID = req.GroupID
	host.Type = req.Type
	host.CloudProvider = req.CloudProvider
	host.CloudInstanceID = req.CloudInstanceID
	host.CloudAccountID = req.CloudAccountID
	host.SSHUser = req.SSHUser
	host.IP = req.IP
	host.EIP = req.EIP
	host.Port = req.Port
	host.CredentialID = req.CredentialID
	host.Tags = req.Tags
	host.Description = req.Description
	if !isAgentSupportedHost(host) {
		resetAgentState(host)
	}

	return uc.hostRepo.Update(ctx, host)
}

func (uc *HostUseCase) prepareInlinePasswordCredential(ctx context.Context, req *HostRequest) error {
	if req == nil || req.CredentialID > 0 || strings.TrimSpace(req.SSHPassword) == "" {
		return nil
	}
	if req.IP != "" {
		if existing, err := uc.hostRepo.GetByIP(ctx, req.IP); err == nil && existing != nil && existing.ID != req.ID {
			return fmt.Errorf("IP地址 %s 已存在", req.IP)
		}
	}

	credential := &Credential{
		Name:        buildInlineHostCredentialName(req),
		Type:        "password",
		Username:    strings.TrimSpace(req.SSHUser),
		Password:    req.SSHPassword,
		Description: fmt.Sprintf("由主机 %s 快速创建", strings.TrimSpace(req.Name)),
	}
	if credential.Username == "" {
		credential.Username = "root"
	}
	if err := uc.credentialRepo.Create(ctx, credential); err != nil {
		return fmt.Errorf("创建主机凭据失败: %w", err)
	}
	req.CredentialID = credential.ID
	req.SSHPassword = ""
	return nil
}

func buildInlineHostCredentialName(req *HostRequest) string {
	hostName := strings.TrimSpace(req.Name)
	if hostName == "" {
		hostName = strings.TrimSpace(req.IP)
	}
	if hostName == "" {
		hostName = "主机"
	}
	ip := strings.TrimSpace(req.IP)
	name := fmt.Sprintf("%s SSH密码", hostName)
	if ip != "" && !strings.Contains(hostName, ip) {
		name = fmt.Sprintf("%s(%s) SSH密码", hostName, ip)
	}
	runes := []rune(name)
	if len(runes) > 100 {
		return string(runes[:100])
	}
	return name
}

// Delete 删除主机
func (uc *HostUseCase) Delete(ctx context.Context, id uint) error {
	return uc.hostRepo.Delete(ctx, id)
}

// GetByID 根据ID获取主机详情
func (uc *HostUseCase) GetByID(ctx context.Context, id uint) (*HostInfoVO, error) {
	host, err := uc.hostRepo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}

	vo := uc.toInfoVO(host)

	// 加载分组信息
	if host.GroupID > 0 && uc.groupRepo != nil {
		group, err := uc.groupRepo.GetByID(ctx, host.GroupID)
		if err == nil && group != nil {
			vo.GroupName = group.Name
		}
	}

	// 加载凭证信息
	if host.CredentialID > 0 && uc.credentialRepo != nil {
		credential, err := uc.credentialRepo.GetByID(ctx, host.CredentialID)
		if err == nil && credential != nil {
			vo.Credential = uc.toCredentialVO(credential)
		}
	}

	// 加载云账号名称
	if host.CloudAccountID > 0 && uc.cloudRepo != nil {
		if cloudAccount, err := uc.cloudRepo.GetByID(ctx, host.CloudAccountID); err == nil && cloudAccount != nil {
			vo.CloudAccountName = cloudAccount.Name
		}
	}

	return vo, nil
}

// List 分页查询主机列表
func (uc *HostUseCase) List(ctx context.Context, page, pageSize int, keyword string, groupID *uint, accessibleHostIDs []uint, status *int, collectMode, agentStatus, hostType string, cloudAccountID *uint) ([]*HostInfoVO, int64, error) {
	// 如果指定了分组ID，获取所有子孙分组ID
	var groupIDs []uint
	if groupID != nil && *groupID > 0 {
		groupIDs = append(groupIDs, *groupID)
		// 获取所有子孙分组ID
		descendantIDs, err := uc.groupRepo.GetDescendantIDs(ctx, *groupID)
		if err == nil {
			groupIDs = append(groupIDs, descendantIDs...)
		}
	}

	hosts, total, err := uc.hostRepo.List(ctx, page, pageSize, keyword, groupIDs, accessibleHostIDs, status, collectMode, agentStatus, hostType, cloudAccountID)
	if err != nil {
		return nil, 0, err
	}

	// 批量构建云账号ID -> 名称映射，避免 N+1 查询
	cloudAccountNameMap := make(map[uint]string)
	if uc.cloudRepo != nil {
		if accounts, accErr := uc.cloudRepo.GetAll(ctx); accErr == nil {
			for _, acc := range accounts {
				cloudAccountNameMap[acc.ID] = acc.Name
			}
		}
	}

	var vos []*HostInfoVO
	for _, host := range hosts {
		vo := uc.toInfoVO(host)
		if host.CloudAccountID > 0 {
			if accName, ok := cloudAccountNameMap[host.CloudAccountID]; ok {
				vo.CloudAccountName = accName
			}
		}

		// 加载分组信息
		if host.GroupID > 0 && uc.groupRepo != nil {
			group, err := uc.groupRepo.GetByID(ctx, host.GroupID)
			if err == nil && group != nil {
				vo.GroupName = group.Name
			}
		}

		// 加载凭证信息
		if host.CredentialID > 0 && uc.credentialRepo != nil {
			credential, err := uc.credentialRepo.GetByID(ctx, host.CredentialID)
			if err == nil && credential != nil {
				vo.Credential = uc.toCredentialVO(credential)
			}
		}

		vos = append(vos, vo)
	}

	return vos, total, nil
}

// toInfoVO 转换为InfoVO
func (uc *HostUseCase) toInfoVO(host *Host) *HostInfoVO {
	statusText := "未知"
	status := host.Status

	collectMode := "ssh"
	collectModeText := "SSH采集"
	agentSupported := isAgentSupportedHost(host)
	agentDisabledReason := ""
	agentStatus := host.AgentStatus
	agentStatusText := ""
	agentID := host.AgentID
	agentVersion := host.AgentVersion
	var agentLastSeen string
	var agentLastCollectAt string

	if !agentSupported {
		agentID = ""
		agentVersion = ""
		agentStatus = ""
		agentStatusText = "仅SSH采集"
		agentDisabledReason = cloudHostAgentDisabledReason
	} else if host.AgentID != "" {
		collectMode = "agent"
		collectModeText = "Agent采集"
		if agentStatus == "" {
			agentStatus = "offline"
		}
		if host.AgentLastSeen == nil || time.Since(*host.AgentLastSeen) > agentOfflineAfter {
			agentStatus = "offline"
			status = 0
		}
		switch agentStatus {
		case "online":
			agentStatusText = "Agent在线"
		case "pending":
			agentStatusText = "待安装"
		default:
			agentStatusText = "Agent离线"
		}
	} else if host.AgentInstallTokenHash != "" {
		collectMode = "agent_pending"
		collectModeText = "Agent待安装"
		agentStatus = "pending"
		agentStatusText = "待安装"
	}

	if agentSupported && host.AgentLastSeen != nil {
		agentLastSeen = host.AgentLastSeen.Format("2006-01-02 15:04:05")
	}
	if agentSupported && host.AgentLastCollectAt != nil {
		agentLastCollectAt = host.AgentLastCollectAt.Format("2006-01-02 15:04:05")
	}

	if status == 1 {
		statusText = "在线"
	} else if status == 0 {
		statusText = "离线"
	}

	typeText := "自建主机"
	if host.Type == "cloud" {
		typeText = "云主机"
	}

	var cloudProviderText string
	if host.CloudProvider != "" {
		switch host.CloudProvider {
		case "aliyun":
			cloudProviderText = "阿里云"
		case "tencent":
			cloudProviderText = "腾讯云"
		case "aws":
			cloudProviderText = "AWS"
		case "huawei":
			cloudProviderText = "华为云"
		case "jdcloud":
			cloudProviderText = "京东云"
		case "ucloud":
			cloudProviderText = "UCloud专有云"
		default:
			cloudProviderText = host.CloudProvider
		}
	}

	var tags []string
	if host.Tags != "" {
		tags = strings.Split(host.Tags, ",")
	}

	var lastSeen string
	if host.LastSeen != nil {
		lastSeen = host.LastSeen.Format("2006-01-02 15:04:05")
	}

	return &HostInfoVO{
		ID:                  host.ID,
		Name:                host.Name,
		GroupID:             host.GroupID,
		Type:                host.Type,
		TypeText:            typeText,
		CloudProvider:       host.CloudProvider,
		CloudProviderText:   cloudProviderText,
		CloudInstanceID:     host.CloudInstanceID,
		CloudAccountID:      host.CloudAccountID,
		SSHUser:             host.SSHUser,
		IP:                  host.IP,
		EIP:                 host.EIP,
		Port:                host.Port,
		CredentialID:        host.CredentialID,
		Tags:                tags,
		Description:         host.Description,
		Status:              status,
		StatusText:          statusText,
		LastSeen:            lastSeen,
		CollectMode:         collectMode,
		CollectModeText:     collectModeText,
		AgentSupported:      agentSupported,
		AgentDisabledReason: agentDisabledReason,
		AgentID:             agentID,
		AgentVersion:        agentVersion,
		AgentStatus:         agentStatus,
		AgentStatusText:     agentStatusText,
		AgentLastSeen:       agentLastSeen,
		AgentLastCollectAt:  agentLastCollectAt,
		OS:                  host.OS,
		Kernel:              host.Kernel,
		Arch:                host.Arch,
		CreateTime:          host.CreatedAt.Format("2006-01-02 15:04:05"),
		UpdateTime:          host.UpdatedAt.Format("2006-01-02 15:04:05"),
		// 扩展信息
		CPUCores:    host.CPUCores,
		CPUUsage:    host.CPUUsage,
		MemoryTotal: host.MemoryTotal,
		MemoryUsed:  host.MemoryUsed,
		MemoryUsage: host.MemoryUsage,
		DiskTotal:   host.DiskTotal,
		DiskUsed:    host.DiskUsed,
		DiskUsage:   host.DiskUsage,
		Uptime:      host.Uptime,
		Hostname:    host.Hostname,
	}
}

// CollectHostInfo 采集主机信息
func (uc *HostUseCase) CollectHostInfo(ctx context.Context, hostID uint) error {
	host, err := uc.hostRepo.GetByID(ctx, hostID)
	if err != nil {
		return fmt.Errorf("获取主机信息失败: %w", err)
	}

	agentSupported := isAgentSupportedHost(host)

	// 已安装Agent且最近在线时，资源信息由Agent持续上报，这里不再额外发起SSH连接。
	if agentSupported && host.AgentID != "" && host.AgentLastSeen != nil && time.Since(*host.AgentLastSeen) <= agentOfflineAfter {
		host.Status = 1
		host.AgentStatus = "online"
		return uc.hostRepo.Update(ctx, host)
	}

	// 如果没有配置凭证，无法连接
	if host.CredentialID == 0 {
		if agentSupported && host.AgentID != "" {
			host.Status = 0
			host.AgentStatus = "offline"
			_ = uc.hostRepo.Update(ctx, host)
			return fmt.Errorf("Agent已离线，且主机未配置SSH凭证")
		}
		return fmt.Errorf("主机未配置凭证")
	}

	// 获取凭证（解密后的）
	credential, err := uc.credentialRepo.GetByIDDecrypted(ctx, host.CredentialID)
	if err != nil {
		return fmt.Errorf("获取凭证失败: %w", err)
	}

	// 创建SSH客户端
	sshClient, err := uc.createSSHClient(host, credential)
	if err != nil {
		// 连接失败，更新主机状态为离线
		host.Status = 0
		uc.hostRepo.Update(ctx, host)
		return fmt.Errorf("创建SSH连接失败: %w", err)
	}
	defer sshClient.Close()

	// 创建采集器
	c := collector.NewCollector(sshClient)

	// 采集所有信息
	info, err := c.CollectAll()
	if err != nil {
		return fmt.Errorf("采集主机信息失败: %w", err)
	}

	// 更新主机信息
	now := time.Now()
	host.OS = info.OS
	host.Kernel = info.Kernel
	host.Arch = info.Arch
	// 使用Threads作为CPU核心数，因为这是总CPU数量
	host.CPUCores = info.CPU.Threads
	host.CPUUsage = info.CPU.Usage
	host.MemoryTotal = info.Memory.Total
	host.MemoryUsed = info.Memory.Used
	host.MemoryUsage = info.Memory.Usage
	host.Uptime = info.Uptime
	host.Hostname = info.Hostname
	host.Status = 1 // 在线
	host.LastSeen = &now

	// 计算磁盘总容量和使用量
	var diskTotal, diskUsed uint64
	if len(info.Disk) > 0 {
		for _, disk := range info.Disk {
			diskTotal += disk.Total
			diskUsed += disk.Used
		}
	}
	host.DiskTotal = diskTotal
	host.DiskUsed = diskUsed
	if diskTotal > 0 {
		host.DiskUsage = float64(diskUsed) / float64(diskTotal) * 100
	}

	// 保存CPU详细信息为JSON
	if cpuJSON, err := info.CPU.ToJSON(); err == nil {
		host.CPUInfo = cpuJSON
	}

	return uc.hostRepo.Update(ctx, host)
}

// createSSHClient 创建SSH客户端
func (uc *HostUseCase) createSSHClient(host *Host, credential *Credential) (*sshclient.Client, error) {
	var privateKey []byte

	// 检查凭证信息是否完整
	if credential.Type == "password" && credential.Password == "" {
		return nil, fmt.Errorf("凭证类型为密码认证，但未填写密码")
	}
	if credential.Type == "key" && credential.PrivateKey == "" {
		return nil, fmt.Errorf("凭证类型为密钥认证，但未填写私钥")
	}

	// 如果是密钥认证，需要解密私钥
	if credential.Type == "key" && credential.PrivateKey != "" {
		// 这里私钥是从数据库读取的加密数据，需要先解密
		// 但在credentialRepo中已经返回了解密后的数据
		// 实际上我们需要修改CredentialRepo的GetByID方法来返回解密后的数据
		// 或者在这里解密
		privateKey = []byte(credential.PrivateKey)
	}

	client, err := sshclient.NewClient(
		host.IP,
		host.Port,
		host.SSHUser,
		credential.Password,
		privateKey,
		credential.Passphrase,
	)
	if err != nil {
		return nil, fmt.Errorf("创建SSH客户端失败: %w", err)
	}

	return client, nil
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// TestConnection 测试主机连接
func (uc *HostUseCase) TestConnection(ctx context.Context, hostID uint) error {
	host, err := uc.hostRepo.GetByID(ctx, hostID)
	if err != nil {
		return fmt.Errorf("获取主机信息失败: %w", err)
	}

	// 如果没有配置凭证，无法连接
	if host.CredentialID == 0 {
		return fmt.Errorf("主机未配置凭证")
	}

	// 获取凭证（解密后的）
	credential, err := uc.credentialRepo.GetByIDDecrypted(ctx, host.CredentialID)
	if err != nil {
		return fmt.Errorf("获取凭证失败: %w", err)
	}

	// 创建SSH客户端
	sshClient, err := uc.createSSHClient(host, credential)
	if err != nil {
		return fmt.Errorf("创建SSH连接失败: %w", err)
	}
	defer sshClient.Close()

	// 测试连接
	if err := sshClient.TestConnection(); err != nil {
		return fmt.Errorf("连接测试失败: %w", err)
	}

	return nil
}

// BatchCollectHostInfo 批量采集主机信息
func (uc *HostUseCase) BatchCollectHostInfo(ctx context.Context, hostIDs []uint) error {
	for _, hostID := range hostIDs {
		// 采集失败时继续处理其他主机
		_ = uc.CollectHostInfo(ctx, hostID)
	}
	return nil
}

// BatchDelete 批量删除主机
func (uc *HostUseCase) BatchDelete(ctx context.Context, hostIDs []uint) error {
	for _, hostID := range hostIDs {
		if err := uc.hostRepo.Delete(ctx, hostID); err != nil {
			return fmt.Errorf("删除主机 %d 失败: %w", hostID, err)
		}
	}
	return nil
}

// CreateAgentInstallCommand 为指定主机生成一次性的Agent安装命令
func (uc *HostUseCase) CreateAgentInstallCommand(ctx context.Context, hostID uint, serverURL string, interval int) (*AgentInstallCommandVO, error) {
	host, err := uc.hostRepo.GetByID(ctx, hostID)
	if err != nil {
		return nil, fmt.Errorf("主机不存在")
	}
	if !isAgentSupportedHost(host) {
		resetAgentState(host)
		_ = uc.hostRepo.Update(ctx, host)
		return nil, fmt.Errorf(cloudHostAgentDisabledReason)
	}

	interval = normalizeAgentInterval(interval)

	enrollmentToken, err := generateSecureToken(32)
	if err != nil {
		return nil, fmt.Errorf("生成Agent安装令牌失败: %w", err)
	}

	expiresAt := time.Now().Add(agentInstallTokenTTL)
	host.AgentInstallTokenHash = hashSecret(enrollmentToken)
	host.AgentInstallTokenExpiresAt = &expiresAt
	if host.AgentID == "" {
		host.AgentStatus = "pending"
	}

	if err := uc.hostRepo.Update(ctx, host); err != nil {
		return nil, fmt.Errorf("保存Agent安装令牌失败: %w", err)
	}

	serverURL = strings.TrimRight(serverURL, "/")
	scriptURL := fmt.Sprintf(
		"%s/api/v1/public/agents/install.sh?token=%s&server=%s&interval=%d",
		serverURL,
		url.QueryEscape(enrollmentToken),
		url.QueryEscape(serverURL),
		interval,
	)

	return &AgentInstallCommandVO{
		Command:         fmt.Sprintf("curl -fsSL %q | sudo bash", scriptURL),
		ScriptURL:       scriptURL,
		EnrollmentToken: enrollmentToken,
		ExpiresAt:       expiresAt.Format("2006-01-02 15:04:05"),
		Interval:        interval,
	}, nil
}

// InstallAgentViaSSH 通过主机已配置的SSH凭证一键安装Agent
func (uc *HostUseCase) InstallAgentViaSSH(ctx context.Context, hostID uint, serverURL string, interval int) (*AgentInstallResultVO, error) {
	host, err := uc.hostRepo.GetByID(ctx, hostID)
	if err != nil {
		return nil, fmt.Errorf("主机不存在")
	}

	result := &AgentInstallResultVO{
		HostID:   host.ID,
		HostName: host.Name,
		IP:       host.IP,
		Success:  false,
	}

	if !isAgentSupportedHost(host) {
		resetAgentState(host)
		_ = uc.hostRepo.Update(ctx, host)
		result.Message = cloudHostAgentDisabledReason
		return result, nil
	}

	if host.CredentialID == 0 {
		result.Message = "主机未配置SSH凭证，无法一键安装"
		return result, nil
	}

	credential, err := uc.credentialRepo.GetByIDDecrypted(ctx, host.CredentialID)
	if err != nil {
		result.Message = "获取SSH凭证失败: " + err.Error()
		return result, nil
	}

	command, err := uc.CreateAgentInstallCommand(ctx, hostID, serverURL, interval)
	if err != nil {
		return nil, err
	}
	result.Command = command

	sshClient, err := uc.createSSHClient(host, credential)
	if err != nil {
		result.Message = "SSH连接失败: " + err.Error()
		return result, nil
	}
	defer sshClient.Close()

	output, err := sshClient.ExecuteWithTimeout(buildAgentSSHInstallCommand(command.ScriptURL), 3*time.Minute)
	result.Output = trimAgentInstallOutput(output)
	if err != nil {
		result.Message = "远程安装失败: " + err.Error()
		return result, nil
	}

	result.Success = true
	result.Message = "安装命令已执行，等待Agent注册并上报心跳"
	return result, nil
}

// RevokeAgent 解除主机与Agent的绑定，并清理安装令牌
func (uc *HostUseCase) RevokeAgent(ctx context.Context, hostID uint) error {
	host, err := uc.hostRepo.GetByID(ctx, hostID)
	if err != nil {
		return fmt.Errorf("主机不存在")
	}

	resetAgentState(host)
	return uc.hostRepo.Update(ctx, host)
}

// RegisterAgent 使用安装令牌完成Agent首次注册
func (uc *HostUseCase) RegisterAgent(ctx context.Context, req *AgentRegisterRequest) (*AgentRegisterResponse, error) {
	host, err := uc.hostRepo.GetByAgentInstallTokenHash(ctx, hashSecret(req.EnrollmentToken))
	if err != nil {
		return nil, fmt.Errorf("Agent安装令牌无效或已过期")
	}
	if !isAgentSupportedHost(host) {
		resetAgentState(host)
		_ = uc.hostRepo.Update(ctx, host)
		return nil, fmt.Errorf(cloudHostAgentDisabledReason)
	}

	agentID, err := generateAgentID()
	if err != nil {
		return nil, fmt.Errorf("生成Agent ID失败: %w", err)
	}
	agentToken, err := generateSecureToken(32)
	if err != nil {
		return nil, fmt.Errorf("生成Agent认证令牌失败: %w", err)
	}

	now := time.Now()
	host.AgentID = agentID
	host.AgentTokenHash = hashSecret(agentToken)
	host.AgentVersion = req.Version
	host.AgentStatus = "online"
	host.AgentLastSeen = &now
	host.AgentInstallTokenHash = ""
	host.AgentInstallTokenExpiresAt = nil
	host.Status = 1
	host.LastSeen = &now
	if req.Hostname != "" {
		host.Hostname = req.Hostname
	}
	if req.OS != "" {
		host.OS = req.OS
	}
	if req.Kernel != "" {
		host.Kernel = req.Kernel
	}
	if req.Arch != "" {
		host.Arch = req.Arch
	}

	if err := uc.hostRepo.Update(ctx, host); err != nil {
		return nil, fmt.Errorf("保存Agent注册信息失败: %w", err)
	}

	return &AgentRegisterResponse{
		AgentID:    agentID,
		AgentToken: agentToken,
		HostID:     host.ID,
		Interval:   defaultAgentIntervalSeconds,
	}, nil
}

// HeartbeatAgent 更新Agent心跳
func (uc *HostUseCase) HeartbeatAgent(ctx context.Context, req *AgentHeartbeatRequest) error {
	host, err := uc.authenticateAgent(ctx, req.AgentID, req.AgentToken)
	if err != nil {
		return err
	}

	now := time.Now()
	host.AgentStatus = "online"
	host.AgentLastSeen = &now
	host.LastSeen = &now
	host.Status = 1
	if req.Version != "" {
		host.AgentVersion = req.Version
	}
	if req.Hostname != "" {
		host.Hostname = req.Hostname
	}
	return uc.hostRepo.Update(ctx, host)
}

// ReportAgentMetrics 保存Agent上报的主机资源信息
func (uc *HostUseCase) ReportAgentMetrics(ctx context.Context, req *AgentMetricsRequest) error {
	host, err := uc.authenticateAgent(ctx, req.AgentID, req.AgentToken)
	if err != nil {
		return err
	}

	now := time.Now()
	host.AgentStatus = "online"
	host.AgentLastSeen = &now
	host.AgentLastCollectAt = &now
	host.LastSeen = &now
	host.Status = 1
	if req.Version != "" {
		host.AgentVersion = req.Version
	}
	if req.Hostname != "" {
		host.Hostname = req.Hostname
	}
	if req.OS != "" {
		host.OS = req.OS
	}
	if req.Kernel != "" {
		host.Kernel = req.Kernel
	}
	if req.Arch != "" {
		host.Arch = req.Arch
	}
	if req.CPUCores > 0 {
		host.CPUCores = req.CPUCores
	}
	host.CPUUsage = req.CPUUsage
	host.MemoryTotal = req.MemoryTotal
	host.MemoryUsed = req.MemoryUsed
	host.MemoryUsage = req.MemoryUsage
	host.DiskTotal = req.DiskTotal
	host.DiskUsed = req.DiskUsed
	host.DiskUsage = req.DiskUsage
	host.Uptime = req.Uptime

	if host.MemoryUsage == 0 && req.MemoryTotal > 0 {
		host.MemoryUsage = float64(req.MemoryUsed) / float64(req.MemoryTotal) * 100
	}
	if host.DiskUsage == 0 && req.DiskTotal > 0 {
		host.DiskUsage = float64(req.DiskUsed) / float64(req.DiskTotal) * 100
	}

	return uc.hostRepo.Update(ctx, host)
}

func (uc *HostUseCase) authenticateAgent(ctx context.Context, agentID, agentToken string) (*Host, error) {
	if agentID == "" || agentToken == "" {
		return nil, fmt.Errorf("Agent认证信息不能为空")
	}

	host, err := uc.hostRepo.GetByAgentID(ctx, agentID)
	if err != nil {
		return nil, fmt.Errorf("Agent不存在")
	}
	if host.AgentTokenHash == "" {
		return nil, fmt.Errorf("Agent未初始化认证令牌")
	}
	if !isAgentSupportedHost(host) {
		resetAgentState(host)
		_ = uc.hostRepo.Update(ctx, host)
		return nil, fmt.Errorf(cloudHostAgentDisabledReason)
	}

	expected := []byte(host.AgentTokenHash)
	actual := []byte(hashSecret(agentToken))
	if subtle.ConstantTimeCompare(expected, actual) != 1 {
		return nil, fmt.Errorf("Agent认证失败")
	}
	return host, nil
}

func generateAgentID() (string, error) {
	token, err := generateSecureToken(18)
	if err != nil {
		return "", err
	}
	return "agt_" + strings.TrimRight(token, "="), nil
}

func generateSecureToken(size int) (string, error) {
	buf := make([]byte, size)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

func hashSecret(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}

func normalizeAgentInterval(interval int) int {
	if interval <= 0 {
		return defaultAgentIntervalSeconds
	}
	if interval < minAgentIntervalSeconds {
		return minAgentIntervalSeconds
	}
	if interval > maxAgentIntervalSeconds {
		return maxAgentIntervalSeconds
	}
	return interval
}

func buildAgentSSHInstallCommand(scriptURL string) string {
	script := fmt.Sprintf(`set -euo pipefail
install_url=%s
if [ "$(id -u)" -eq 0 ]; then
  curl -fsSL "$install_url" | bash
elif command -v sudo >/dev/null 2>&1; then
  curl -fsSL "$install_url" | sudo -n bash
else
  echo "当前用户不是root且未安装sudo，无法自动安装OpsHub Agent" >&2
  exit 1
fi`, shellQuote(scriptURL))
	return "bash -lc " + shellQuote(script)
}

func shellQuote(value string) string {
	if value == "" {
		return "''"
	}
	return "'" + strings.ReplaceAll(value, "'", "'\"'\"'") + "'"
}

func trimAgentInstallOutput(output string) string {
	output = strings.TrimSpace(output)
	if len(output) <= 4000 {
		return output
	}
	return output[len(output)-4000:]
}

// toCredentialVO 转换为CredentialVO
func (uc *HostUseCase) toCredentialVO(credential *Credential) *CredentialVO {
	typeText := "密码"
	if credential.Type == "key" {
		typeText = "密钥"
	}

	return &CredentialVO{
		ID:          credential.ID,
		Name:        credential.Name,
		Type:        credential.Type,
		TypeText:    typeText,
		Username:    credential.Username,
		Description: credential.Description,
		CreateTime:  credential.CreatedAt.Format("2006-01-02 15:04:05"),
	}
}

// GetCredentialRepo 获取凭证Repo（用于终端功能）
func (uc *HostUseCase) GetCredentialRepo() CredentialRepo {
	return uc.credentialRepo
}

// GetByIDDecrypted 根据ID获取凭证（解密后的，用于编辑时回显）
func (uc *CredentialUseCase) GetByIDDecrypted(ctx context.Context, id uint) (*Credential, error) {
	credential, err := uc.repo.GetByIDDecrypted(ctx, id)
	if err != nil {
		return nil, err
	}

	return credential, nil
}

// CredentialUseCase 凭证用例
type CredentialUseCase struct {
	repo     CredentialRepo
	hostRepo HostRepo
}

func NewCredentialUseCase(repo CredentialRepo, hostRepo HostRepo) *CredentialUseCase {
	return &CredentialUseCase{
		repo:     repo,
		hostRepo: hostRepo,
	}
}

// Create 创建凭证
func (uc *CredentialUseCase) Create(ctx context.Context, req *CredentialRequest) (*Credential, error) {
	credential := req.ToModel()

	if err := uc.repo.Create(ctx, credential); err != nil {
		return nil, err
	}

	return credential, nil
}

// Update 更新凭证
func (uc *CredentialUseCase) Update(ctx context.Context, req *CredentialRequest) error {
	credential, err := uc.repo.GetByID(ctx, req.ID)
	if err != nil {
		return fmt.Errorf("凭证不存在")
	}

	credential.Name = req.Name
	credential.Type = req.Type
	credential.Username = req.Username
	credential.Description = req.Description

	// 如果提供了新的密码或私钥，更新它们
	if req.Password != "" {
		credential.Password = req.Password
	}
	if req.PrivateKey != "" {
		credential.PrivateKey = req.PrivateKey
	}
	if req.Passphrase != "" {
		credential.Passphrase = req.Passphrase
	}

	return uc.repo.Update(ctx, credential)
}

// Delete 删除凭证
func (uc *CredentialUseCase) Delete(ctx context.Context, id uint) error {
	return uc.repo.Delete(ctx, id)
}

// GetByID 根据ID获取凭证
func (uc *CredentialUseCase) GetByID(ctx context.Context, id uint) (*Credential, error) {
	return uc.repo.GetByID(ctx, id)
}

// List 分页查询凭证列表
func (uc *CredentialUseCase) List(ctx context.Context, page, pageSize int, keyword string) ([]*CredentialVO, int64, error) {
	credentials, total, err := uc.repo.List(ctx, page, pageSize, keyword)
	if err != nil {
		return nil, 0, err
	}

	var vos []*CredentialVO
	for _, cred := range credentials {
		typeText := "密码"
		if cred.Type == "key" {
			typeText = "密钥"
		}

		// 统计使用该凭证的主机数量
		usedCount, _ := uc.hostRepo.CountByCredentialID(ctx, cred.ID)

		vo := &CredentialVO{
			ID:          cred.ID,
			Name:        cred.Name,
			Type:        cred.Type,
			TypeText:    typeText,
			Username:    cred.Username,
			Description: cred.Description,
			CreateTime:  cred.CreatedAt.Format("2006-01-02 15:04:05"),
			HostCount:   usedCount,
		}
		vos = append(vos, vo)
	}

	return vos, total, nil
}

// GetAll 获取所有凭证（用于下拉选择）
func (uc *CredentialUseCase) GetAll(ctx context.Context) ([]*CredentialVO, error) {
	credentials, err := uc.repo.GetAll(ctx)
	if err != nil {
		return nil, err
	}

	var vos []*CredentialVO
	for _, cred := range credentials {
		typeText := "密码"
		if cred.Type == "key" {
			typeText = "密钥"
		}

		// 统计使用该凭证的主机数量
		usedCount, _ := uc.hostRepo.CountByCredentialID(ctx, cred.ID)

		vo := &CredentialVO{
			ID:          cred.ID,
			Name:        cred.Name,
			Type:        cred.Type,
			TypeText:    typeText,
			Username:    cred.Username,
			Description: cred.Description,
			CreateTime:  cred.CreatedAt.Format("2006-01-02 15:04:05"),
			HostCount:   usedCount,
		}
		vos = append(vos, vo)
	}

	return vos, nil
}

// CloudAccountUseCase 云平台账号用例
type CloudAccountUseCase struct {
	repo CloudAccountRepo
}

func NewCloudAccountUseCase(repo CloudAccountRepo) *CloudAccountUseCase {
	return &CloudAccountUseCase{repo: repo}
}

// Create 创建云平台账号
func (uc *CloudAccountUseCase) Create(ctx context.Context, req *CloudAccountRequest) (*CloudAccount, error) {
	// 创建时必须提供 AccessKey 和 SecretKey
	if req.AccessKey == "" {
		return nil, fmt.Errorf("AccessKey 不能为空")
	}
	if req.SecretKey == "" {
		return nil, fmt.Errorf("SecretKey 不能为空")
	}

	account := req.ToModel()

	if err := uc.repo.Create(ctx, account); err != nil {
		return nil, err
	}

	return account, nil
}

// Update 更新云平台账号
func (uc *CloudAccountUseCase) Update(ctx context.Context, req *CloudAccountRequest) error {
	account, err := uc.repo.GetByID(ctx, req.ID)
	if err != nil {
		return fmt.Errorf("云平台账号不存在")
	}

	account.Name = req.Name
	account.Provider = req.Provider
	// 只有提供了新的值才更新 AccessKey 和 SecretKey
	if req.AccessKey != "" {
		account.AccessKey = req.AccessKey
	}
	if req.SecretKey != "" {
		account.SecretKey = req.SecretKey
	}
	account.BaseURL = req.BaseURL
	account.Region = req.Region
	account.Description = req.Description
	account.Status = req.Status

	return uc.repo.Update(ctx, account)
}

// Delete 删除云平台账号
func (uc *CloudAccountUseCase) Delete(ctx context.Context, id uint) error {
	return uc.repo.Delete(ctx, id)
}

// GetByID 根据ID获取云平台账号
func (uc *CloudAccountUseCase) GetByID(ctx context.Context, id uint) (*CloudAccount, error) {
	return uc.repo.GetByID(ctx, id)
}

// List 分页查询云平台账号列表
func (uc *CloudAccountUseCase) List(ctx context.Context, page, pageSize int) ([]*CloudAccountVO, int64, error) {
	accounts, total, err := uc.repo.List(ctx, page, pageSize)
	if err != nil {
		return nil, 0, err
	}

	var vos []*CloudAccountVO
	for _, acc := range accounts {
		vo := uc.toVO(acc)
		vos = append(vos, vo)
	}

	return vos, total, nil
}

// GetAll 获取所有启用的云平台账号
func (uc *CloudAccountUseCase) GetAll(ctx context.Context) ([]*CloudAccountVO, error) {
	accounts, err := uc.repo.GetAll(ctx)
	if err != nil {
		return nil, err
	}

	var vos []*CloudAccountVO
	for _, acc := range accounts {
		vo := uc.toVO(acc)
		vos = append(vos, vo)
	}

	return vos, nil
}

// GetRegions 获取云平台的区域列表
func (uc *CloudAccountUseCase) GetRegions(ctx context.Context, accountID uint) ([]*CloudRegionVO, error) {
	account, err := uc.repo.GetByID(ctx, accountID)
	if err != nil {
		return nil, fmt.Errorf("云平台账号不存在")
	}

	// 根据不同的云厂商调用不同的SDK获取区域列表
	var regions []CloudRegion

	switch account.Provider {
	case "aliyun":
		regions, err = uc.listAliyunRegions(account)
	case "tencent":
		regions, err = uc.listTencentRegions(account)
	case "jdcloud":
		regions, err = uc.listJDCloudRegions(account)
	case "ucloud":
		regions, err = uc.listUCloudRegions(account)
	default:
		return nil, fmt.Errorf("暂不支持该云平台")
	}

	if err != nil {
		return nil, fmt.Errorf("获取区域列表失败: %w", err)
	}

	// 转换为VO
	var vos []*CloudRegionVO
	for _, region := range regions {
		vos = append(vos, &CloudRegionVO{
			Value: region.Value,
			Label: region.Label,
		})
	}

	return vos, nil
}

// GetInstances 获取云平台的实例列表
func (uc *CloudAccountUseCase) GetInstances(ctx context.Context, accountID uint, region string, hostUseCase *HostUseCase) ([]*CloudInstanceVO, error) {
	account, err := uc.repo.GetByID(ctx, accountID)
	if err != nil {
		return nil, fmt.Errorf("云平台账号不存在")
	}

	// 非 UCloud 厂商需要明确指定区域
	if account.Provider != "ucloud" && strings.TrimSpace(region) == "" {
		return nil, fmt.Errorf("请指定区域")
	}

	// 根据不同的云厂商调用不同的SDK获取实例列表
	var instances []CloudInstance

	switch account.Provider {
	case "aliyun":
		instances, err = uc.listAliyunInstances(account, region)
	case "tencent":
		instances, err = uc.listTencentInstances(account, region)
	case "ucloud":
		instances, err = uc.listUCloudInstances(account, region)
	default:
		return nil, fmt.Errorf("暂不支持该云平台")
	}

	if err != nil {
		return nil, fmt.Errorf("获取云主机列表失败: %w", err)
	}

	// 转换为VO并标记是否已导入主机管理
	var vos []*CloudInstanceVO
	for _, inst := range instances {
		imported := false
		if hostUseCase != nil && hostUseCase.hostRepo != nil {
			if existing, findErr := hostUseCase.hostRepo.GetByCloudInstanceID(ctx, inst.InstanceID); findErr == nil && existing != nil {
				imported = true
			} else if inst.PrivateIP != "" {
				if existing, findErr := hostUseCase.hostRepo.GetByIP(ctx, inst.PrivateIP); findErr == nil && existing != nil {
					imported = true
				}
			} else if inst.PublicIP != "" {
				if existing, findErr := hostUseCase.hostRepo.GetByIP(ctx, inst.PublicIP); findErr == nil && existing != nil {
					imported = true
				}
			}
		}
		vos = append(vos, &CloudInstanceVO{
			InstanceID:  inst.InstanceID,
			Name:        inst.Name,
			Hostname:    inst.Hostname,
			PublicIP:    inst.PublicIP,
			PrivateIP:   inst.PrivateIP,
			OS:          inst.OS,
			Arch:        inst.Arch,
			Status:      inst.Status,
			Region:      inst.Region,
			Zone:        inst.Zone,
			CPU:         inst.CPU,
			MemoryMB:    inst.MemoryMB,
			DiskGB:      inst.DiskGB,
			Tag:         inst.Tag,
			ProjectName: inst.ProjectName,
			MachineType: inst.MachineType,
			Remark:      inst.Remark,
			Imported:    imported,
		})
	}

	return vos, nil
}

// toVO 转换为VO
func (uc *CloudAccountUseCase) toVO(account *CloudAccount) *CloudAccountVO {
	providerText := "阿里云"
	switch account.Provider {
	case "tencent":
		providerText = "腾讯云"
	case "aws":
		providerText = "AWS"
	case "huawei":
		providerText = "华为云"
	case "ucloud":
		providerText = "UCloud (专有云/公有云)"
	}

	desc := account.Description
	rePwd := regexp.MustCompile(`(?i)\s*[\(（]?密码[:：][^\)）\n\r]*[\)）]?`)
	if rePwd.MatchString(desc) {
		cleanDesc := strings.TrimSpace(rePwd.ReplaceAllString(desc, ""))
		// 异步消除历史遗留的数据库中存储的密码
		go func(id uint, newDesc string) {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if a, err := uc.repo.GetByID(ctx, id); err == nil && a != nil {
				a.Description = newDesc
				_ = uc.repo.Update(ctx, a)
			}
		}(account.ID, cleanDesc)
		desc = cleanDesc
	}

	return &CloudAccountVO{
		ID:           account.ID,
		Name:         account.Name,
		Provider:     account.Provider,
		ProviderText: providerText,
		BaseURL:      account.BaseURL,
		Region:       account.Region,
		Description:  desc,
		Status:       account.Status,
		CreateTime:   account.CreatedAt.Format("2006-01-02 15:04:05"),
	}
}

// ImportFromCloud 从云平台导入主机
func (uc *CloudAccountUseCase) ImportFromCloud(ctx context.Context, req *CloudImportRequest, hostUseCase *HostUseCase) error {
	account, err := uc.repo.GetByID(ctx, req.AccountID)
	if err != nil {
		return fmt.Errorf("云平台账号不存在")
	}

	if account.Provider != "ucloud" && strings.TrimSpace(req.Region) == "" {
		return fmt.Errorf("请指定区域")
	}

	var instances []CloudInstance

	switch account.Provider {
	case "aliyun":
		instances, err = uc.listAliyunInstances(account, req.Region)
	case "tencent":
		instances, err = uc.listTencentInstances(account, req.Region)
	case "ucloud":
		instances, err = uc.listUCloudInstances(account, req.Region)
	default:
		return fmt.Errorf("暂不支持该云平台")
	}

	if err != nil {
		return fmt.Errorf("获取云主机列表失败: %w", err)
	}

	// 过滤出需要导入的实例
	targetInstances := make([]CloudInstance, 0, len(instances))
	for _, instance := range instances {
		if len(req.InstanceIDs) > 0 && !utils.Contains(req.InstanceIDs, instance.InstanceID) {
			continue
		}
		targetInstances = append(targetInstances, instance)
	}

	res := uc.upsertCloudInstances(ctx, account, req.GroupID, targetInstances, hostUseCase)
	if len(res.Errors) > 0 {
		return fmt.Errorf("导入完成，成功 %d 个，失败 %d 个: %s", res.SyncedCount, res.FailedCount, strings.Join(res.Errors, "; "))
	}

	return nil
}

// CloudInstance 云主机实例
type CloudInstance struct {
	InstanceID  string
	Name        string
	Hostname    string
	PublicIP    string
	PrivateIP   string
	OS          string
	Arch        string
	Status      string
	Region      string
	Zone        string
	CPU         int
	MemoryMB    int
	DiskGB      int
	Tag         string
	ProjectName string
	MachineType string
	Remark      string
}

// CloudRegion 云区域
type CloudRegion struct {
	Value string
	Label string
}

// listAliyunRegions 获取阿里云区域列表
func (uc *CloudAccountUseCase) listAliyunRegions(account *CloudAccount) ([]CloudRegion, error) {
	// 使用杭州区域创建客户端（DescribeRegions API 可以使用任意区域）
	client, err := ecs.NewClientWithAccessKey(
		"cn-hangzhou",
		account.AccessKey,
		account.SecretKey,
	)
	if err != nil {
		return nil, fmt.Errorf("创建阿里云客户端失败: %w", err)
	}

	// 创建 DescribeRegions 请求
	request := ecs.CreateDescribeRegionsRequest()
	request.Scheme = "https"

	// 调用 API
	response, err := client.DescribeRegions(request)
	if err != nil {
		return nil, fmt.Errorf("获取阿里云区域列表失败: %w", err)
	}

	// 转换为 CloudRegion 格式
	var regions []CloudRegion
	for _, region := range response.Regions.Region {
		// 只返回可用的区域
		if region.LocalName != "" && region.RegionId != "" {
			regions = append(regions, CloudRegion{
				Value: region.RegionId,
				Label: fmt.Sprintf("%s (%s)", region.LocalName, region.RegionId),
			})
		}
	}

	return regions, nil
}

// listTencentRegions 获取腾讯云区域列表
func (uc *CloudAccountUseCase) listTencentRegions(account *CloudAccount) ([]CloudRegion, error) {
	// 创建腾讯云客户端
	cred := common.NewCredential(account.AccessKey, account.SecretKey)
	cpf := profile.NewClientProfile()
	cpf.HttpProfile.Endpoint = "cvm.tencentcloudapi.com"

	// 使用默认区域 ap-guangzhou 来查询区域列表
	client, err := v20170312.NewClient(cred, "ap-guangzhou", cpf)
	if err != nil {
		return nil, fmt.Errorf("创建腾讯云客户端失败: %w", err)
	}

	// DescribeRegions 请求
	request := v20170312.NewDescribeRegionsRequest()

	response, err := client.DescribeRegions(request)
	if err != nil {
		return nil, fmt.Errorf("获取腾讯云区域列表失败: %w", err)
	}

	var regions []CloudRegion
	if response.Response.RegionSet != nil {
		for _, region := range response.Response.RegionSet {
			regionName := ""
			if region.RegionName != nil {
				regionName = *region.RegionName
			}
			regionID := ""
			if region.Region != nil {
				regionID = *region.Region
			}

			// 只返回可用的区域
			if region.RegionState != nil && *region.RegionState == "AVAILABLE" {
				regions = append(regions, CloudRegion{
					Value: regionID,
					Label: regionName,
				})
			}
		}
	}

	return regions, nil
}

// listJDCloudRegions 获取京东云区域列表
func (uc *CloudAccountUseCase) listJDCloudRegions(account *CloudAccount) ([]CloudRegion, error) {
	// 京东云区域列表
	return []CloudRegion{
		{Value: "cn-north-1", Label: "华北-北京"},
		{Value: "cn-east-1", Label: "华东-宿迁"},
		{Value: "cn-south-1", Label: "华南-广州"},
		{Value: "cn-southwest-1", Label: "西南-成都"},
		{Value: "ap-southeast-1", Label: "中国香港"},
	}, nil
}

// listAliyunInstances 获取阿里云实例列表
func (uc *CloudAccountUseCase) listAliyunInstances(account *CloudAccount, region string) ([]CloudInstance, error) {
	// 创建ECS客户端
	client, err := ecs.NewClientWithAccessKey(
		region,
		account.AccessKey,
		account.SecretKey,
	)
	if err != nil {
		return nil, fmt.Errorf("创建阿里云客户端失败: %w", err)
	}

	var allInstances []CloudInstance
	pageSize := 100
	pageNumber := 1

	for {
		// 创建请求
		request := ecs.CreateDescribeInstancesRequest()
		request.Scheme = "https"
		request.PageSize = requests.NewInteger(pageSize)
		request.PageNumber = requests.NewInteger(pageNumber)

		// 发送请求
		response, err := client.DescribeInstances(request)
		if err != nil {
			return nil, fmt.Errorf("获取阿里云实例失败: %w", err)
		}

		// 转换结果
		for _, instance := range response.Instances.Instance {
			var publicIP, privateIP string
			if len(instance.PublicIpAddress.IpAddress) > 0 {
				publicIP = instance.PublicIpAddress.IpAddress[0]
			} else if instance.EipAddress.IpAddress != "" {
				publicIP = instance.EipAddress.IpAddress
			}
			if len(instance.InnerIpAddress.IpAddress) > 0 {
				privateIP = instance.InnerIpAddress.IpAddress[0]
			} else if len(instance.VpcAttributes.PrivateIpAddress.IpAddress) > 0 {
				privateIP = instance.VpcAttributes.PrivateIpAddress.IpAddress[0]
			}
			instRegion := instance.RegionId
			if instRegion == "" {
				instRegion = region
			}

			allInstances = append(allInstances, CloudInstance{
				InstanceID:  instance.InstanceId,
				Name:        instance.InstanceName,
				Hostname:    instance.HostName,
				PublicIP:    publicIP,
				PrivateIP:   privateIP,
				OS:          instance.OSName,
				Status:      instance.Status,
				Region:      instRegion,
				Zone:        instance.ZoneId,
				CPU:         instance.Cpu,
				MemoryMB:    instance.Memory,
				MachineType: instance.InstanceType,
				Remark:      instance.Description,
			})
		}

		// 检查是否还有更多页
		totalCount := int(response.TotalCount)
		if len(allInstances) >= totalCount || pageNumber*pageSize >= totalCount {
			break
		}
		pageNumber++

		// 最多获取10页（1000条）
		if pageNumber > 10 {
			break
		}
	}

	return allInstances, nil
}

// listTencentInstances 获取腾讯云实例列表
func (uc *CloudAccountUseCase) listTencentInstances(account *CloudAccount, region string) ([]CloudInstance, error) {
	// 创建腾讯云CVM客户端
	cred := common.NewCredential(account.AccessKey, account.SecretKey)
	cpf := profile.NewClientProfile()
	cpf.HttpProfile.Endpoint = "cvm.tencentcloudapi.com"

	client, err := v20170312.NewClient(cred, region, cpf)
	if err != nil {
		return nil, fmt.Errorf("创建腾讯云客户端失败: %w", err)
	}

	// DescribeInstances 请求
	request := v20170312.NewDescribeInstancesRequest()
	limit := int64(100)
	request.Limit = &limit

	var allInstances []CloudInstance
	offset := int64(0)

	for {
		request.Offset = &offset
		response, err := client.DescribeInstances(request)
		if err != nil {
			return nil, fmt.Errorf("获取腾讯云实例失败: %w", err)
		}

		if response.Response.InstanceSet == nil || len(response.Response.InstanceSet) == 0 {
			break
		}

		for _, inst := range response.Response.InstanceSet {
			var publicIP, privateIP string
			if len(inst.PublicIpAddresses) > 0 && inst.PublicIpAddresses[0] != nil {
				publicIP = *inst.PublicIpAddresses[0]
			}
			if len(inst.PrivateIpAddresses) > 0 && inst.PrivateIpAddresses[0] != nil {
				privateIP = *inst.PrivateIpAddresses[0]
			}

			var osName string
			if inst.OsName != nil {
				osName = *inst.OsName
			}

			var instanceID, instanceName, status, zone, instType string
			if inst.InstanceId != nil {
				instanceID = *inst.InstanceId
			}
			if inst.InstanceName != nil {
				instanceName = *inst.InstanceName
			}
			if inst.InstanceState != nil {
				status = *inst.InstanceState
			}
			if inst.Placement != nil && inst.Placement.Zone != nil {
				zone = *inst.Placement.Zone
			}
			if inst.InstanceType != nil {
				instType = *inst.InstanceType
			}
			var cpuCores, memoryMB, diskGB int
			if inst.CPU != nil {
				cpuCores = int(*inst.CPU)
			}
			if inst.Memory != nil {
				memoryMB = int(*inst.Memory) * 1024
			}
			if inst.SystemDisk != nil && inst.SystemDisk.DiskSize != nil {
				diskGB += int(*inst.SystemDisk.DiskSize)
			}
			for _, d := range inst.DataDisks {
				if d != nil && d.DiskSize != nil {
					diskGB += int(*d.DiskSize)
				}
			}

			allInstances = append(allInstances, CloudInstance{
				InstanceID:  instanceID,
				Name:        instanceName,
				PublicIP:    publicIP,
				PrivateIP:   privateIP,
				OS:          osName,
				Status:      status,
				Region:      region,
				Zone:        zone,
				CPU:         cpuCores,
				MemoryMB:    memoryMB,
				DiskGB:      diskGB,
				MachineType: instType,
			})
		}

		if len(response.Response.InstanceSet) < 100 {
			break
		}
		offset += 100
		if offset >= 1000 { // 最多获取1000个实例
			break
		}
	}

	return allInstances, nil
}

// listJDCloudInstances 获取京东云实例列表
func (uc *CloudAccountUseCase) listJDCloudInstances(account *CloudAccount, region string) ([]CloudInstance, error) {
	// 京东云使用 DescribeInstances API
	url := fmt.Sprintf("https://vm.%s.jdcloud-api.com/v2/regions/%s/instances?pageSize=100", region, region)

	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, fmt.Errorf("创建请求失败: %w", err)
	}

	req.Header.Set("Authorization", "Bearer "+account.SecretKey)
	req.Header.Set("Content-Type", "application/json")

	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("调用京东云API失败: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("读取响应失败: %w", err)
	}

	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("京东云API返回错误: %s", string(body))
	}

	// 解析京东云API响应
	var result struct {
		Result struct {
			Instances []struct {
				InstanceID string `json:"instanceId"`
				Name       string `json:"name"`
				Status     string `json:"status"`
				PrimaryIP  string `json:"primaryIpAddress"`
				PrivateIP  string `json:"privateIpAddress"`
				OSName     string `json:"osName"`
			} `json:"instances"`
		} `json:"result"`
	}

	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("解析京东云响应失败: %w", err)
	}

	var instances []CloudInstance
	for _, inst := range result.Result.Instances {
		instances = append(instances, CloudInstance{
			InstanceID: inst.InstanceID,
			Name:       inst.Name,
			PublicIP:   inst.PrimaryIP,
			PrivateIP:  inst.PrivateIP,
			OS:         inst.OSName,
			Status:     inst.Status,
		})
	}

	return instances, nil
}

// ExcelImportResult Excel导入结果
type ExcelImportResult struct {
	SuccessCount int      `json:"successCount"`
	FailedCount  int      `json:"failedCount"`
	FailedRows   []int    `json:"failedRows,omitempty"`
	Errors       []string `json:"errors,omitempty"`
}

// ImportFromExcel 从Excel批量导入主机
func (uc *HostUseCase) ImportFromExcel(ctx context.Context, excelData []byte) (*ExcelImportResult, error) {
	// 使用excelize读取Excel文件
	f, err := excelize.OpenReader(bytes.NewReader(excelData))
	if err != nil {
		return nil, fmt.Errorf("读取Excel文件失败: %w", err)
	}
	defer f.Close()

	// 获取第一个sheet
	sheets := f.GetSheetList()
	if len(sheets) == 0 {
		return nil, fmt.Errorf("Excel文件中没有工作表")
	}

	// 读取数据（跳过标题行，从第2行开始）
	rows, err := f.GetRows(sheets[0])
	if err != nil {
		return nil, fmt.Errorf("读取Excel数据失败: %w", err)
	}

	result := &ExcelImportResult{
		FailedRows: make([]int, 0),
		Errors:     make([]string, 0),
	}

	// 获取所有分组和凭证映射
	groups, _ := uc.groupRepo.GetAll(ctx)
	groupCodeMap := make(map[string]uint)
	for _, g := range groups {
		groupCodeMap[g.Code] = g.ID
	}

	credentials, _ := uc.credentialRepo.GetAll(ctx)
	credentialNameMap := make(map[string]uint)
	for _, c := range credentials {
		credentialNameMap[c.Name] = c.ID
	}

	// 从第2行开始处理数据（第1行是标题）
	for i, row := range rows {
		rowNum := i + 1
		if i == 0 {
			// 跳过标题行
			continue
		}

		// 检查行是否为空
		if len(row) < 4 {
			continue
		}

		// 解析Excel行数据
		// 列顺序: 主机名称 | 分组编码 | SSH用户名 | IP地址 | SSH端口 | 凭证名称 | 标签 | 备注
		name := strings.TrimSpace(row[0])
		groupCode := strings.TrimSpace(row[1])
		sshUser := strings.TrimSpace(row[2])
		ip := strings.TrimSpace(row[3])
		port := 22
		if len(row) > 4 && row[4] != "" {
			p, err := strconv.Atoi(strings.TrimSpace(row[4]))
			if err == nil {
				port = p
			}
		}
		credentialName := ""
		if len(row) > 5 {
			credentialName = strings.TrimSpace(row[5])
		}
		tags := ""
		if len(row) > 6 {
			tags = strings.TrimSpace(row[6])
		}
		description := ""
		if len(row) > 7 {
			description = strings.TrimSpace(row[7])
		}

		// 验证必填字段
		if name == "" || sshUser == "" || ip == "" {
			result.FailedCount++
			result.FailedRows = append(result.FailedRows, rowNum)
			result.Errors = append(result.Errors, fmt.Sprintf("第%d行: 缺少必填字段", rowNum))
			continue
		}

		// 验证IP格式
		hostReq := &HostRequest{
			Name:        name,
			SSHUser:     sshUser,
			IP:          ip,
			Port:        port,
			Tags:        tags,
			Description: description,
		}

		// 查找分组ID
		if groupCode != "" {
			if groupID, ok := groupCodeMap[groupCode]; ok {
				hostReq.GroupID = groupID
			} else {
				result.FailedCount++
				result.FailedRows = append(result.FailedRows, rowNum)
				result.Errors = append(result.Errors, fmt.Sprintf("第%d行: 分组编码'%s'不存在", rowNum, groupCode))
				continue
			}
		}

		// 查找凭证ID
		if credentialName != "" {
			if credentialID, ok := credentialNameMap[credentialName]; ok {
				hostReq.CredentialID = credentialID
			} else {
				result.FailedCount++
				result.FailedRows = append(result.FailedRows, rowNum)
				result.Errors = append(result.Errors, fmt.Sprintf("第%d行: 凭证名称'%s'不存在", rowNum, credentialName))
				continue
			}
		}

		// 创建主机
		host := hostReq.ToModel()
		if err := uc.hostRepo.CreateOrUpdate(ctx, host); err != nil {
			result.FailedCount++
			result.FailedRows = append(result.FailedRows, rowNum)
			result.Errors = append(result.Errors, fmt.Sprintf("第%d行: %s", rowNum, err.Error()))
		} else {
			result.SuccessCount++
		}
	}

	return result, nil
}

// ImportFromExcelWithType 从Excel批量导入主机（带类型和分组）
func (uc *HostUseCase) ImportFromExcelWithType(ctx context.Context, excelData []byte, hostType string, defaultGroupID uint) (*ExcelImportResult, error) {
	// 使用excelize读取Excel文件
	f, err := excelize.OpenReader(bytes.NewReader(excelData))
	if err != nil {
		return nil, fmt.Errorf("读取Excel文件失败: %w", err)
	}
	defer f.Close()

	// 获取第一个sheet
	sheets := f.GetSheetList()
	if len(sheets) == 0 {
		return nil, fmt.Errorf("Excel文件中没有工作表")
	}

	// 读取数据（跳过标题行，从第2行开始）
	rows, err := f.GetRows(sheets[0])
	if err != nil {
		return nil, fmt.Errorf("读取Excel数据失败: %w", err)
	}

	result := &ExcelImportResult{
		FailedRows: make([]int, 0),
		Errors:     make([]string, 0),
	}

	// 获取所有分组和凭证映射
	groups, _ := uc.groupRepo.GetAll(ctx)
	groupCodeMap := make(map[string]uint)
	for _, g := range groups {
		groupCodeMap[g.Code] = g.ID
	}

	credentials, _ := uc.credentialRepo.GetAll(ctx)
	credentialNameMap := make(map[string]uint)
	for _, c := range credentials {
		credentialNameMap[c.Name] = c.ID
	}

	// 从第2行开始处理数据（第1行是标题）
	for i, row := range rows {
		rowNum := i + 1
		if i == 0 {
			// 跳过标题行
			continue
		}

		// 检查行是否为空
		if len(row) < 4 {
			continue
		}

		// 解析Excel行数据
		// 列顺序: 主机名称 | 分组编码 | SSH用户名 | IP地址 | SSH端口 | 凭证名称 | 标签 | 备注
		name := strings.TrimSpace(row[0])
		groupCode := strings.TrimSpace(row[1])
		sshUser := strings.TrimSpace(row[2])
		ip := strings.TrimSpace(row[3])
		port := 22
		if len(row) > 4 && row[4] != "" {
			p, err := strconv.Atoi(strings.TrimSpace(row[4]))
			if err == nil {
				port = p
			}
		}
		credentialName := ""
		if len(row) > 5 {
			credentialName = strings.TrimSpace(row[5])
		}
		tags := ""
		if len(row) > 6 {
			tags = strings.TrimSpace(row[6])
		}
		description := ""
		if len(row) > 7 {
			description = strings.TrimSpace(row[7])
		}

		// 验证必填字段
		if name == "" || sshUser == "" || ip == "" {
			result.FailedCount++
			result.FailedRows = append(result.FailedRows, rowNum)
			result.Errors = append(result.Errors, fmt.Sprintf("第%d行: 缺少必填字段", rowNum))
			continue
		}

		// 验证IP格式
		hostReq := &HostRequest{
			Name:        name,
			Type:        hostType,
			SSHUser:     sshUser,
			IP:          ip,
			Port:        port,
			Tags:        tags,
			Description: description,
		}

		// 如果有默认分组ID，使用默认分组
		if defaultGroupID > 0 {
			hostReq.GroupID = defaultGroupID
		}

		// 如果Excel中指定了分组编码，查找分组ID
		if groupCode != "" {
			if groupID, ok := groupCodeMap[groupCode]; ok {
				hostReq.GroupID = groupID
			} else {
				result.FailedCount++
				result.FailedRows = append(result.FailedRows, rowNum)
				result.Errors = append(result.Errors, fmt.Sprintf("第%d行: 分组编码'%s'不存在", rowNum, groupCode))
				continue
			}
		}

		// 查找凭证ID
		if credentialName != "" {
			if credentialID, ok := credentialNameMap[credentialName]; ok {
				hostReq.CredentialID = credentialID
			} else {
				result.FailedCount++
				result.FailedRows = append(result.FailedRows, rowNum)
				result.Errors = append(result.Errors, fmt.Sprintf("第%d行: 凭证名称'%s'不存在", rowNum, credentialName))
				continue
			}
		}

		// 创建主机
		host := hostReq.ToModel()
		if err := uc.hostRepo.CreateOrUpdate(ctx, host); err != nil {
			result.FailedCount++
			result.FailedRows = append(result.FailedRows, rowNum)
			result.Errors = append(result.Errors, fmt.Sprintf("第%d行: %s", rowNum, err.Error()))
		} else {
			result.SuccessCount++
		}
	}

	return result, nil
}

// ListFiles 列出主机目录下的文件
func (uc *HostUseCase) ListFiles(ctx context.Context, hostID uint, remotePath string) ([]*sshclient.FileInfo, error) {

	host, err := uc.hostRepo.GetByID(ctx, hostID)
	if err != nil {
		return nil, fmt.Errorf("获取主机信息失败: %w", err)
	}

	if host.CredentialID == 0 {
		return nil, fmt.Errorf("主机未配置凭证")
	}

	credential, err := uc.credentialRepo.GetByIDDecrypted(ctx, host.CredentialID)
	if err != nil {
		return nil, fmt.Errorf("获取凭证失败: %w", err)
	}

	sshClient, err := uc.createSSHClient(host, credential)
	if err != nil {
		return nil, fmt.Errorf("创建SSH连接失败: %w", err)
	}
	defer sshClient.Close()

	// 如果路径以 ~ 开头，替换为用户主目录
	if strings.HasPrefix(remotePath, "~") {
		homeDir, err := sshClient.Execute("echo $HOME")
		if err != nil {
			return nil, fmt.Errorf("获取用户主目录失败: %w", err)
		}
		homeDir = strings.TrimSpace(homeDir)
		remotePath = strings.Replace(remotePath, "~", homeDir, 1)
	}

	// 检查路径是否存在
	statInfo, err := sshClient.StatFile(remotePath)
	if err != nil {
		return nil, fmt.Errorf("路径不存在或无权限访问: %s, 错误: %w", remotePath, err)
	}

	if !statInfo.IsDir {
		return nil, fmt.Errorf("路径不是目录: %s", remotePath)
	}

	files, err := sshClient.ListDir(remotePath)
	if err != nil {
		return nil, fmt.Errorf("列出目录失败: %w", err)
	}

	return files, nil
}

// UploadFile 上传文件到主机
func (uc *HostUseCase) UploadFile(ctx context.Context, hostID uint, reader io.Reader, remotePath, filename string) error {
	host, err := uc.hostRepo.GetByID(ctx, hostID)
	if err != nil {
		return fmt.Errorf("获取主机信息失败: %w", err)
	}

	if host.CredentialID == 0 {
		return fmt.Errorf("主机未配置凭证")
	}

	credential, err := uc.credentialRepo.GetByIDDecrypted(ctx, host.CredentialID)
	if err != nil {
		return fmt.Errorf("获取凭证失败: %w", err)
	}

	sshClient, err := uc.createSSHClient(host, credential)
	if err != nil {
		return fmt.Errorf("创建SSH连接失败: %w", err)
	}
	defer sshClient.Close()

	// 如果路径以 ~ 开头，替换为用户主目录
	if strings.HasPrefix(remotePath, "~") {
		homeDir, err := sshClient.Execute("echo $HOME")
		if err != nil {
			return fmt.Errorf("获取用户主目录失败: %w", err)
		}
		homeDir = strings.TrimSpace(homeDir)
		remotePath = strings.Replace(remotePath, "~", homeDir, 1)
	}

	// 构造完整的远程文件路径
	fullPath := filepath.Join(remotePath, filename)

	// 上传文件
	if err := sshClient.UploadFromReader(reader, fullPath); err != nil {
		return fmt.Errorf("上传文件失败: %w", err)
	}

	return nil
}

// DownloadFile 从主机下载文件
func (uc *HostUseCase) DownloadFile(ctx context.Context, hostID uint, remotePath string, writer io.Writer) error {
	host, err := uc.hostRepo.GetByID(ctx, hostID)
	if err != nil {
		return fmt.Errorf("获取主机信息失败: %w", err)
	}

	if host.CredentialID == 0 {
		return fmt.Errorf("主机未配置凭证")
	}

	credential, err := uc.credentialRepo.GetByIDDecrypted(ctx, host.CredentialID)
	if err != nil {
		return fmt.Errorf("获取凭证失败: %w", err)
	}

	sshClient, err := uc.createSSHClient(host, credential)
	if err != nil {
		return fmt.Errorf("创建SSH连接失败: %w", err)
	}
	defer sshClient.Close()

	// 如果路径以 ~ 开头，替换为用户主目录
	if strings.HasPrefix(remotePath, "~") {
		homeDir, err := sshClient.Execute("echo $HOME")
		if err != nil {
			return fmt.Errorf("获取用户主目录失败: %w", err)
		}
		homeDir = strings.TrimSpace(homeDir)
		remotePath = strings.Replace(remotePath, "~", homeDir, 1)
	}

	// 下载文件
	if err := sshClient.DownloadToWriter(remotePath, writer); err != nil {
		return fmt.Errorf("下载文件失败: %w", err)
	}

	return nil
}

// DeleteFile 删除主机上的文件
func (uc *HostUseCase) DeleteFile(ctx context.Context, hostID uint, remotePath string) error {
	host, err := uc.hostRepo.GetByID(ctx, hostID)
	if err != nil {
		return fmt.Errorf("获取主机信息失败: %w", err)
	}

	if host.CredentialID == 0 {
		return fmt.Errorf("主机未配置凭证")
	}

	credential, err := uc.credentialRepo.GetByIDDecrypted(ctx, host.CredentialID)
	if err != nil {
		return fmt.Errorf("获取凭证失败: %w", err)
	}

	sshClient, err := uc.createSSHClient(host, credential)
	if err != nil {
		return fmt.Errorf("创建SSH连接失败: %w", err)
	}
	defer sshClient.Close()

	// 如果路径以 ~ 开头，替换为用户主目录
	if strings.HasPrefix(remotePath, "~") {
		homeDir, err := sshClient.Execute("echo $HOME")
		if err != nil {
			return fmt.Errorf("获取用户主目录失败: %w", err)
		}
		homeDir = strings.TrimSpace(homeDir)
		remotePath = strings.Replace(remotePath, "~", homeDir, 1)
	}

	// 删除文件
	if err := sshClient.RemoveFile(remotePath); err != nil {
		return fmt.Errorf("删除文件失败: %w", err)
	}

	return nil
}

// listUCloudRegions 获取 UCloud 区域列表
func (uc *CloudAccountUseCase) listUCloudRegions(account *CloudAccount) ([]CloudRegion, error) {
	client := NewUCloudClient(account.BaseURL, account.AccessKey, account.SecretKey)
	return client.GetRegions()
}

// listUCloudInstances 获取 UCloud 云主机实例列表（自动融合弹性 EIP 与多项目回退）
func (uc *CloudAccountUseCase) listUCloudInstances(account *CloudAccount, region string) ([]CloudInstance, error) {
	client := NewUCloudClient(account.BaseURL, account.AccessKey, account.SecretKey)
	return client.FetchUHostsByRegion(region)
}

// mapCloudInstanceStatus 将云平台实例状态映射为平台主机状态（1:在线 0:离线 -1:未知）
func mapCloudInstanceStatus(state string) int {
	switch strings.ToLower(strings.TrimSpace(state)) {
	case "running", "active", "online":
		return 1
	case "stopped", "shutdown", "off", "terminated", "deleted", "stopping":
		return 0
	default:
		return -1
	}
}

// mergeCloudHostTags 去重合并云平台业务标签、项目名称与可用区到逗号分隔标签串
func mergeCloudHostTags(existingTags string, inst CloudInstance) string {
	var tags []string
	seen := make(map[string]bool)
	addTag := func(raw string) {
		for _, part := range strings.Split(raw, ",") {
			t := strings.TrimSpace(part)
			if t == "" || strings.EqualFold(t, "default") {
				continue
			}
			if !seen[t] {
				seen[t] = true
				tags = append(tags, t)
			}
		}
	}

	addTag(existingTags)
	addTag(inst.Tag)
	addTag(inst.ProjectName)
	addTag(inst.Zone)

	joined := strings.Join(tags, ",")
	if len([]rune(joined)) > 500 {
		joined = string([]rune(joined)[:500])
	}
	return joined
}

// applyCloudInstanceToHost 将云 API 拉取的实例字段统一写入 Host 模型
func applyCloudInstanceToHost(host *Host, account *CloudAccount, groupID uint, inst CloudInstance) {
	primaryIP := inst.PrivateIP
	if primaryIP == "" {
		primaryIP = inst.PublicIP
	}

	host.Type = "cloud"
	host.CloudProvider = account.Provider
	host.CloudAccountID = account.ID
	if inst.InstanceID != "" {
		host.CloudInstanceID = inst.InstanceID
	}
	if groupID > 0 {
		host.GroupID = groupID
	}
	if inst.Name != "" {
		host.Name = inst.Name
	} else if host.Name == "" {
		host.Name = inst.InstanceID
	}
	if inst.Hostname != "" && host.Hostname == "" {
		host.Hostname = inst.Hostname
	}
	if inst.PrivateIP != "" {
		host.IP = inst.PrivateIP
	} else if host.IP == "" && primaryIP != "" {
		host.IP = primaryIP
	}
	if inst.PublicIP != "" {
		host.EIP = inst.PublicIP
	}
	if host.SSHUser == "" {
		host.SSHUser = "root"
	}
	if host.Port == 0 {
		host.Port = 22
	}
	if inst.OS != "" {
		host.OS = inst.OS
	}
	if inst.Arch != "" {
		host.Arch = inst.Arch
	}
	if inst.CPU > 0 {
		host.CPUCores = inst.CPU
	}
	if inst.MemoryMB > 0 {
		memBytes := uint64(inst.MemoryMB) * 1024 * 1024
		host.MemoryTotal = memBytes
		if host.MemoryUsed > 0 && memBytes > 0 {
			host.MemoryUsage = float64(host.MemoryUsed) / float64(memBytes) * 100
		}
	}
	if inst.DiskGB > 0 {
		diskBytes := uint64(inst.DiskGB) * 1024 * 1024 * 1024
		host.DiskTotal = diskBytes
		if host.DiskUsed > 0 && diskBytes > 0 {
			host.DiskUsage = float64(host.DiskUsed) / float64(diskBytes) * 100
		}
	}

	mappedStatus := mapCloudInstanceStatus(inst.Status)
	if host.LastSeen == nil {
		host.Status = mappedStatus
	} else if mappedStatus == 0 {
		host.Status = 0
	}

	host.Tags = mergeCloudHostTags(host.Tags, inst)
	if strings.TrimSpace(host.Description) == "" {
		if inst.Remark != "" {
			host.Description = inst.Remark
		} else {
			host.Description = fmt.Sprintf("从云账号 %s 同步", account.Name)
		}
	}
	resetAgentState(host)
}

// upsertCloudInstances 统一批量入库或恢复更新云主机实例
func (uc *CloudAccountUseCase) upsertCloudInstances(ctx context.Context, account *CloudAccount, groupID uint, instances []CloudInstance, hostUseCase *HostUseCase) *CloudSyncResult {
	res := &CloudSyncResult{
		TotalFetched: len(instances),
		Errors:       make([]string, 0),
	}

	for _, inst := range instances {
		primaryIP := inst.PrivateIP
		if primaryIP == "" {
			primaryIP = inst.PublicIP
		}

		existHost, err := hostUseCase.hostRepo.FindUnscopedByCloudInstanceOrIP(ctx, inst.InstanceID, inst.PrivateIP, inst.PublicIP)
		if err == nil && existHost != nil {
			applyCloudInstanceToHost(existHost, account, groupID, inst)
			if err := hostUseCase.hostRepo.RestoreAndUpdate(ctx, existHost); err != nil {
				res.FailedCount++
				res.Errors = append(res.Errors, fmt.Sprintf("实例 %s (%s) 更新失败: %v", inst.Name, inst.InstanceID, err))
				log.Printf("[SyncCloudAccount] 更新主机失败: InstanceID=%s, err=%v", inst.InstanceID, err)
				continue
			}
			res.UpdatedCount++
			res.SyncedCount++
			log.Printf("[SyncCloudAccount] 更新存量主机: ID=%d, Name=%s, 内网=%s, EIP=%s, CPU=%d, 内存=%dMB, 磁盘=%dGB",
				existHost.ID, existHost.Name, existHost.IP, existHost.EIP, existHost.CPUCores, inst.MemoryMB, inst.DiskGB)
			continue
		}

		if primaryIP == "" {
			res.FailedCount++
			res.Errors = append(res.Errors, fmt.Sprintf("实例 %s (%s) 无有效IP地址，已跳过", inst.Name, inst.InstanceID))
			continue
		}

		newHost := &Host{
			GroupID: groupID,
			SSHUser: "root",
			Port:    22,
			Status:  -1,
		}
		applyCloudInstanceToHost(newHost, account, groupID, inst)
		if err := hostUseCase.hostRepo.Create(ctx, newHost); err != nil {
			res.FailedCount++
			res.Errors = append(res.Errors, fmt.Sprintf("实例 %s (%s) 创建失败: %v", inst.Name, inst.InstanceID, err))
			log.Printf("[SyncCloudAccount] 新增云主机失败: Name=%s, InstanceID=%s, err=%v", newHost.Name, newHost.CloudInstanceID, err)
			continue
		}
		res.CreatedCount++
		res.SyncedCount++
		log.Printf("[SyncCloudAccount] 新增云主机: ID=%d, Name=%s, 内网=%s, EIP=%s, CPU=%d, 内存=%dMB, 磁盘=%dGB",
			newHost.ID, newHost.Name, newHost.IP, newHost.EIP, newHost.CPUCores, inst.MemoryMB, inst.DiskGB)
	}

	return res
}

// SyncCloudAccountHosts 增量同步云账号下的所有实例到主机资产表（兼容旧返回签名）
func (uc *CloudAccountUseCase) SyncCloudAccountHosts(ctx context.Context, accountID uint, groupID uint, hostUseCase *HostUseCase) (int, error) {
	res, err := uc.SyncCloudAccountHostsDetailed(ctx, accountID, groupID, hostUseCase)
	if err != nil {
		return 0, err
	}
	return res.SyncedCount, nil
}

// SyncCloudAccountHostsDetailed 增量同步云账号下的所有实例到主机资产表并返回详细统计
func (uc *CloudAccountUseCase) SyncCloudAccountHostsDetailed(ctx context.Context, accountID uint, groupID uint, hostUseCase *HostUseCase) (*CloudSyncResult, error) {
	account, err := uc.repo.GetByID(ctx, accountID)
	if err != nil {
		return nil, fmt.Errorf("云账号不存在: %w", err)
	}

	if account.Provider == "ucloud" {
		log.Printf("[SyncCloudAccount] 开始同步 UCloud 账号 ID=%d (%s), BaseURL=%s", accountID, account.Name, account.BaseURL)
		client := NewUCloudClient(account.BaseURL, account.AccessKey, account.SecretKey)
		instances, err := client.FetchAllUHostsFromCloud()
		if err != nil {
			log.Printf("[SyncCloudAccount] 账号 ID=%d (%s) 拉取失败: %v", accountID, account.Name, err)
			return nil, fmt.Errorf("拉取专有云主机失败: %w", err)
		}

		if len(instances) == 0 {
			log.Printf("[SyncCloudAccount] 账号 ID=%d (%s) 接口请求成功，但云平台返回主机实例数为 0", accountID, account.Name)
			return nil, fmt.Errorf("云网关连通成功，但该账号名下当前未查询到任何云主机（已遍历可用区与项目）")
		}

		res := uc.upsertCloudInstances(ctx, account, groupID, instances, hostUseCase)
		log.Printf("[SyncCloudAccount] 账号 ID=%d (%s) 同步完成: 拉取=%d, 新增=%d, 更新=%d, 失败=%d",
			accountID, account.Name, res.TotalFetched, res.CreatedCount, res.UpdatedCount, res.FailedCount)
		return res, nil
	}

	regions, err := uc.GetRegions(ctx, accountID)
	if err != nil {
		return nil, fmt.Errorf("获取云地域列表失败: %w", err)
	}

	agg := &CloudSyncResult{
		Errors: make([]string, 0),
	}
	for _, reg := range regions {
		var instances []CloudInstance
		switch account.Provider {
		case "aliyun":
			instances, err = uc.listAliyunInstances(account, reg.Value)
		case "tencent":
			instances, err = uc.listTencentInstances(account, reg.Value)
		default:
			continue
		}
		if err != nil {
			agg.Errors = append(agg.Errors, fmt.Sprintf("地域 %s 拉取失败: %v", reg.Value, err))
			continue
		}
		if len(instances) == 0 {
			continue
		}
		part := uc.upsertCloudInstances(ctx, account, groupID, instances, hostUseCase)
		agg.TotalFetched += part.TotalFetched
		agg.CreatedCount += part.CreatedCount
		agg.UpdatedCount += part.UpdatedCount
		agg.FailedCount += part.FailedCount
		agg.SyncedCount += part.SyncedCount
		agg.Errors = append(agg.Errors, part.Errors...)
	}

	return agg, nil
}

// ImportCloudAccountsFromExcel 从 Excel 批量导入云账号（适配 平台地址、账号、密码、状态、备注、公钥、私钥）
func (uc *CloudAccountUseCase) ImportCloudAccountsFromExcel(ctx context.Context, r io.Reader) (int, error) {
	xlsx, err := excelize.OpenReader(r)
	if err != nil {
		return 0, fmt.Errorf("打开 Excel 文件失败: %w", err)
	}
	defer xlsx.Close()

	sheets := xlsx.GetSheetList()
	if len(sheets) == 0 {
		return 0, fmt.Errorf("Excel 文件不包含有效工作表")
	}

	rows, err := xlsx.GetRows(sheets[0])
	if err != nil || len(rows) <= 1 {
		return 0, fmt.Errorf("Excel 表格数据为空")
	}

	// 表头索引定位
	headers := rows[0]
	baseURLIdx, nameIdx, pwdIdx, statusIdx, descIdx, pubKeyIdx, privKeyIdx := -1, -1, -1, -1, -1, -1, -1
	for idx, h := range headers {
		trimmed := strings.TrimSpace(h)
		switch {
		case strings.Contains(trimmed, "平台地址") || strings.Contains(trimmed, "网关") || strings.EqualFold(trimmed, "url") || strings.EqualFold(trimmed, "baseurl"):
			baseURLIdx = idx
		case strings.Contains(trimmed, "账号") || strings.EqualFold(trimmed, "name") || strings.EqualFold(trimmed, "username") || strings.EqualFold(trimmed, "account"):
			nameIdx = idx
		case strings.Contains(trimmed, "密码") || strings.EqualFold(trimmed, "password") || strings.EqualFold(trimmed, "pwd"):
			pwdIdx = idx
		case strings.Contains(trimmed, "公钥") || strings.Contains(trimmed, "accesskey") || strings.EqualFold(trimmed, "publickey") || strings.EqualFold(trimmed, "ak"):
			pubKeyIdx = idx
		case strings.Contains(trimmed, "私钥") || strings.Contains(trimmed, "secretkey") || strings.EqualFold(trimmed, "privatekey") || strings.EqualFold(trimmed, "sk"):
			privKeyIdx = idx
		case strings.Contains(trimmed, "状态") || strings.EqualFold(trimmed, "status"):
			statusIdx = idx
		case strings.Contains(trimmed, "备注") || strings.Contains(trimmed, "说明") || strings.EqualFold(trimmed, "desc") || strings.EqualFold(trimmed, "description"):
			descIdx = idx
		}
	}

	// 兜底：如果没匹配到表头，按用户的标准列顺序 0:平台地址, 1:账号, 2:密码, 3:状态, 4:备注, 5:公钥, 6:私钥
	if baseURLIdx == -1 && len(headers) > 0 {
		baseURLIdx = 0
	}
	if nameIdx == -1 && len(headers) > 1 {
		nameIdx = 1
	}
	if pwdIdx == -1 && len(headers) > 2 {
		pwdIdx = 2
	}
	if statusIdx == -1 && len(headers) > 3 {
		statusIdx = 3
	}
	if descIdx == -1 && len(headers) > 4 {
		descIdx = 4
	}
	if pubKeyIdx == -1 && len(headers) > 5 {
		pubKeyIdx = 5
	}
	if privKeyIdx == -1 && len(headers) > 6 {
		privKeyIdx = 6
	}

	existingAccounts, _ := uc.repo.GetAll(ctx)
	accountMap := make(map[string]*CloudAccount)
	for _, a := range existingAccounts {
		accountMap[a.Name] = a
	}

	successCount := 0
	for rowIdx := 1; rowIdx < len(rows); rowIdx++ {
		row := rows[rowIdx]
		getCell := func(idx int) string {
			if idx >= 0 && idx < len(row) {
				return strings.TrimSpace(row[idx])
			}
			return ""
		}

		name := getCell(nameIdx)
		if name == "" {
			continue
		}

		baseURL := getCell(baseURLIdx)
		pubKey := getCell(pubKeyIdx)
		privKey := getCell(privKeyIdx)
		statusStr := getCell(statusIdx)
		desc := getCell(descIdx)

		status := 1
		if strings.Contains(statusStr, "停用") || strings.Contains(statusStr, "禁用") || statusStr == "0" {
			status = 0
		}

		// 绝不将密码明文拼入备注，且清洗一切备注中的敏感密码标记
		rePwd := regexp.MustCompile(`(?i)\s*[\(（]?密码[:：][^\)）\n\r]*[\)）]?`)
		fullDesc := strings.TrimSpace(rePwd.ReplaceAllString(desc, ""))

		provider := "ucloud"

		if existing, ok := accountMap[name]; ok {
			if pubKey != "" {
				existing.AccessKey = pubKey
			}
			if privKey != "" {
				existing.SecretKey = privKey
			}
			if baseURL != "" {
				existing.BaseURL = baseURL
			}
			existing.Provider = provider
			existing.Status = status
			// 清洗历史遗留的密码文本
			cleanedExistingDesc := strings.TrimSpace(rePwd.ReplaceAllString(existing.Description, ""))
			if fullDesc != "" {
				existing.Description = fullDesc
			} else {
				existing.Description = cleanedExistingDesc
			}
			if err := uc.repo.Update(ctx, existing); err == nil {
				successCount++
			}
		} else {
			newAcc := &CloudAccount{
				Name:        name,
				Provider:    provider,
				AccessKey:   pubKey,
				SecretKey:   privKey,
				BaseURL:     baseURL,
				Status:      status,
				Description: fullDesc,
			}
			if err := uc.repo.Create(ctx, newAcc); err == nil {
				accountMap[name] = newAcc
				successCount++
			}
		}
	}

	return successCount, nil
}

