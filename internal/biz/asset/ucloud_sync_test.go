package asset

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

type memoryHostRepo struct {
	hosts       map[uint]*Host
	softDeleted map[uint]bool
	nextID      uint
}

func newMemoryHostRepo() *memoryHostRepo {
	return &memoryHostRepo{
		hosts:       make(map[uint]*Host),
		softDeleted: make(map[uint]bool),
		nextID:      1,
	}
}

func (r *memoryHostRepo) Create(ctx context.Context, host *Host) error {
	if host.ID == 0 {
		host.ID = r.nextID
		r.nextID++
	}
	copyHost := *host
	r.hosts[host.ID] = &copyHost
	delete(r.softDeleted, host.ID)
	return nil
}

func (r *memoryHostRepo) CreateOrUpdate(ctx context.Context, host *Host) error {
	return r.Create(ctx, host)
}

func (r *memoryHostRepo) Update(ctx context.Context, host *Host) error {
	copyHost := *host
	r.hosts[host.ID] = &copyHost
	return nil
}

func (r *memoryHostRepo) Delete(ctx context.Context, id uint) error {
	r.softDeleted[id] = true
	return nil
}

func (r *memoryHostRepo) GetByID(ctx context.Context, id uint) (*Host, error) {
	if r.softDeleted[id] {
		return nil, errors.New("not found")
	}
	h, ok := r.hosts[id]
	if !ok {
		return nil, errors.New("not found")
	}
	copyHost := *h
	return &copyHost, nil
}

func (r *memoryHostRepo) List(ctx context.Context, page, pageSize int, keyword string, groupIDs []uint, accessibleHostIDs []uint, status *int, collectMode, agentStatus, hostType string, cloudAccountID *uint) ([]*Host, int64, error) {
	return nil, 0, nil
}

func (r *memoryHostRepo) GetByGroupID(ctx context.Context, groupID uint) ([]*Host, error) {
	return nil, nil
}

func (r *memoryHostRepo) GetByIP(ctx context.Context, ip string) (*Host, error) {
	for id, h := range r.hosts {
		if r.softDeleted[id] {
			continue
		}
		if h.IP == ip {
			copyHost := *h
			return &copyHost, nil
		}
	}
	return nil, errors.New("not found")
}

func (r *memoryHostRepo) GetByCloudInstanceID(ctx context.Context, instanceID string) (*Host, error) {
	for id, h := range r.hosts {
		if r.softDeleted[id] {
			continue
		}
		if h.CloudInstanceID == instanceID {
			copyHost := *h
			return &copyHost, nil
		}
	}
	return nil, errors.New("not found")
}

func (r *memoryHostRepo) FindUnscopedByCloudInstanceOrIP(ctx context.Context, instanceID, privateIP, publicIP string) (*Host, error) {
	for _, h := range r.hosts {
		if instanceID != "" && h.CloudInstanceID == instanceID {
			copyHost := *h
			return &copyHost, nil
		}
	}
	for _, ip := range []string{privateIP, publicIP} {
		if ip == "" {
			continue
		}
		for _, h := range r.hosts {
			if h.IP == ip {
				copyHost := *h
				return &copyHost, nil
			}
		}
	}
	return nil, errors.New("not found")
}

func (r *memoryHostRepo) RestoreAndUpdate(ctx context.Context, host *Host) error {
	delete(r.softDeleted, host.ID)
	copyHost := *host
	r.hosts[host.ID] = &copyHost
	return nil
}

func (r *memoryHostRepo) GetByAgentID(ctx context.Context, agentID string) (*Host, error) {
	return nil, errors.New("not found")
}

func (r *memoryHostRepo) GetByAgentInstallTokenHash(ctx context.Context, tokenHash string) (*Host, error) {
	return nil, errors.New("not found")
}

func (r *memoryHostRepo) CountByCredentialID(ctx context.Context, credentialID uint) (int64, error) {
	return 0, nil
}

type memoryCloudAccountRepo struct {
	accounts map[uint]*CloudAccount
}

func (r *memoryCloudAccountRepo) Create(ctx context.Context, account *CloudAccount) error {
	return nil
}
func (r *memoryCloudAccountRepo) Update(ctx context.Context, account *CloudAccount) error {
	return nil
}
func (r *memoryCloudAccountRepo) Delete(ctx context.Context, id uint) error {
	return nil
}
func (r *memoryCloudAccountRepo) GetByID(ctx context.Context, id uint) (*CloudAccount, error) {
	a, ok := r.accounts[id]
	if !ok {
		return nil, errors.New("not found")
	}
	return a, nil
}
func (r *memoryCloudAccountRepo) List(ctx context.Context, page, pageSize int) ([]*CloudAccount, int64, error) {
	return nil, 0, nil
}
func (r *memoryCloudAccountRepo) GetAll(ctx context.Context) ([]*CloudAccount, error) {
	var res []*CloudAccount
	for _, a := range r.accounts {
		res = append(res, a)
	}
	return res, nil
}

