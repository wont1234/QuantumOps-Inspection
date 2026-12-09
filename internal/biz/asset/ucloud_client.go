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
			Timeout:   10 * time.Second,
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

// helper: 尝试从 map 中提取整数（兼容 float64/int/json.Number/string）
func getIntFromMap(m map[string]interface{}, keys ...string) int {
	for _, k := range keys {
		val, exists := m[k]
		if !exists || val == nil {
			continue
		}
		switch v := val.(type) {
		case float64:
			if v > 0 {
				return int(v)
			}
		case float32:
			if v > 0 {
				return int(v)
			}
		case int:
			if v > 0 {
				return v
			}
		case int64:
			if v > 0 {
				return int(v)
			}
		case json.Number:
			if i, err := v.Int64(); err == nil && i > 0 {
				return int(i)
			}
		case string:
			trimmed := strings.TrimSpace(v)
			if trimmed != "" {
				if i, err := strconv.Atoi(trimmed); err == nil && i > 0 {
					return i
				}
			}
		}
	}
	return 0
}

// normalizeMemoryMB 规范化云主机内存大小（单位 MB；兼容部分专有云接口以 GB 返回）
func normalizeMemoryMB(raw int) int {
	if raw <= 0 {
		return 0
	}
	if raw <= 512 {
		return raw * 1024
	}
	return raw
}

