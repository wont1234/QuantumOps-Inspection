package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	sharedcron "github.com/ydcloud-dy/opshub/internal/cron"
	"github.com/ydcloud-dy/opshub/plugins/kubernetes/model"
)

var ErrInspectionScheduleConflict = errors.New("该计划已有等待或运行中的巡检任务")
var ErrInvalidInspectionSchedule = errors.New("定时计划配置无效")

// nextCronTime 限制巡检计划使用五位Cron；脚本库兼容的@别名和@every不在此放开。
func nextCronTime(expr, timeZone string, from time.Time) (time.Time, error) {
	if fields := strings.Fields(expr); len(fields) != 5 {
		return time.Time{}, fmt.Errorf("Cron表达式必须为5位（分 时 日 月 周），当前为%d位", len(fields))
	}
	return sharedcron.Next(expr, from, timeZone)
}

func invalidInspectionSchedule(format string, args ...interface{}) error {
	return fmt.Errorf("%w: %s", ErrInvalidInspectionSchedule, fmt.Sprintf(format, args...))
}

// InspectionScheduler 负责计划维护、数据库原子认领和后台轮询。
type InspectionScheduler struct {
	db                *gorm.DB
	inspectionService *InspectionService
	mu                sync.Mutex
	cancel            context.CancelFunc
	wg                sync.WaitGroup
	pollInterval      time.Duration
	now               func() time.Time
}

func NewInspectionScheduler(db *gorm.DB, inspectionService *InspectionService) *InspectionScheduler {
	return &InspectionScheduler{db: db, inspectionService: inspectionService, pollInterval: time.Minute, now: time.Now}
}

func (s *InspectionScheduler) Start() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cancel != nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel = cancel
	s.wg.Add(2)
	go func() { defer s.wg.Done(); s.inspectionService.capacityLoop(ctx) }()
	go func() {
		defer s.wg.Done()
		s.runOnce(ctx)
		ticker := time.NewTicker(s.pollInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				s.runOnce(ctx)
			}
		}
	}()
}

func (s *InspectionScheduler) Stop() {
	s.mu.Lock()
	cancel := s.cancel
	s.cancel = nil
	s.mu.Unlock()
	if cancel != nil {
		cancel()
		s.wg.Wait()
	}
}

func (s *InspectionScheduler) runOnce(ctx context.Context) {
	if err := s.reclaimStaleInspections(ctx); err != nil {
		log.Printf("回收遗留定时巡检任务失败: %v", err)
	}
	now := s.now()
	var candidates []model.ClusterInspectionSchedule
	if err := s.db.WithContext(ctx).Select("id").Where("enabled = ? AND next_run_at IS NOT NULL AND next_run_at <= ?", true, now).Find(&candidates).Error; err != nil {
		if !errors.Is(err, context.Canceled) {
			log.Printf("查询到期巡检计划失败: %v", err)
		}
		return
	}
	for _, candidate := range candidates {
		if ctx.Err() != nil {
			return
		}
		batch, options, claimed, err := s.claimDueSchedule(ctx, candidate.ID, now)
		if err != nil {
			log.Printf("处理巡检计划 %d 失败: %v", candidate.ID, err)
			continue
		}
		if claimed {
			// 只有事务成功提交的唯一认领实例才会派发。
			s.inspectionService.dispatchPendingBatch(batch, options)
		}
	}
}

func (s *InspectionScheduler) claimDueSchedule(ctx context.Context, scheduleID uint64, now time.Time) (pendingInspectionBatch, model.InspectionOptions, bool, error) {
	var batch pendingInspectionBatch
	var options model.InspectionOptions
	claimed := false
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var schedule model.ClusterInspectionSchedule
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&schedule, scheduleID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil
			}
			return err
		}
		if !schedule.Enabled || schedule.NextRunAt == nil || schedule.NextRunAt.After(now) {
			return nil
		}
		due := *schedule.NextRunAt
		next, err := nextCronTime(schedule.CronExpr, schedule.Timezone, now)
		if err != nil {
			return s.recordScheduleSkip(tx, schedule.ID, now, nil, "error", "非法Cron或时区: "+err.Error())
		}
		if now.Sub(due) > 2*s.pollInterval {
			return s.recordScheduleSkip(tx, schedule.ID, now, &next, "skipped", "计划周期已过期，不补跑")
		}
		active, err := s.activeScheduleInspections(tx, schedule.ID)
		if err != nil {
			return err
		}
		if active > 0 {
			return s.recordScheduleSkip(tx, schedule.ID, now, &next, "skipped", ErrInspectionScheduleConflict.Error())
		}
		view, err := decodeInspectionSchedule(schedule)
		if err != nil {
			return s.recordScheduleSkip(tx, schedule.ID, now, &next, "error", err.Error())
		}
		options = view.Options
		allowedIDs, skipped, err := s.filterScheduleCreatorAccess(ctx, view.ClusterIDs, schedule.CreatedBy)
		if err != nil {
			return err
		}
		reason := ""
		if skipped > 0 {
			reason = fmt.Sprintf("%d个无权限集群已跳过", skipped)
		}
		if len(allowedIDs) == 0 {
			if reason == "" {
				reason = "计划未配置可执行集群"
			}
			return s.recordScheduleSkip(tx, schedule.ID, now, &next, "skipped", reason)
		}
		scheduleIDCopy := schedule.ID
		req := &model.StartInspectionRequest{ClusterIDs: allowedIDs, Options: options, UserID: schedule.CreatedBy}
		batch, err = s.inspectionService.createPendingBatch(ctx, tx, req, model.InspectionSourceScheduleAuto, &scheduleIDCopy, &due)
		if err != nil {
			return err
		}
		claimed = true
		return s.recordScheduleSkip(tx, schedule.ID, due, &next, "dispatched", reason)
	})
	return batch, options, claimed, err
}