func TestUCloudFetchByRegionParsesSpecsEIPAndProjectFallback(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		action := r.FormValue("Action")
		if action == "" {
			action = r.URL.Query().Get("Action")
		}
		projectID := r.FormValue("ProjectId")
		if projectID == "" {
			projectID = r.URL.Query().Get("ProjectId")
		}

		var payload map[string]interface{}
		switch action {
		case "GetRegion":
			payload = map[string]interface{}{
				"RetCode": 0,
				"Regions": []map[string]interface{}{
					{"Region": "cn-cq", "Zone": "cn-cq-01"},
				},
			}
		case "DescribeEIP":
			payload = map[string]interface{}{
				"RetCode":    0,
				"TotalCount": 1,
				"EIPSet": []map[string]interface{}{
					{
						"Resource": map[string]interface{}{"ResourceId": "uhost-001"},
						"EIPAddr":  []map[string]interface{}{{"IP": "10.68.10.20"}},
					},
				},
			}
		case "GetProjectList":
			payload = map[string]interface{}{
				"RetCode": 0,
				"ProjectSet": []map[string]interface{}{
					{"ProjectId": "org-1001", "ProjectName": "核心生产项目"},
				},
			}
		case "DescribeUHostInstance":
			if projectID == "" {
				// 模拟全局不带 ProjectId 时返回为空，触发按项目回退查询
				payload = map[string]interface{}{
					"RetCode":    0,
					"TotalCount": 0,
					"UHostSet":   []interface{}{},
				}
			} else {
				payload = map[string]interface{}{
					"RetCode":    0,
					"TotalCount": 2,
					"UHostSet": []map[string]interface{}{
						{
							"UHostId":   "uhost-001",
							"Name":      "prod-api-01",
							"HostName":  "prod-api-01.internal",
							"State":     "Running",
							"OsName":    "CentOS 7.9 64位",
							"Arch":      "x86_64",
							"Zone":      "cn-cq-01",
							"CPU":       8,
							"Memory":    16384,
							"Tag":       "订单中心",
							"UHostType": "N2",
							"Remark":    "核心网关节点",
							"DiskSet": []map[string]interface{}{
								{"Size": 40},
								{"Size": 200},
							},
							"IPSet": []map[string]interface{}{
								{"Type": "Private", "IP": "192.168.10.20", "IPMode": "IPv4"},
							},
						},
						{
							"UHostId":  "uhost-002",
							"Name":     "test-worker-02",
							"State":    "Stopped",
							"OsName":   "Ubuntu 22.04",
							"Zone":     "cn-cq-02",
							"CPU":      4,
							"Memory":   16, // 专有云部分网关按 GB 返回，应自动转为 16384 MB
							"DiskSpace": 100,
							"IPSet": []map[string]interface{}{
								{"Type": "Private", "IP": "192.168.10.21", "IPMode": "IPv4"},
								{"Type": "BGP", "IP": "10.110.5.21", "IPMode": "IPv4"},
							},
						},
					},
				}
			}
		default:
			payload = map[string]interface{}{"RetCode": 0}
		}

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(payload)
	}))
	defer server.Close()

	client := NewUCloudClient(server.URL, "pub", "priv")
	instances, err := client.FetchUHostsByRegion("cn-cq")
	if err != nil {
		t.Fatalf("FetchUHostsByRegion failed: %v", err)
	}
	if len(instances) != 2 {
		t.Fatalf("expected 2 instances, got %d", len(instances))
	}

	first := instances[0]
	if first.PrivateIP != "192.168.10.20" || first.PublicIP != "10.68.10.20" {
		t.Fatalf("unexpected IPs on first instance: priv=%s pub=%s", first.PrivateIP, first.PublicIP)
	}
	if first.CPU != 8 || first.MemoryMB != 16384 || first.DiskGB != 240 {
		t.Fatalf("unexpected specs on first instance: cpu=%d memMB=%d diskGB=%d", first.CPU, first.MemoryMB, first.DiskGB)
	}
	if first.ProjectName != "核心生产项目" || first.Tag != "订单中心" || first.Zone != "cn-cq-01" || first.Region != "cn-cq" {
		t.Fatalf("unexpected metadata on first instance: %+v", first)
	}

	second := instances[1]
	if second.MemoryMB != 16384 || second.DiskGB != 100 || second.PublicIP != "10.110.5.21" {
		t.Fatalf("unexpected normalized specs on second instance: %+v", second)
	}
}