// extractUHostDiskGB 提取 UHost 磁盘总容量（单位 GB）
func extractUHostDiskGB(uMap map[string]interface{}) int {
	totalGB := 0
	if diskSet := getSliceFromMap(uMap, "DiskSet", "Disks", "DataDisks"); len(diskSet) > 0 {
		for _, item := range diskSet {
			dMap, ok := item.(map[string]interface{})
			if !ok {
				continue
			}
			totalGB += getIntFromMap(dMap, "Size", "DiskSize", "size")
		}
	}
	if totalGB > 0 {
		return totalGB
	}
	return getIntFromMap(uMap, "TotalDiskSpace", "DiskSpace", "Disk", "TotalDiskSize")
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
			hostname := getStringFromMap(uMap, "HostName", "Hostname", "hostname")
			state := getStringFromMap(uMap, "State", "Status", "state")
			osName := getStringFromMap(uMap, "OsName", "OS", "os_name")
			instRegion := getStringFromMap(uMap, "Region", "RegionId", "region")
			if instRegion == "" {
				instRegion = region
			}
			instZone := getStringFromMap(uMap, "Zone", "ZoneId", "zone")
			if instZone == "" {
				instZone = zone
			}
			cpuCores := getIntFromMap(uMap, "CPU", "Cpu", "VCPU", "vcpu", "CpuCores")
			memoryMB := normalizeMemoryMB(getIntFromMap(uMap, "Memory", "Mem", "MemorySize", "memory"))
			diskGB := extractUHostDiskGB(uMap)
			arch := getStringFromMap(uMap, "Arch", "OsArch", "CPUArch", "CPUPlatform")
			tag := getStringFromMap(uMap, "Tag", "BusinessGroup", "GroupName")
			machineType := getStringFromMap(uMap, "UHostType", "MachineType", "HostType")
			remark := getStringFromMap(uMap, "Remark", "Comment", "Description")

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

			var privateIP, publicIP string

			// 1. 优先从 IPSet 根据专有云原生 Type 精准提取
			// 规范：Type=="Private" 为物理内网 IP；Type=="BGP"/"Public"/"External" 为弹性外网/专网 EIP
			if ipSet, ok := uMap["IPSet"].([]interface{}); ok {
				for _, ipItem := range ipSet {
					if ipMap, ok := ipItem.(map[string]interface{}); ok {
						ip := getStringFromMap(ipMap, "IP", "ip", "Ip", "Address")
						ipType := strings.ToLower(getStringFromMap(ipMap, "Type", "type"))
						ipMode := getStringFromMap(ipMap, "IPMode", "ipMode")
						if ipMode != "" && ipMode != "IPv4" {
							continue
						}
						if ip == "" || strings.Contains(ip, ":") {
							continue
						}
						addIP(ip)
						if ipType == "private" {
							if privateIP == "" {
								privateIP = ip
							}
						} else if ipType == "bgp" || ipType == "public" || ipType == "external" {
							if publicIP == "" {
								publicIP = ip
							}
						}
					}
				}
			}

			// 2. 从 EIPSet 提取独立弹性 IP
			if eipSet := getSliceFromMap(uMap, "EIPSet", "EipSet", "EIPs", "Eips"); len(eipSet) > 0 {
				for _, eipItem := range eipSet {
					var eip string
					if eipMap, ok := eipItem.(map[string]interface{}); ok {
						eip = getStringFromMap(eipMap, "EIP", "Eip", "IP", "ip", "Ip", "EIPAddr")
					} else if eipStr, ok := eipItem.(string); ok {
						eip = eipStr
					}
					if eip != "" && !strings.Contains(eip, ":") {
						addIP(eip)
						if publicIP == "" {
							publicIP = eip
						}
					}
				}
			}

			// 3. 从单字段提取
			if priv := getStringFromMap(uMap, "PrivateIP", "PrivateIp", "VpcIP", "VPCIP"); priv != "" {
				addIP(priv)
				if privateIP == "" {
					privateIP = priv
				}
			}
			if pub := getStringFromMap(uMap, "PublicIP", "PublicIp", "EIP", "Eip", "BGP", "ExternalIP"); pub != "" {
				addIP(pub)
				if publicIP == "" {
					publicIP = pub
				}
			}

			// 4. 网段特征智能兜底分类（解决部分只给了单 IP 列表未带明确 Type 的情况）
			// 规约：
			// - 物理内网：192.168.*, 172.16-31.*, 10.x (除 10.68.* 与 10.110.* 之外)
			// - 弹性 EIP：10.68.* (GDC 专网 EIP), 10.110.* (龙兴工厂专网 EIP), 以及公网 IP
			for _, ip := range allCandidateIPs {
				if ip == privateIP || ip == publicIP {
					continue
				}
				if strings.HasPrefix(ip, "192.168.") || strings.HasPrefix(ip, "172.") {
					if privateIP == "" {
						privateIP = ip
					}
				} else if strings.HasPrefix(ip, "10.68.") || strings.HasPrefix(ip, "10.110.") {
					if publicIP == "" {
						publicIP = ip
					}
				} else if strings.HasPrefix(ip, "10.") {
					// 其余 10.* 段优先补给内网
					if privateIP == "" {
						privateIP = ip
					}
				} else {
					// 公网 IP
					if publicIP == "" {
						publicIP = ip
					}
				}
			}

			// 如果只有 1 个 IP 且还没分类
			if len(allCandidateIPs) == 1 {
				singleIP := allCandidateIPs[0]
				if strings.HasPrefix(singleIP, "10.68.") || strings.HasPrefix(singleIP, "10.110.") {
					if publicIP == "" {
						publicIP = singleIP
					}
				} else {
					if privateIP == "" {
						privateIP = singleIP
					}
				}
			} else if len(allCandidateIPs) > 1 {
				// 如果分类后仍有缺失，按候选列表兜底补充
				if privateIP == "" && len(allCandidateIPs) > 0 {
					for _, ip := range allCandidateIPs {
						if ip != publicIP {
							privateIP = ip
							break
						}
					}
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
					InstanceID:  uHostID,
					Name:        name,
					Hostname:    hostname,
					PrivateIP:   privateIP,
					PublicIP:    publicIP,
					Status:      state,
					OS:          osName,
					Arch:        arch,
					Region:      instRegion,
					Zone:        instZone,
					CPU:         cpuCores,
					MemoryMB:    memoryMB,
					DiskGB:      diskGB,
					Tag:         tag,
					MachineType: machineType,
					Remark:      remark,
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

// DescribeAllEIPs 获取指定地域与项目下的全部弹性公网 IP 及其绑定的 ResourceID (UHostID)
func (c *UCloudClient) DescribeAllEIPs(region, projectID string) (map[string]string, error) {
	eipMap := make(map[string]string) // uhostID -> EIP
	limit := 100
	offset := 0

	for {
		reqData := map[string]string{
			"Action": "DescribeEIP",
			"Limit":  strconv.Itoa(limit),
			"Offset": strconv.Itoa(offset),
		}
		if region != "" {
			reqData["Region"] = region
		}
		if projectID != "" {
			reqData["ProjectId"] = projectID
		}

		resp, err := c.DoRequest(reqData)
		if err != nil {
			return eipMap, err
		}

		totalCount := 0
		if tc, ok := resp["TotalCount"].(float64); ok {
			totalCount = int(tc)
		}

		eipSet := getSliceFromMap(resp, "EIPSet", "EipSet", "EIPs", "Eips", "Data")
		if len(eipSet) == 0 {
			break
		}

		for _, item := range eipSet {
			eMap, ok := item.(map[string]interface{})
			if !ok {
				continue
			}

			var boundUHostID string
			if res, ok := eMap["Resource"].(map[string]interface{}); ok {
				boundUHostID = getStringFromMap(res, "ResourceId", "ResourceID", "Id", "id")
			}
			if boundUHostID == "" {
				boundUHostID = getStringFromMap(eMap, "ResourceId", "ResourceID", "UHostId")
			}

			var eipAddr string
			if addrList, ok := eMap["EIPAddr"].([]interface{}); ok && len(addrList) > 0 {
				if addrMap, ok := addrList[0].(map[string]interface{}); ok {
					eipAddr = getStringFromMap(addrMap, "IP", "ip", "Ip")
				}
			}
			if eipAddr == "" {
				eipAddr = getStringFromMap(eMap, "EIP", "Eip", "IP", "ip", "Ip", "EIPAddr")
			}

			if boundUHostID != "" && eipAddr != "" {
				eipMap[boundUHostID] = eipAddr
			}
		}

		offset += limit
		if offset >= totalCount || len(eipSet) < limit {
			break
		}
	}
	return eipMap, nil
}

// FetchUHostsByRegion 按指定地域获取云主机列表并融合弹性 EIP（传入空或 "all" 时全量扫描所有地域与项目）
func (c *UCloudClient) FetchUHostsByRegion(region string) ([]CloudInstance, error) {
	trimmedRegion := strings.TrimSpace(region)
	if trimmedRegion == "" || strings.EqualFold(trimmedRegion, "all") {
		return c.FetchAllUHostsFromCloud()
	}

	eipMap, _ := c.DescribeAllEIPs(trimmedRegion, "")
	var allInstances []CloudInstance
	seenInstanceIDs := make(map[string]bool)

	globalHosts, err := c.DescribeUHostsWithZone(trimmedRegion, "", "")
	if err == nil && len(globalHosts) > 0 {
		for _, h := range globalHosts {
			if !seenInstanceIDs[h.InstanceID] {
				seenInstanceIDs[h.InstanceID] = true
				if h.Region == "" {
					h.Region = trimmedRegion
				}
				if h.PublicIP == "" && eipMap[h.InstanceID] != "" {
					h.PublicIP = eipMap[h.InstanceID]
				}
				allInstances = append(allInstances, h)
			}
		}
		return allInstances, nil
	}

	// 若全局查询为空，按项目列表逐项目遍历拉取
	projects, projErr := c.GetProjects()
	if projErr == nil && len(projects) > 0 {
		var lastProjErr error
		for _, proj := range projects {
			pID := proj["projectId"]
			pName := proj["projectName"]
			if pID == "" {
				continue
			}
			hosts, pErr := c.DescribeUHostsWithZone(trimmedRegion, "", pID)
			if pErr != nil {
				lastProjErr = pErr
				continue
			}
			for _, h := range hosts {
				if !seenInstanceIDs[h.InstanceID] {
					seenInstanceIDs[h.InstanceID] = true
					if h.Region == "" {
						h.Region = trimmedRegion
					}
					if h.ProjectName == "" {
						h.ProjectName = pName
					}
					if h.PublicIP == "" && eipMap[h.InstanceID] != "" {
						h.PublicIP = eipMap[h.InstanceID]
					}
					allInstances = append(allInstances, h)
				}
			}
		}
		if len(allInstances) == 0 && lastProjErr != nil {
			return nil, lastProjErr
		}
		return allInstances, nil
	}

	if err != nil {
		return nil, err
	}
	return allInstances, nil
}

// FetchAllUHostsFromCloud 全量高效扫描云账号下的所有 UHost 实例并融合弹性 EIP
func (c *UCloudClient) FetchAllUHostsFromCloud() ([]CloudInstance, error) {
	log.Printf("[UCloud-Sync] >>> 开始极速同步专有云主机: BaseURL=%s, PublicKey=%.8s... <<<", c.BaseURL, c.PublicKey)

	// 1. 获取地域列表并提取去重后的唯一 Region 集合
	regions, _ := c.GetRegions()
	uniqueRegions := make([]string, 0, 4)
	seenReg := make(map[string]bool)
	for _, r := range regions {
		rVal := strings.TrimSpace(r.Value)
		if rVal != "" && !seenReg[rVal] {
			seenReg[rVal] = true
			uniqueRegions = append(uniqueRegions, rVal)
		}
	}
	if len(uniqueRegions) == 0 {
		uniqueRegions = []string{""}
	}

	// 2. 预先极速获取弹性 EIP 绑定字典 (按地域查询，绝不按 Zone 循环)
	allEipMap := make(map[string]string)
	for _, reg := range uniqueRegions {
		eips, err := c.DescribeAllEIPs(reg, "")
		if err == nil && len(eips) > 0 {
			for uid, val := range eips {
				allEipMap[uid] = val
			}
		}
	}
	log.Printf("[UCloud-Sync] 专有云 DescribeEIP 快速获取到 %d 个弹性 IP 绑定关系", len(allEipMap))

	// 3. 多维度拉取云主机 (全局优先 + Region 级批量查询，彻底消除笛卡尔积)
	var allInstances []CloudInstance
	seenInstanceIDs := make(map[string]bool)
	var lastErr error

	for _, reg := range uniqueRegions {
		// 策略 A：优先尝试全局查询（不限定 Zone 与 ProjectId）
		globalHosts, err := c.DescribeUHostsWithZone(reg, "", "")
		if err == nil && len(globalHosts) > 0 {
			for _, h := range globalHosts {
				if !seenInstanceIDs[h.InstanceID] {
					seenInstanceIDs[h.InstanceID] = true
					if h.Region == "" {
						h.Region = reg
					}
					if h.PublicIP == "" && allEipMap[h.InstanceID] != "" {
						h.PublicIP = allEipMap[h.InstanceID]
					}
					allInstances = append(allInstances, h)
					log.Printf("[UCloud-Sync] [发现主机] %s (ID:%s, 内网:%s, 外网/EIP:%s, 状态:%s) [地域:%s]",
						h.Name, h.InstanceID, h.PrivateIP, h.PublicIP, h.Status, reg)
				}
			}
			log.Printf("[UCloud-Sync] 地域=%s 全局单次直接命中并拉取 %d 台云主机", reg, len(globalHosts))
			continue
		}
		if err != nil {
			lastErr = err
		}

		// 策略 B：若全局返回为空，再获取项目列表按项目进行 Region 级遍历
		projects, projErr := c.GetProjects()
		if projErr == nil && len(projects) > 0 {
			for _, proj := range projects {
				pID := proj["projectId"]
				pName := proj["projectName"]
				if pID == "" {
					continue
				}
				hosts, pErr := c.DescribeUHostsWithZone(reg, "", pID)
				if pErr == nil {
					for _, h := range hosts {
						if !seenInstanceIDs[h.InstanceID] {
							seenInstanceIDs[h.InstanceID] = true
							if h.Region == "" {
								h.Region = reg
							}
							if h.ProjectName == "" {
								h.ProjectName = pName
							}
							if h.PublicIP == "" && allEipMap[h.InstanceID] != "" {
								h.PublicIP = allEipMap[h.InstanceID]
							}
							allInstances = append(allInstances, h)
							log.Printf("[UCloud-Sync] [发现主机] %s (ID:%s, 内网:%s, 外网/EIP:%s, 状态:%s) [地域:%s, 项目:%s]",
								h.Name, h.InstanceID, h.PrivateIP, h.PublicIP, h.Status, reg, pName)
						}
					}
				} else {
					lastErr = pErr
				}
			}
		}
	}

	if len(allInstances) == 0 && lastErr != nil {
		return nil, fmt.Errorf("专有云接口调用失败: %w", lastErr)
	}

	log.Printf("[UCloud-Sync] >>> 扫描结束: 成功抓取 %d 台主机实例 (耗时极短，已融合弹性EIP) <<<", len(allInstances))
	return allInstances, nil
}

