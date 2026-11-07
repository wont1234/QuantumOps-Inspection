package service

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/schema"

	"github.com/ydcloud-dy/opshub/plugins/kubernetes/model"
)

type schedulerTestDialector struct{}

func (schedulerTestDialector) Name() string                    { return "mysql" }
func (schedulerTestDialector) Initialize(*gorm.DB) error       { return nil }
func (schedulerTestDialector) Migrator(*gorm.DB) gorm.Migrator { return nil }
func (schedulerTestDialector) DataTypeOf(*schema.Field) string { return "text" }
func (schedulerTestDialector) DefaultValueOf(*schema.Field) clause.Expression {
	return clause.Expr{SQL: "NULL"}
}
func (schedulerTestDialector) BindVarTo(writer clause.Writer, _ *gorm.Statement, _ interface{}) {
	_ = writer.WriteByte('?')
}
func (schedulerTestDialector) QuoteTo(writer clause.Writer, value string) {
	_ = writer.WriteByte('`')
	_, _ = writer.WriteString(value)
	_ = writer.WriteByte('`')
}
func (schedulerTestDialector) Explain(sql string, _ ...interface{}) string { return sql }

func newSchedulerTestService(t *testing.T) *InspectionService {
	t.Helper()
	db, err := gorm.Open(schedulerTestDialector{}, &gorm.Config{DryRun: true, DisableAutomaticPing: true})
	if err != nil {
		t.Fatal(err)
	}
	return NewInspectionService(db, nil)
}

func TestNextCronTimeRequiresFiveFields(t *testing.T) {
	from := time.Date(2026, 11, 7, 8, 0, 0, 0, time.UTC)
	for _, expr := range []string{"@every 1m", "@daily", "0 9 * *", "0 9 * * * *"} {
		if _, err := nextCronTime(expr, "Asia/Shanghai", from); err == nil {
			t.Errorf("nextCronTime(%q) 应拒绝非五位Cron", expr)
		}
	}
	got, err := nextCronTime("0 9 * * *", "Asia/Shanghai", from)
	if err != nil {
		t.Fatal(err)
	}
	want := time.Date(2026, 11, 8, 1, 0, 0, 0, time.UTC)
	if !got.Equal(want) || !got.After(from) {
		t.Fatalf("下一次执行时间=%s, want %s且严格晚于from", got, want)
	}
}

func TestValidateInspectionScheduleRequest(t *testing.T) {
	from := time.Date(2026, 11, 7, 8, 0, 0, 0, time.UTC)
	req := model.InspectionScheduleRequest{
		Name: " 每日巡检 ", ClusterIDs: []uint64{2, 1, 2}, CronExpr: " 0 9 * * * ", Enabled: true,
		Options: model.InspectionOptions{CheckCluster: true},
	}
	got, next, err := validateInspectionScheduleRequest(req, from)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "每日巡检" || got.Timezone != "Asia/Shanghai" || !reflect.DeepEqual(got.ClusterIDs, []uint64{2, 1}) {
		t.Fatalf("计划规范化结果=%+v", got)
	}
	if next == nil || !next.After(from) {
		t.Fatalf("启用计划下次执行时间=%v", next)
	}
	req.Enabled = false
	if _, next, err = validateInspectionScheduleRequest(req, from); err != nil || next != nil {
		t.Fatalf("停用计划 next=%v err=%v", next, err)
	}
	req.Options = model.InspectionOptions{}
	if _, _, err = validateInspectionScheduleRequest(req, from); !errors.Is(err, ErrInvalidInspectionSchedule) {
		t.Fatalf("空检查项错误=%v", err)
	}
}

func TestInspectionAccessOwnerOrClusterPermission(t *testing.T) {
	s := newSchedulerTestService(t)
	s.clusterAccess = func(_ context.Context, clusterID, userID uint64) (bool, error) {
		return clusterID == 7 && userID == 22, nil
	}
	for _, tt := range []struct {
		name       string
		inspection model.ClusterInspection
		userID     uint64
		want       bool
	}{
		{name: "发起人", inspection: model.ClusterInspection{ClusterID: 1, UserID: 11}, userID: 11, want: true},
		{name: "集群权限", inspection: model.ClusterInspection{ClusterID: 7, UserID: 11}, userID: 22, want: true},
		{name: "无权限", inspection: model.ClusterInspection{ClusterID: 8, UserID: 11}, userID: 22, want: false},
		{name: "匿名", inspection: model.ClusterInspection{ClusterID: 7, UserID: 11}, userID: 0, want: false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := s.hasInspectionAccess(context.Background(), tt.inspection, tt.userID)
			if err != nil || got != tt.want {
				t.Fatalf("hasInspectionAccess()=%v, %v; want %v", got, err, tt.want)
			}
		})
	}
}

