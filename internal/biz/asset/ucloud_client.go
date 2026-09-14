package asset

import (
	"crypto/sha1"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

// UCloudClient UCloud / 专有云轻量客户端
type UCloudClient struct {
	BaseURL    string
	PublicKey  string
	PrivateKey string
	httpClient *http.Client
}

// NewUCloudClient 创建客户端实例
func NewUCloudClient(baseURL, publicKey, privateKey string) *UCloudClient {
	if baseURL == "" {
		baseURL = "https://api.ucloud.cn"
	}
	baseURL = strings.TrimRight(baseURL, "/")

	// 支持专有云自签名证书环境
	tr := &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
	}
	return &UCloudClient{
		BaseURL:    baseURL,
		PublicKey:  strings.TrimSpace(publicKey),
		PrivateKey: strings.TrimSpace(privateKey),
		httpClient: &http.Client{
			Transport: tr,
			Timeout:   20 * time.Second,
		},
	}
}

// ComputeSignature 计算 UCloud 专有云标准的字典序 SHA1 签名
// 严格规范：仅对非空字段按字母升序拼接 key+value，末尾追加 PrivateKey
func (c *UCloudClient) ComputeSignature(params map[string]string) string {
	keys := make([]string, 0, len(params))
	for k, v := range params {
		if strings.TrimSpace(v) != "" {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)

	var sb strings.Builder
	for _, k := range keys {
		sb.WriteString(k)
		sb.WriteString(strings.TrimSpace(params[k]))
	}
	sb.WriteString(c.PrivateKey)

	h := sha1.New()
	h.Write([]byte(sb.String()))
	return hex.EncodeToString(h.Sum(nil))
}

// Post 执行签名并发送请求（支持 POST 表单优先，自动兼容 GET 回退，支持专有云各型网关）
func (c *UCloudClient) Post(params map[string]string) (map[string]interface{}, error) {
	return c.DoRequest(params)
}

// DoRequest 发送请求
func (c *UCloudClient) DoRequest(params map[string]string) (map[string]interface{}, error) {
	// 1. 清洗参数，剔除空字段
	cleanParams := make(map[string]string)
	for k, v := range params {
		val := strings.TrimSpace(v)
		if val != "" {
			cleanParams[k] = val
		}
	}
	cleanParams["PublicKey"] = c.PublicKey
	cleanParams["Signature"] = c.ComputeSignature(cleanParams)

	vals := url.Values{}
	for k, v := range cleanParams {
		vals.Set(k, v)
	}

	// 2. 优先采用 POST 表单发送
	action := cleanParams["Action"]
	var resp *http.Response
	var err error

	req, reqErr := http.NewRequest("POST", c.BaseURL, strings.NewReader(vals.Encode()))
	if reqErr == nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		resp, err = c.httpClient.Do(req)
	} else {
		err = reqErr
	}

	// 如果 POST 发生连接失败或 405 Method Not Allowed，降级为 GET 请求
	if err != nil || (resp != nil && resp.StatusCode == http.StatusMethodNotAllowed) {
		if resp != nil {
			resp.Body.Close()
		}
		getURL := c.BaseURL
		if strings.Contains(getURL, "?") {
			getURL += "&" + vals.Encode()
		} else {
			getURL += "?" + vals.Encode()
		}
		resp, err = c.httpClient.Get(getURL)
	}

	if err != nil {
		log.Printf("[UCloud-Client] Action=%s 请求网关 %s 失败: %v", action, c.BaseURL, err)
		return nil, fmt.Errorf("请求专有云接口失败: %w", err)
	}
	defer resp.Body.Close()

	bodyBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("读取响应数据失败: %w", err)
	}

	var result map[string]interface{}
	if err := json.Unmarshal(bodyBytes, &result); err != nil {
		log.Printf("[UCloud-Client] Action=%s 解析响应失败, 原始文本: %s", action, string(bodyBytes))
		return nil, fmt.Errorf("解析 JSON 失败: %w, 响应内容: %s", err, string(bodyBytes))
	}

	if retCode, ok := result["RetCode"].(float64); ok && retCode != 0 {
		msg, _ := result["Message"].(string)
		log.Printf("[UCloud-Client] Action=%s 云平台返回错误码 %d: %s", action, int(retCode), msg)
		return nil, fmt.Errorf("云平台返回错误码 %d: %s", int(retCode), msg)
	}

	return result, nil
}

