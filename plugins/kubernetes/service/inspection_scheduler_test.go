package service

import (
	"context"
	"reflect"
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

func TestUniqueClusterIDs(t *testing.T) {
	got := uniqueClusterIDs([]uint64{3, 1, 3, 2, 1})
	want := []uint64{3, 1, 2}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("uniqueClusterIDs()=%v, want %v", got, want)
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