func TestFilterScheduleCreatorAccess(t *testing.T) {
	s := newSchedulerTestService(t)
	s.clusterAccess = func(_ context.Context, clusterID, userID uint64) (bool, error) {
		return userID == 11 && clusterID != 2, nil
	}
	scheduler := NewInspectionScheduler(s.db, s)
	allowed, skipped, err := scheduler.filterScheduleCreatorAccess(context.Background(), []uint64{1, 2, 3}, 11)
	if err != nil || skipped != 1 || !reflect.DeepEqual(allowed, []uint64{1, 3}) {
		t.Fatalf("权限过滤 allowed=%v skipped=%d err=%v", allowed, skipped, err)
	}
}

func TestStartInspectionRejectsWholeBatchOnAnyDeniedCluster(t *testing.T) {
	s := newSchedulerTestService(t)
	var checked []uint64
	s.clusterAccess = func(_ context.Context, clusterID, userID uint64) (bool, error) {
		checked = append(checked, clusterID)
		return userID == 11 && clusterID == 1, nil
	}
	inspections, err := s.StartInspection(context.Background(), &model.StartInspectionRequest{
		ClusterIDs: []uint64{1, 2, 1}, UserID: 11, Options: model.InspectionOptions{CheckCluster: true},
	})
	if !errors.Is(err, ErrInspectionAccessDenied) || inspections != nil {
		t.Fatalf("越权批量启动 inspections=%v err=%v", inspections, err)
	}
	if !reflect.DeepEqual(checked, []uint64{1, 2}) {
		t.Fatalf("权限检查集群顺序=%v", checked)
	}
}

func TestRunScheduleRejectsLegacyEmptyConfiguration(t *testing.T) {
	for _, tt := range []struct {
		name       string
		clusterIDs string
		options    string
	}{
		{name: "空集群", clusterIDs: "[]", options: `{"checkCluster":true}`},
		{name: "空检查项", clusterIDs: "[1]", options: `{}`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := newSchedulerTestService(t)
			s.clusterAdmin = func(context.Context, uint64, uint64) (bool, error) { return true, nil }
			if err := s.db.Callback().Query().Before("gorm:query").Register("test:legacy_schedule", func(tx *gorm.DB) {
				if dest, ok := tx.Statement.Dest.(*model.ClusterInspectionSchedule); ok {
					*dest = model.ClusterInspectionSchedule{
						ID: 1, Name: "legacy", ClusterIDs: tt.clusterIDs, Options: tt.options,
						CronExpr: "0 9 * * *", Timezone: "Asia/Shanghai", CreatedBy: 11,
					}
				}
			}); err != nil {
				t.Fatal(err)
			}
			scheduler := NewInspectionScheduler(s.db, s)
			inspections, err := scheduler.RunSchedule(context.Background(), 1, 11)
			if !errors.Is(err, ErrInvalidInspectionSchedule) || inspections != nil {
				t.Fatalf("非法旧计划 inspections=%v err=%v", inspections, err)
			}
		})
	}
}

func TestUniqueClusterIDs(t *testing.T) {
	got := uniqueClusterIDs([]uint64{3, 1, 3, 2, 1})
	want := []uint64{3, 1, 2}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("uniqueClusterIDs()=%v, want %v", got, want)
	}
}

func TestPendingInspectionInsertHasNoZeroStartTime(t *testing.T) {
	s := newSchedulerTestService(t)
	inspection := &model.ClusterInspection{ClusterID: 1, ClusterName: "cluster-a", Status: model.InspectionStatusPending}
	result := s.db.Create(inspection)
	if result.Error != nil {
		t.Fatal(result.Error)
	}
	for _, value := range result.Statement.Vars {
		if timestamp, ok := value.(time.Time); ok && timestamp.IsZero() {
			t.Fatal("pending 巡检记录不应写入 0000-00-00 零时间")
		}
	}
}