func TestSyncCloudAccountHostsDetailedAndToInfoVO(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		action := r.FormValue("Action")
		var payload map[string]interface{}
		switch action {
		case "GetRegion":
			payload = map[string]interface{}{
				"RetCode": 0,
				"Regions": []map[string]interface{}{{"Region": "cn-cq", "Zone": "cn-cq-01"}},
			}
		case "DescribeEIP":
			payload = map[string]interface{}{"RetCode": 0, "TotalCount": 0, "EIPSet": []interface{}{}}
		case "DescribeUHostInstance":
			payload = map[string]interface{}{
				"RetCode":    0,
				"TotalCount": 1,
				"UHostSet": []map[string]interface{}{
					{
						"UHostId":  "uhost-sync-1",
						"Name":     "uc-node-01",
						"HostName": "uc-node-01",
						"State":    "Running",
						"OsName":   "Kylin V10",
						"Arch":     "arm64",
						"Zone":     "cn-cq-01",
						"CPU":      16,
						"Memory":   32768,
						"DiskSet":  []map[string]interface{}{{"Size": 500}},
						"Tag":      "K8s节点",
						"IPSet": []map[string]interface{}{
							{"Type": "Private", "IP": "192.168.88.10"},
							{"Type": "BGP", "IP": "10.68.88.10"},
						},
					},
				},
			}
		default:
			payload = map[string]interface{}{"RetCode": 0}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(payload)
	}))
	defer server.Close()

	account := &CloudAccount{
		Name:      "UC专有云账号",
		Provider:  "ucloud",
		AccessKey: "pub",
		SecretKey: "priv",
		BaseURL:   server.URL,
		Status:    1,
	}
	account.ID = 11

	cloudRepo := &memoryCloudAccountRepo{accounts: map[uint]*CloudAccount{11: account}}
	hostRepo := newMemoryHostRepo()
	hostUC := NewHostUseCase(hostRepo, nil, nil, cloudRepo)
	cloudUC := NewCloudAccountUseCase(cloudRepo)

	// 1. 首次同步入库
	res, err := cloudUC.SyncCloudAccountHostsDetailed(context.Background(), 11, 5, hostUC)
	if err != nil {
		t.Fatalf("first sync failed: %v", err)
	}
	if res.CreatedCount != 1 || res.UpdatedCount != 0 || res.FailedCount != 0 || res.TotalFetched != 1 {
		t.Fatalf("unexpected first sync stats: %+v", res)
	}

	// 验证 HostUseCase.toInfoVO 完整输出 EIP、CloudProviderText 与规格
	saved, err := hostRepo.GetByCloudInstanceID(context.Background(), "uhost-sync-1")
	if err != nil {
		t.Fatalf("expected host in repo: %v", err)
	}
	saved.CreatedAt = time.Now()
	saved.UpdatedAt = time.Now()
	_ = hostRepo.Update(context.Background(), saved)

	vo, err := hostUC.GetByID(context.Background(), saved.ID)
	if err != nil {
		t.Fatalf("GetByID failed: %v", err)
	}
	if vo.IP != "192.168.88.10" || vo.EIP != "10.68.88.10" {
		t.Fatalf("expected dual IPs in VO, got ip=%q eip=%q", vo.IP, vo.EIP)
	}
	if vo.CloudProviderText != "UCloud专有云" || vo.CloudAccountName != "UC专有云账号" {
		t.Fatalf("expected cloud provider & account name in VO, got provider=%q acc=%q", vo.CloudProviderText, vo.CloudAccountName)
	}
	if vo.CPUCores != 16 || vo.MemoryTotal != 32768*1024*1024 || vo.DiskTotal != 500*1024*1024*1024 {
		t.Fatalf("unexpected hardware specs in VO: cpu=%d mem=%d disk=%d", vo.CPUCores, vo.MemoryTotal, vo.DiskTotal)
	}
	if vo.Status != 1 || len(vo.Tags) == 0 {
		t.Fatalf("expected online status and tags in VO, got status=%d tags=%v", vo.Status, vo.Tags)
	}

	// 2. 模拟软删除后再次同步，应自动恢复并记为 UpdatedCount=1
	_ = hostRepo.Delete(context.Background(), saved.ID)
	res2, err := cloudUC.SyncCloudAccountHostsDetailed(context.Background(), 11, 0, hostUC)
	if err != nil {
		t.Fatalf("second sync failed: %v", err)
	}
	if res2.UpdatedCount != 1 || res2.CreatedCount != 0 {
		t.Fatalf("expected soft-deleted host restored as updated, got %+v", res2)
	}
	restored, err := hostRepo.GetByCloudInstanceID(context.Background(), "uhost-sync-1")
	if err != nil || restored.ID != saved.ID {
		t.Fatalf("expected restored host id=%d, got err=%v", saved.ID, err)
	}
}
