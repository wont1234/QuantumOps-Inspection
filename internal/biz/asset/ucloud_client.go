package asset

import (
	"crypto/sha1"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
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
		PublicKey:  publicKey,
		PrivateKey: privateKey,
		httpClient: &http.Client{
			Transport: tr,
			Timeout:   15 * time.Second,
		},
	}
}

// ComputeSignature 计算 UCloud 专有云标准的字典序 SHA1 签名
func (c *UCloudClient) ComputeSignature(params map[string]string) string {
	keys := make([]string, 0, len(params))
	for k := range params {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var sb strings.Builder
	for _, k := range keys {
		sb.WriteString(k)
		sb.WriteString(params[k])
	}
	sb.WriteString(c.PrivateKey)

	h := sha1.New()
	h.Write([]byte(sb.String()))
	return hex.EncodeToString(h.Sum(nil))
}

// Post 执行签名并发送表单 POST 请求
func (c *UCloudClient) Post(formData map[string]string) (map[string]interface{}, error) {
	if formData == nil {
		formData = make(map[string]string)
	}
	formData["PublicKey"] = c.PublicKey
	formData["Signature"] = c.ComputeSignature(formData)

	vals := url.Values{}
	for k, v := range formData {
		vals.Set(k, v)
	}

	resp, err := c.httpClient.Post(c.BaseURL, "application/x-www-form-urlencoded", strings.NewReader(vals.Encode()))
	if err != nil {
		return nil, fmt.Errorf("请求专有云接口失败: %w", err)
	}
	defer resp.Body.Close()

	bodyBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("读取响应数据失败: %w", err)
	}

	var result map[string]interface{}
	if err := json.Unmarshal(bodyBytes, &result); err != nil {
		return nil, fmt.Errorf("解析 JSON 失败: %w, 原始输出: %s", err, string(bodyBytes))
	}

	if retCode, ok := result["RetCode"].(float64); ok && retCode != 0 {
		msg, _ := result["Message"].(string)
		return nil, fmt.Errorf("云平台返回错误码 %d: %s", int(retCode), msg)
	}

	return result, nil
}

// UCloudRegion 专有云地域/可用区信息
type UCloudRegion struct {
	RegionName string `json:"region"`
	Zone       string `json:"zone"`
}