// helper: 尝试从 map 中提取切片
func getSliceFromMap(m map[string]interface{}, keys ...string) []interface{} {
	for _, k := range keys {
		if v, ok := m[k].([]interface{}); ok && len(v) > 0 {
			return v
		}
	}
	return nil
}

// helper: 尝试从 map 中提取字符串
func getStringFromMap(m map[string]interface{}, keys ...string) string {
	for _, k := range keys {
		if v, ok := m[k].(string); ok && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// RegionZoneItem 专有云地域与可用区
type RegionZoneItem struct {
	Region string
	Zone   string
}

// GetRegions 获取地域列表
func (c *UCloudClient) GetRegions() ([]CloudRegion, error) {
	data, err := c.DoRequest(map[string]string{
		"Action": "GetRegion",
	})
	if err != nil {
		return nil, err
	}

	regionsRaw := getSliceFromMap(data, "Regions", "RegionSet", "Data", "regions")
	if len(regionsRaw) == 0 {
		return nil, fmt.Errorf("响应缺少有效 Regions 字段: %+v", data)
	}

	seen := make(map[string]bool)
	var regions []CloudRegion
	for _, item := range regionsRaw {
		rMap, ok := item.(map[string]interface{})
		if !ok {
			continue
		}
		rName := getStringFromMap(rMap, "Region", "RegionId", "RegionName", "region")
		zoneName := getStringFromMap(rMap, "Zone", "ZoneId", "ZoneName", "zone")
		if rName == "" || seen[rName] {
			continue
		}
		seen[rName] = true
		label := rName
		if zoneName != "" {
			label = fmt.Sprintf("%s (%s)", rName, zoneName)
		}
		regions = append(regions, CloudRegion{
			Value: rName,
			Label: label,
		})
	}
	return regions, nil
}

// GetRegionZones 获取所有地域与可用区组合
func (c *UCloudClient) GetRegionZones() ([]RegionZoneItem, error) {
	data, err := c.DoRequest(map[string]string{
		"Action": "GetRegion",
	})
	if err != nil {
		log.Printf("[UCloud-Client] 获取地域列表失败: %v", err)
		return nil, err
	}

	regionsRaw := getSliceFromMap(data, "Regions", "RegionSet", "Data", "regions")
	if len(regionsRaw) == 0 {
		return nil, fmt.Errorf("响应缺少 Regions/RegionSet 字段")
	}

	seenPair := make(map[string]bool)
	var items []RegionZoneItem
	for _, item := range regionsRaw {
		rMap, ok := item.(map[string]interface{})
		if !ok {
			continue
		}
		rName := getStringFromMap(rMap, "Region", "RegionId", "RegionName", "region")
		zName := getStringFromMap(rMap, "Zone", "ZoneId", "ZoneName", "zone")
		pairKey := rName + "|" + zName
		if rName != "" && !seenPair[pairKey] {
			seenPair[pairKey] = true
			items = append(items, RegionZoneItem{
				Region: rName,
				Zone:   zName,
			})
		}
	}
	log.Printf("[UCloud-Client] 成功获取地域/可用区组合数量: %d", len(items))
	return items, nil
}

// GetProjects 获取项目列表
func (c *UCloudClient) GetProjects() ([]map[string]string, error) {
	data, err := c.DoRequest(map[string]string{
		"Action": "GetProjectList",
	})
	if err != nil {
		log.Printf("[UCloud-Client] 获取项目列表失败 (非致命，将使用默认项目): %v", err)
		return nil, err
	}

	projectsRaw := getSliceFromMap(data, "ProjectSet", "Projects", "ProjectList", "Data", "projects")
	if len(projectsRaw) == 0 {
		return nil, nil
	}

	var projects []map[string]string
	for _, item := range projectsRaw {
		pMap, ok := item.(map[string]interface{})
		if !ok {
			continue
		}
		pID := getStringFromMap(pMap, "ProjectId", "ProjectID", "Id", "id")
		pName := getStringFromMap(pMap, "ProjectName", "Name", "name")
		if pID != "" {
			projects = append(projects, map[string]string{
				"projectId":   pID,
				"projectName": pName,
			})
		}
	}
	log.Printf("[UCloud-Client] 成功获取项目数量: %d", len(projects))
	return projects, nil
}

// DescribeAllUHosts 分页获取指定地域/项目下的所有云主机
func (c *UCloudClient) DescribeAllUHosts(region, projectID string) ([]CloudInstance, error) {
	return c.DescribeUHostsWithZone(region, "", projectID)
}

// DescribeUHostsWithZone 支持带 Zone 的精细查询
func (c *UCloudClient) DescribeUHostsWithZone(region, zone, projectID string) ([]CloudInstance, error) {
	limit := 100
	offset := 0
	var allInstances []CloudInstance

	for {
		reqData := map[string]string{
			"Action": "DescribeUHostInstance",
			"Limit":  strconv.Itoa(limit),
			"Offset": strconv.Itoa(offset),
		}
		if region != "" {
			reqData["Region"] = region
		}
		if zone != "" {
			reqData["Zone"] = zone
		}
		if projectID != "" {
			reqData["ProjectId"] = projectID
		}

		resp, err := c.DoRequest(reqData)
		if err != nil {
			return allInstances, err
		}

		totalCount := 0
		if tc, ok := resp["TotalCount"].(float64); ok {
			totalCount = int(tc)
		}

		uhostSet := getSliceFromMap(resp, "UHostSet", "HostSet", "Instances", "UHosts")
		if len(uhostSet) == 0 {
			break
		}

		for _, item := range uhostSet {
			uMap, ok := item.(map[string]interface{})
			if !ok {
				continue
			}

			uHostID := getStringFromMap(uMap, "UHostId", "InstanceId", "HostId", "uhost_id")
			name := getStringFromMap(uMap, "Name", "HostName", "InstanceName", "name")
			state := getStringFromMap(uMap, "State", "Status", "state")
			osName := getStringFromMap(uMap, "OsName", "OS", "os_name")

			// 收集所有候选 IP
			var allCandidateIPs []string
			addIP := func(ip string) {
				ip = strings.TrimSpace(ip)
				if ip != "" && !strings.Contains(ip, ":") { // 只取 IPv4
					for _, existing := range allCandidateIPs {
						if existing == ip {
							return
						}
					}
					allCandidateIPs = append(allCandidateIPs, ip)
				}
			}

			// 1. 从 IPSet 提取
			if ipSet, ok := uMap["IPSet"].([]interface{}); ok {
				for _, ipItem := range ipSet {
					if ipMap, ok := ipItem.(map[string]interface{}); ok {
						addIP(getStringFromMap(ipMap, "IP", "ip", "Ip", "Address"))
					}
				}
			}

			// 2. 从 EIPSet 提取（专有云常见的独立弹性 IP 列表）
			if eipSet := getSliceFromMap(uMap, "EIPSet", "EipSet", "EIPs", "Eips"); len(eipSet) > 0 {
				for _, eipItem := range eipSet {
					if eipMap, ok := eipItem.(map[string]interface{}); ok {
						addIP(getStringFromMap(eipMap, "EIP", "Eip", "IP", "ip", "Ip", "EIPAddr"))
					} else if eipStr, ok := eipItem.(string); ok {
						addIP(eipStr)
					}
				}
			}

			// 3. 从单字段提取
			addIP(getStringFromMap(uMap, "PrivateIP", "PrivateIp", "VpcIP", "VPCIP", "IP", "ip"))
			addIP(getStringFromMap(uMap, "PublicIP", "PublicIp", "EIP", "Eip", "BGP", "ExternalIP"))

			// 4. 网段特征智能分类
			var privateIP, publicIP string
			for _, ip := range allCandidateIPs {
				if strings.HasPrefix(ip, "192.168.") || strings.HasPrefix(ip, "172.") || (strings.HasPrefix(ip, "10.") && !strings.HasPrefix(ip, "10.68.")) {
					if privateIP == "" {
						privateIP = ip
					}
				} else if strings.HasPrefix(ip, "10.68.") || !strings.HasPrefix(ip, "10.") {
					if publicIP == "" {
						publicIP = ip
					}
				}
			}

			// 如果只有 1 个 IP 且还没分类
			if len(allCandidateIPs) == 1 {
				singleIP := allCandidateIPs[0]
				if strings.HasPrefix(singleIP, "10.68.") {
					publicIP = singleIP
				} else {
					privateIP = singleIP
				}
			} else if len(allCandidateIPs) > 1 {
				// 如果分类后仍有缺失，按顺序兜底填充
				if privateIP == "" && len(allCandidateIPs) > 0 {
					privateIP = allCandidateIPs[0]
				}
				if publicIP == "" && len(allCandidateIPs) > 1 {
					for _, ip := range allCandidateIPs {
						if ip != privateIP {
							publicIP = ip
							break
						}
					}
				}
			}

			if uHostID != "" {
				allInstances = append(allInstances, CloudInstance{
					InstanceID: uHostID,
					Name:       name,
					PrivateIP:  privateIP,
					PublicIP:   publicIP,
					Status:     state,
					OS:         osName,
				})
			}
		}

		offset += limit
		if offset >= totalCount || len(uhostSet) < limit {
			break
		}
	}

	return allInstances, nil
}

// FetchAllUHostsFromCloud 全量多维度扫描云账号下的所有 UHost 实例 (匹配专有云多项目与可用区双重循环架构)
func (c *UCloudClient) FetchAllUHostsFromCloud() ([]CloudInstance, error) {
	log.Printf("[UCloud-Sync] >>> 开始扫描专有云主机: BaseURL=%s, PublicKey=%.8s... <<<", c.BaseURL, c.PublicKey)

	regionZones, err := c.GetRegionZones()
	if err != nil || len(regionZones) == 0 {
		log.Printf("[UCloud-Sync] 未获取到地域可用区组合 (err: %v)，将尝试默认扫描", err)
		regionZones = []RegionZoneItem{{Region: "", Zone: ""}}
	}

	projects, projErr := c.GetProjects()
	if projErr != nil || len(projects) == 0 {
		log.Printf("[UCloud-Sync] 未获取到多项目列表 (err: %v)，将尝试默认项目扫描", projErr)
		projects = []map[string]string{{"projectId": "", "projectName": "默认项目"}}
	}

	var allInstances []CloudInstance
	seenInstanceIDs := make(map[string]bool)
	var lastErr error
	scanSuccessCount := 0

	for _, rz := range regionZones {
		for _, proj := range projects {
			projectID := proj["projectId"]
			projName := proj["projectName"]

			// 策略 1: 带 Zone 查询
			hosts, err := c.DescribeUHostsWithZone(rz.Region, rz.Zone, projectID)
			if err != nil {
				lastErr = err
				// 如果带 Zone 失败，降级为不带 Zone 查询
				if rz.Zone != "" {
					hosts, err = c.DescribeUHostsWithZone(rz.Region, "", projectID)
				}
			}

			if err == nil {
				scanSuccessCount++
				for _, h := range hosts {
					if !seenInstanceIDs[h.InstanceID] {
						seenInstanceIDs[h.InstanceID] = true
						allInstances = append(allInstances, h)
						log.Printf("[UCloud-Sync] [发现主机] %s (ID:%s, 内网:%s, 外网/EIP:%s, 状态:%s) [地域:%s, 可用区:%s, 项目:%s]",
							h.Name, h.InstanceID, h.PrivateIP, h.PublicIP, h.Status, rz.Region, rz.Zone, projName)
					}
				}
			} else {
				lastErr = err
				log.Printf("[UCloud-Sync] [跳过或异常] 地域=%s 可用区=%s 项目=%s(%s): %v", rz.Region, rz.Zone, projName, projectID, err)
			}
		}
	}

	// 如果双重循环没有找到任何主机且完全没有成功过，返回最后的错误
	if len(allInstances) == 0 && scanSuccessCount == 0 && lastErr != nil {
		return nil, fmt.Errorf("专有云接口调用全部失败，最后一次错误: %w", lastErr)
	}

	log.Printf("[UCloud-Sync] >>> 扫描结束: 共成功匹配并抓取到 %d 台主机实例 <<<", len(allInstances))
	return allInstances, nil
}