func TestScheduledInspectionConcurrencyAndState(t *testing.T) {
	s := newSchedulerTestService(t)
	s.timeout = time.Second
	var active atomic.Int32
	var maxActive atomic.Int32
	s.runner = func(_ context.Context, inspection *model.ClusterInspection, _ model.InspectionOptions) {
		if inspection.Status != model.InspectionStatusRunning {
			t.Errorf("任务进入执行器时状态=%s, want running", inspection.Status)
		}
		if inspection.StartTime == nil {
			t.Error("任务进入执行器时应已记录实际开始时间")
		}
		current := active.Add(1)
		for {
			previous := maxActive.Load()
			if current <= previous || maxActive.CompareAndSwap(previous, current) {
				break
			}
		}
		time.Sleep(20 * time.Millisecond)
		active.Add(-1)
		inspection.Status = model.InspectionStatusCompleted
	}

	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(id uint64) {
			defer wg.Done()
			s.runScheduledInspection(&model.ClusterInspection{ID: id, ClusterID: id, Status: model.InspectionStatusPending}, model.InspectionOptions{})
		}(uint64(i + 1))
	}
	wg.Wait()
	if got := maxActive.Load(); got > inspectionConcurrency {
		t.Fatalf("并发峰值=%d, 应不超过%d", got, inspectionConcurrency)
	}
}

func TestScheduledInspectionFailureIsolation(t *testing.T) {
	s := newSchedulerTestService(t)
	s.runner = func(_ context.Context, inspection *model.ClusterInspection, _ model.InspectionOptions) {
		if inspection.ClusterID == 2 {
			panic("test panic")
		}
		inspection.Status = model.InspectionStatusCompleted
	}
	failed := &model.ClusterInspection{ID: 2, ClusterID: 2, Status: model.InspectionStatusPending}
	completed := &model.ClusterInspection{ID: 1, ClusterID: 1, Status: model.InspectionStatusPending}
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); s.runScheduledInspection(failed, model.InspectionOptions{}) }()
	go func() { defer wg.Done(); s.runScheduledInspection(completed, model.InspectionOptions{}) }()
	wg.Wait()
	if failed.Status != model.InspectionStatusFailed {
		t.Fatalf("panic 集群状态=%s, want failed", failed.Status)
	}
	if completed.Status != model.InspectionStatusCompleted {
		t.Fatalf("其他集群被失败任务影响，状态=%s", completed.Status)
	}
}

func TestScheduledInspectionTimeout(t *testing.T) {
	s := newSchedulerTestService(t)
	s.timeout = 5 * time.Millisecond
	s.runner = func(ctx context.Context, _ *model.ClusterInspection, _ model.InspectionOptions) {
		<-ctx.Done()
	}
	inspection := &model.ClusterInspection{ID: 1, ClusterID: 1, Status: model.InspectionStatusPending}
	s.runScheduledInspection(inspection, model.InspectionOptions{})
	if inspection.Status != model.InspectionStatusFailed {
		t.Fatalf("超时任务状态=%s, want failed", inspection.Status)
	}
}

func TestBatchDeleteInspectionsTerminalOnly(t *testing.T) {
	s := newSchedulerTestService(t)
	if err := s.db.Callback().Query().Before("gorm:query").Register("test:accessible_inspections", func(tx *gorm.DB) {
		if dest, ok := tx.Statement.Dest.(*[]model.ClusterInspection); ok {
			*dest = []model.ClusterInspection{{ID: 1, UserID: 99}, {ID: 3, UserID: 99}}
		}
	}); err != nil {
		t.Fatal(err)
	}
	var sql string
	if err := s.db.Callback().Delete().Before("gorm:delete").Register("test:capture_batch_delete", func(tx *gorm.DB) {
		sql = fmt.Sprint(tx.Statement.Clauses["WHERE"].Expression)
	}); err != nil {
		t.Fatal(err)
	}
	deleted, skipped, err := s.BatchDeleteInspections(context.Background(), []uint64{3, 1}, 99)
	if err != nil {
		t.Fatal(err)
	}
	if deleted != 0 || skipped != 2 {
		t.Fatalf("DryRun 计数 deleted=%d skipped=%d", deleted, skipped)
	}
	if sql == "" || !containsAll(sql, "id IN", "status IN") {
		t.Fatalf("批量删除 SQL 缺少 ID 或终态条件: %s", sql)
	}
}

func containsAll(value string, parts ...string) bool {
	for _, part := range parts {
		if !strings.Contains(value, part) {
			return false
		}
	}
	return true
}