func (s *InspectionScheduler) recordScheduleSkip(tx *gorm.DB, scheduleID uint64, runAt time.Time, next *time.Time, status, reason string) error {
	return tx.Model(&model.ClusterInspectionSchedule{}).Where("id = ?", scheduleID).Updates(map[string]interface{}{
		"last_run_at": runAt, "next_run_at": next, "last_status": status, "last_error": boundedScheduleError(reason),
	}).Error
}

func (s *InspectionScheduler) activeScheduleInspections(tx *gorm.DB, scheduleID uint64) (int64, error) {
	var count int64
	err := tx.Model(&model.ClusterInspection{}).Where("schedule_id = ? AND status IN ?", scheduleID, []string{model.InspectionStatusPending, model.InspectionStatusRunning}).Count(&count).Error
	return count, err
}

func (s *InspectionScheduler) filterScheduleCreatorAccess(ctx context.Context, clusterIDs []uint64, userID uint64) ([]uint64, int, error) {
	allowed := make([]uint64, 0, len(clusterIDs))
	skipped := 0
	for _, clusterID := range clusterIDs {
		ok, err := s.inspectionService.clusterAccessAllowed(ctx, clusterID, userID)
		if err != nil {
			return nil, 0, err
		}
		if ok {
			allowed = append(allowed, clusterID)
		} else {
			skipped++
		}
	}
	return allowed, skipped, nil
}

func (s *InspectionScheduler) reclaimStaleInspections(ctx context.Context) error {
	timeout := s.inspectionService.timeout
	if timeout <= 0 {
		timeout = inspectionTimeout
	}
	cutoff := s.now().Add(-timeout - 5*time.Minute)
	report, _ := json.Marshal(map[string]string{"error": "调度任务超过执行宽限期，已标记失败"})
	return s.db.WithContext(ctx).Model(&model.ClusterInspection{}).
		Where("schedule_id IS NOT NULL AND status IN ? AND updated_at < ?", []string{model.InspectionStatusPending, model.InspectionStatusRunning}, cutoff).
		Updates(map[string]interface{}{"status": model.InspectionStatusFailed, "report_data": string(report), "end_time": s.now()}).Error
}

func decodeInspectionSchedule(schedule model.ClusterInspectionSchedule) (model.InspectionScheduleView, error) {
	view := model.InspectionScheduleView{
		ID: schedule.ID, Name: schedule.Name, CronExpr: schedule.CronExpr, Timezone: schedule.Timezone,
		Enabled: schedule.Enabled, CreatedBy: schedule.CreatedBy, LastRunAt: schedule.LastRunAt,
		NextRunAt: schedule.NextRunAt, LastStatus: schedule.LastStatus, LastError: schedule.LastError,
		CreatedAt: schedule.CreatedAt, UpdatedAt: schedule.UpdatedAt,
	}
	if err := json.Unmarshal([]byte(schedule.ClusterIDs), &view.ClusterIDs); err != nil {
		return view, fmt.Errorf("计划集群配置无效: %w", err)
	}
	if err := json.Unmarshal([]byte(schedule.Options), &view.Options); err != nil {
		return view, fmt.Errorf("计划检查项配置无效: %w", err)
	}
	return view, nil
}