// GetRegions 获取地域列表
func (c *UCloudClient) GetRegions() ([]CloudRegion, error) {
	data, err := c.Post(map[string]string{
		"Action": "GetRegion",
	})
	if err != nil {
		return nil, err
	}

	regionsRaw, ok := data["Regions"].([]interface{})
	if !ok {
		return nil, fmt.Errorf("响应缺少 Regions 字段")
	}

	seen := make(map[string]bool)
	var regions []CloudRegion
	for _, item := range regionsRaw {
		rMap, ok := item.(map[string]interface{})
		if !ok {
			continue
		}
		rName, _ := rMap["Region"].(string)
		zoneName, _ := rMap["Zone"].(string)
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

// GetProjects 获取项目列表
func (c *UCloudClient) GetProjects() ([]map[string]string, error) {
	data, err := c.Post(map[string]string{
		"Action": "GetProjectList",
	})
	if err != nil {
		return nil, err
	}

	projectsRaw, ok := data["ProjectSet"].([]interface{})
	if !ok {
		return nil, nil
	}

	var projects []map[string]string
	for _, item := range projectsRaw {
		pMap, ok := item.(map[string]interface{})
		if !ok {
			continue
		}
		pID, _ := pMap["ProjectId"].(string)
		pName, _ := pMap["ProjectName"].(string)
		if pID != "" {
			projects = append(projects, map[string]string{
				"projectId":   pID,
				"projectName": pName,
			})
		}
	}
	return projects, nil
}

// DescribeAllUHosts 分页获取指定地域/项目下的所有云主机
func (c *UCloudClient) DescribeAllUHosts(region, projectID string) ([]CloudInstance, error) {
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
		if projectID != "" {
			reqData["ProjectId"] = projectID
		}

		resp, err := c.Post(reqData)
		if err != nil {
			return nil, err
		}

		totalCount := 0
		if tc, ok := resp["TotalCount"].(float64); ok {
			totalCount = int(tc)
		}

		uhostSet, ok := resp["UHostSet"].([]interface{})
		if !ok || len(uhostSet) == 0 {
			break
		}

		for _, item := range uhostSet {
			uMap, ok := item.(map[string]interface{})
			if !ok {
				continue
			}

			uHostID, _ := uMap["UHostId"].(string)
			name, _ := uMap["Name"].(string)
			state, _ := uMap["State"].(string)
			osName, _ := uMap["OsName"].(string)

			var privateIP, publicIP string
			if ipSet, ok := uMap["IPSet"].([]interface{}); ok {
				for _, ipItem := range ipSet {
					ipMap, ok := ipItem.(map[string]interface{})
					if !ok {
						continue
					}
					ipMode, _ := ipMap["IPMode"].(string)
					if ipMode != "IPv4" && ipMode != "" {
						continue
					}
					ipType, _ := ipMap["Type"].(string)
					ipAddr, _ := ipMap["IP"].(string)

					if strings.EqualFold(ipType, "Private") {
						privateIP = ipAddr
					} else if strings.EqualFold(ipType, "BGP") || strings.EqualFold(ipType, "Public") {
						publicIP = ipAddr
					}
				}
			}

			allInstances = append(allInstances, CloudInstance{
				InstanceID: uHostID,
				Name:       name,
				PrivateIP:  privateIP,
				PublicIP:   publicIP,
				Status:     state,
				OS:         osName,
			})
		}

		offset += limit
		if offset >= totalCount || len(uhostSet) < limit {
			break
		}
	}

	return allInstances, nil
}

// RegionZoneItem 专有云地域与可用区
type RegionZoneItem struct {
	Region string
	Zone   string
}

// GetRegionZones 获取所有地域与可用区组合
func (c *UCloudClient) GetRegionZones() ([]RegionZoneItem, error) {
	data, err := c.Post(map[string]string{
		"Action": "GetRegion",
	})
	if err != nil {
		return nil, err
	}

	regionsRaw, ok := data["Regions"].([]interface{})
	if !ok {
		return nil, fmt.Errorf("响应缺少 Regions 字段")
	}

	var items []RegionZoneItem
	for _, item := range regionsRaw {
		rMap, ok := item.(map[string]interface{})
		if !ok {
			continue
		}
		rName, _ := rMap["Region"].(string)
		zName, _ := rMap["Zone"].(string)
		if rName != "" {
			items = append(items, RegionZoneItem{
				Region: rName,
				Zone:   zName,
			})
		}
	}
	return items, nil
}

// FetchAllUHostsFromCloud 全量多维度扫描云账号下的所有 UHost 实例 (匹配 uapi.py 双重循环架构)
func (c *UCloudClient) FetchAllUHostsFromCloud() ([]CloudInstance, error) {
	regionZones, err := c.GetRegionZones()
	if err != nil || len(regionZones) == 0 {
		// 兜底一个默认地域
		regionZones = []RegionZoneItem{{Region: "", Zone: ""}}
	}

	projects, _ := c.GetProjects()
	if len(projects) == 0 {
		projects = []map[string]string{{"projectId": "", "projectName": "默认项目"}}
	}

	var allInstances []CloudInstance
	seenInstanceIDs := make(map[string]bool)

	for _, rz := range regionZones {
		for _, proj := range projects {
			projectID := proj["projectId"]
			limit := 100
			offset := 0

			for {
				reqData := map[string]string{
					"Action": "DescribeUHostInstance",
					"Limit":  strconv.Itoa(limit),
					"Offset": strconv.Itoa(offset),
				}
				if rz.Region != "" {
					reqData["Region"] = rz.Region
				}
				if rz.Zone != "" {
					reqData["Zone"] = rz.Zone
				}
				if projectID != "" {
					reqData["ProjectId"] = projectID
				}

				resp, err := c.Post(reqData)
				if err != nil {
					break
				}

				totalCount := 0
				if tc, ok := resp["TotalCount"].(float64); ok {
					totalCount = int(tc)
				}

				uhostSet, ok := resp["UHostSet"].([]interface{})
				if !ok || len(uhostSet) == 0 {
					break
				}

				for _, item := range uhostSet {
					uMap, ok := item.(map[string]interface{})
					if !ok {
						continue
					}

					uHostID, _ := uMap["UHostId"].(string)
					if uHostID == "" || seenInstanceIDs[uHostID] {
						continue
					}
					seenInstanceIDs[uHostID] = true

					name, _ := uMap["Name"].(string)
					state, _ := uMap["State"].(string)
					osName, _ := uMap["OsName"].(string)

					var privateIP, publicIP string
					if ipSet, ok := uMap["IPSet"].([]interface{}); ok {
						for _, ipItem := range ipSet {
							ipMap, ok := ipItem.(map[string]interface{})
							if !ok {
								continue
							}
							ipMode, _ := ipMap["IPMode"].(string)
							if ipMode != "IPv4" && ipMode != "" {
								continue
							}
							ipType, _ := ipMap["Type"].(string)
							ipAddr, _ := ipMap["IP"].(string)

							if strings.EqualFold(ipType, "Private") {
								privateIP = ipAddr
							} else if strings.EqualFold(ipType, "BGP") || strings.EqualFold(ipType, "Public") {
								publicIP = ipAddr
							}
						}
					}

					allInstances = append(allInstances, CloudInstance{
						InstanceID: uHostID,
						Name:       name,
						PrivateIP:  privateIP,
						PublicIP:   publicIP,
						Status:     state,
						OS:         osName,
					})
				}

				offset += limit
				if offset >= totalCount || len(uhostSet) < limit {
					break
				}
			}
		}
	}

	return allInstances, nil
}