func validateInspectionScheduleRequest(req model.InspectionScheduleRequest, now time.Time) (model.InspectionScheduleRequest, *time.Time, error) {
	req.Name = strings.TrimSpace(req.Name)
	req.CronExpr = strings.TrimSpace(req.CronExpr)
	req.Timezone = strings.TrimSpace(req.Timezone)
	if req.Timezone == "" {
		req.Timezone = "Asia/Shanghai"
	}
	req.ClusterIDs = uniqueClusterIDs(req.ClusterIDs)
	if req.Name == "" || utf8.RuneCountInString(req.Name) > 100 {
		return req, nil, invalidInspectionSchedule("计划名称长度必须为1-100个字符")
	}
	if len(req.ClusterIDs) == 0 || len(req.ClusterIDs) > MaxReportInspectionIDs {
		return req, nil, invalidInspectionSchedule("集群数量必须为1-%d", MaxReportInspectionIDs)
	}
	for _, id := range req.ClusterIDs {
		if id == 0 {
			return req, nil, invalidInspectionSchedule("集群ID不能为0")
		}
	}
	if !hasAnyInspectionOption(req.Options) {
		return req, nil, invalidInspectionSchedule("至少选择一个检查项")
	}
	next, err := nextCronTime(req.CronExpr, req.Timezone, now)
	if err != nil {
		return req, nil, invalidInspectionSchedule("%v", err)
	}
	if !req.Enabled {
		return req, nil, nil
	}
	return req, &next, nil
}

func hasAnyInspectionOption(o model.InspectionOptions) bool {
	return o.CheckCluster || o.CheckNodes || o.CheckWorkloads || o.CheckNetwork || o.CheckStorage ||
		o.CheckSecurity || o.CheckConfig || o.CheckCapacity || o.CheckEvents || o.CheckCerts ||
		o.CheckKeyNamespaces || o.CheckNodeOS || o.CheckMiddleware || o.CheckHarmonyCloud
}

func (s *InspectionScheduler) requireScheduleAdmin(ctx context.Context, clusterIDs []uint64, userID uint64) error {
	for _, clusterID := range clusterIDs {
		allowed, err := s.inspectionService.clusterAdminAllowed(ctx, clusterID, userID)
		if err != nil {
			return err
		}
		if !allowed {
			return ErrInspectionAccessDenied
		}
	}
	return nil
}

func (s *InspectionScheduler) ListSchedules(ctx context.Context, userID uint64) ([]model.InspectionScheduleView, error) {
	var schedules []model.ClusterInspectionSchedule
	if err := s.db.WithContext(ctx).Order("created_at DESC").Find(&schedules).Error; err != nil {
		return nil, err
	}
	views := make([]model.InspectionScheduleView, 0, len(schedules))
	for _, schedule := range schedules {
		view, err := decodeInspectionSchedule(schedule)
		if err != nil {
			return nil, err
		}
		if err := s.requireScheduleAdmin(ctx, view.ClusterIDs, userID); err != nil {
			if errors.Is(err, ErrInspectionAccessDenied) {
				continue
			}
			return nil, err
		}
		views = append(views, view)
	}
	return views, nil
}

func (s *InspectionScheduler) CreateSchedule(ctx context.Context, req model.InspectionScheduleRequest, userID uint64) (*model.InspectionScheduleView, error) {
	req, next, err := validateInspectionScheduleRequest(req, s.now())
	if err != nil {
		return nil, err
	}
	if err := s.requireScheduleAdmin(ctx, req.ClusterIDs, userID); err != nil {
		return nil, err
	}
	clusterIDs, _ := json.Marshal(req.ClusterIDs)
	options, _ := json.Marshal(req.Options)
	schedule := &model.ClusterInspectionSchedule{
		Name: req.Name, ClusterIDs: string(clusterIDs), Options: string(options), CronExpr: req.CronExpr,
		Timezone: req.Timezone, Enabled: req.Enabled, CreatedBy: userID, NextRunAt: next,
	}
	if err := s.db.WithContext(ctx).Create(schedule).Error; err != nil {
		return nil, err
	}
	view, err := decodeInspectionSchedule(*schedule)
	return &view, err
}

func (s *InspectionScheduler) UpdateSchedule(ctx context.Context, scheduleID uint64, req model.InspectionScheduleRequest, userID uint64) (*model.InspectionScheduleView, error) {
	var schedule model.ClusterInspectionSchedule
	if err := s.db.WithContext(ctx).First(&schedule, scheduleID).Error; err != nil {
		return nil, err
	}
	old, err := decodeInspectionSchedule(schedule)
	if err != nil {
		return nil, err
	}
	if err := s.requireScheduleAdmin(ctx, old.ClusterIDs, userID); err != nil {
		return nil, err
	}
	req, next, err := validateInspectionScheduleRequest(req, s.now())
	if err != nil {
		return nil, err
	}
	if err := s.requireScheduleAdmin(ctx, req.ClusterIDs, userID); err != nil {
		return nil, err
	}
	clusterIDs, _ := json.Marshal(req.ClusterIDs)
	options, _ := json.Marshal(req.Options)
	updates := map[string]interface{}{
		"name": req.Name, "cluster_ids": string(clusterIDs), "options": string(options), "cron_expr": req.CronExpr,
		"timezone": req.Timezone, "enabled": req.Enabled, "next_run_at": next, "last_error": "",
	}
	if err := s.db.WithContext(ctx).Model(&schedule).Updates(updates).Error; err != nil {
		return nil, err
	}
	if err := s.db.WithContext(ctx).First(&schedule, scheduleID).Error; err != nil {
		return nil, err
	}
	view, err := decodeInspectionSchedule(schedule)
	return &view, err
}

func (s *InspectionScheduler) scheduleForAdmin(ctx context.Context, scheduleID, userID uint64) (model.ClusterInspectionSchedule, model.InspectionScheduleView, error) {
	var schedule model.ClusterInspectionSchedule
	if err := s.db.WithContext(ctx).First(&schedule, scheduleID).Error; err != nil {
		return schedule, model.InspectionScheduleView{}, err
	}
	view, err := decodeInspectionSchedule(schedule)
	if err != nil {
		return schedule, view, err
	}
	if err := s.requireScheduleAdmin(ctx, view.ClusterIDs, userID); err != nil {
		return schedule, view, err
	}
	return schedule, view, nil
}

func (s *InspectionScheduler) DeleteSchedule(ctx context.Context, scheduleID, userID uint64) error {
	_, _, err := s.scheduleForAdmin(ctx, scheduleID, userID)
	if err != nil {
		return err
	}
	return s.db.WithContext(ctx).Delete(&model.ClusterInspectionSchedule{}, scheduleID).Error
}

func (s *InspectionScheduler) ToggleSchedule(ctx context.Context, scheduleID, userID uint64, enabled bool) (*model.InspectionScheduleView, error) {
	schedule, view, err := s.scheduleForAdmin(ctx, scheduleID, userID)
	if err != nil {
		return nil, err
	}
	var next *time.Time
	if enabled {
		value, err := nextCronTime(schedule.CronExpr, schedule.Timezone, s.now())
		if err != nil {
			return nil, invalidInspectionSchedule("%v", err)
		}
		next = &value
	}
	if err := s.db.WithContext(ctx).Model(&schedule).Updates(map[string]interface{}{"enabled": enabled, "next_run_at": next, "last_error": ""}).Error; err != nil {
		return nil, err
	}
	view.Enabled = enabled
	view.NextRunAt = next
	view.LastError = ""
	return &view, nil
}

func (s *InspectionScheduler) RunSchedule(ctx context.Context, scheduleID, userID uint64) ([]*model.ClusterInspection, error) {
	_, view, err := s.scheduleForAdmin(ctx, scheduleID, userID)
	if err != nil {
		return nil, err
	}
	if len(view.ClusterIDs) == 0 || !hasAnyInspectionOption(view.Options) {
		return nil, invalidInspectionSchedule("计划未配置可执行集群或检查项")
	}
	var batch pendingInspectionBatch
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var locked model.ClusterInspectionSchedule
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&locked, scheduleID).Error; err != nil {
			return err
		}
		active, err := s.activeScheduleInspections(tx, scheduleID)
		if err != nil {
			return err
		}
		if active > 0 {
			return ErrInspectionScheduleConflict
		}
		now := s.now()
		req := &model.StartInspectionRequest{ClusterIDs: view.ClusterIDs, Options: view.Options, UserID: userID}
		batch, err = s.inspectionService.createPendingBatch(ctx, tx, req, model.InspectionSourceScheduleManual, &scheduleID, nil)
		if err != nil {
			return err
		}
		// 立即执行不改变正常NextRunAt。
		return tx.Model(&model.ClusterInspectionSchedule{}).Where("id = ?", scheduleID).Updates(map[string]interface{}{
			"last_run_at": now, "last_status": "dispatched", "last_error": "",
		}).Error
	})
	if err != nil {
		return nil, err
	}
	s.inspectionService.dispatchPendingBatch(batch, view.Options)
	return batch.inspections, nil
}

func boundedScheduleError(value string) string {
	const limit = 1000
	if utf8.RuneCountInString(value) <= limit {
		return value
	}
	runes := []rune(value)
	return string(runes[:limit-1]) + "…"
}
