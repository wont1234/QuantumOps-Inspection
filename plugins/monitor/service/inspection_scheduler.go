// Copyright (c) 2026 YDCloud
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

package service

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"gorm.io/gorm"

	"github.com/ydcloud-dy/opshub/plugins/monitor/model"
)

// InspectionScheduler 巡检调度器
type InspectionScheduler struct {
	db        *gorm.DB
	ctx       context.Context
	cancel    context.CancelFunc
	mu        sync.Mutex
	running   bool
	executor  *InspectionExecutor
	notifier  *InspectionNotifier
}

// NewInspectionScheduler 创建巡检调度器
func NewInspectionScheduler(db *gorm.DB) *InspectionScheduler {
	ctx, cancel := context.WithCancel(context.Background())
	return &InspectionScheduler{
		db:       db,
		ctx:      ctx,
		cancel:   cancel,
		executor: NewInspectionExecutor(db),
		notifier: NewInspectionNotifier(db),
	}
}

// Start 启动调度器
func (s *InspectionScheduler) Start() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.running {
		return fmt.Errorf("调度器已在运行")
	}

	s.running = true

	// 1. 启动时修复异常中断在 running 状态的脏数据
	s.recoverStaleRunningReports()

	// 2. 启动时尝试执行一次过期报告差异化清理
	s.cleanExpiredReportsByPolicy()

	go s.scheduleLoop()
	go s.dailyCleanupLoop()

	fmt.Println("[InspectionScheduler] 巡检调度器已启动 (已整合并发控制与自动清理)")
	return nil
}

// recoverStaleRunningReports 恢复服务重启前卡在 running 状态的报告
func (s *InspectionScheduler) recoverStaleRunningReports() {
	now := time.Now()
	var staleReports []model.InspectionReport
	if err := s.db.Where("status = ?", model.InspectionReportRunning).Find(&staleReports).Error; err != nil || len(staleReports) == 0 {
		return
	}

	for _, r := range staleReports {
		r.Status = model.InspectionReportFailed
		r.EndTime = &now
		if r.ReportData == "" {
			r.ReportData = `{"error": "系统重启或非正常中断，巡检未完成"}`
		}
		s.db.Save(&r)
	}
	fmt.Printf("[InspectionScheduler] 已自动恢复并标记 %d 条残留运行中的巡检报告为失败状态\n", len(staleReports))
}

// cleanExpiredReportsByPolicy 按巡检类型差异化保留策略清理过期报告
// quick(1小时快速巡检): 保留 1 天(24小时)，自动清理旧的频繁 5 分钟日志
// hourly(6小时深度巡检): 保留 7 天
// daily/manual/其他: 保留 30 天
func (s *InspectionScheduler) cleanExpiredReportsByPolicy() {
	now := time.Now()

	// 1. quick 清理 1 天 (24小时) 前的旧记录，防止旧的5分钟频繁日志积压
	quickCutoff := now.Add(-24 * time.Hour)
	s.db.Where("schedule_type = ? AND created_at < ?", model.ScheduleTypeQuick, quickCutoff).Delete(&model.InspectionReport{})

	// 2. hourly 清理 7 天前的
	hourlyCutoff := now.AddDate(0, 0, -7)
	s.db.Where("schedule_type = ? AND created_at < ?", model.ScheduleTypeHourly, hourlyCutoff).Delete(&model.InspectionReport{})

	// 3. daily 和 manual 清理 30 天前的
	dailyCutoff := now.AddDate(0, 0, -30)
	s.db.Where("(schedule_type = ? OR schedule_type = 'manual' OR schedule_type IS NULL OR schedule_type = '') AND created_at < ?", model.ScheduleTypeDaily, dailyCutoff).Delete(&model.InspectionReport{})

	// 4. 清理 k8s_cluster_inspections 表中 30 天前的旧记录（若该表存在）
	_ = s.db.Exec("DELETE FROM k8s_cluster_inspections WHERE created_at < ?", dailyCutoff).Error

	fmt.Println("[InspectionScheduler] 完成巡检报告差异化 TTL 定期清理（Quick:1天/Hourly:7天/Daily:30天）")
}

// dailyCleanupLoop 每日凌晨 03:00 执行清理
func (s *InspectionScheduler) dailyCleanupLoop() {
	ticker := time.NewTicker(1 * time.Hour)
	defer ticker.Stop()

	for {
		select {
		case <-s.ctx.Done():
			return
		case t := <-ticker.C:
			// 仅在凌晨 03 点运行
			if t.Hour() == 3 {
				s.cleanExpiredReportsByPolicy()
			}
		}
	}
}

// Stop 停止调度器
func (s *InspectionScheduler) Stop() {
	s.mu.Lock()
	defer s.mu.Unlock()

	if !s.running {
		return
	}

	s.running = false
	s.cancel()
	fmt.Println("[InspectionScheduler] 巡检调度器已停止")
}

// scheduleLoop 调度循环
func (s *InspectionScheduler) scheduleLoop() {
	ticker := time.NewTicker(1 * time.Minute)
	defer ticker.Stop()

	// 启动时立即检查一次
	s.checkDueSchedules()

	for {
		select {
		case <-s.ctx.Done():
			return
		case <-ticker.C:
			s.checkDueSchedules()
		}
	}
}

// checkDueSchedules 检查需要执行的调度 (带并发限制)
func (s *InspectionScheduler) checkDueSchedules() {
	now := time.Now()

	var schedules []model.InspectionSchedule
	if err := s.db.Where("enabled = ? AND next_run_time <= ?", true, now).Find(&schedules).Error; err != nil {
		fmt.Printf("[InspectionScheduler] 查询调度失败: %v\n", err)
		return
	}

	// 最多并发 5 个巡检任务
	sem := make(chan struct{}, 5)
	for _, schedule := range schedules {
		sem <- struct{}{}
		go func(sched model.InspectionSchedule) {
			defer func() { <-sem }()
			s.executeSchedule(sched)
		}(schedule)
	}
}

// executeSchedule 执行调度
func (s *InspectionScheduler) executeSchedule(schedule model.InspectionSchedule) {
	fmt.Printf("[InspectionScheduler] 开始执行调度: %s (类型: %s)\n", schedule.Name, schedule.ScheduleType)

	// 更新下次执行时间
	s.updateNextRunTime(&schedule)

	// 解析检查项
	var checkItems []model.InspectionCheckItem
	if err := json.Unmarshal([]byte(schedule.CheckItems), &checkItems); err != nil {
		fmt.Printf("[InspectionScheduler] 解析检查项失败: %v\n", err)
		return
	}

	// 解析集群ID
	var clusterIDs []uint64
	if schedule.ClusterIDs != "" {
		if err := json.Unmarshal([]byte(schedule.ClusterIDs), &clusterIDs); err != nil {
			fmt.Printf("[InspectionScheduler] 解析集群ID失败: %v\n", err)
			return
		}
	}

	// 创建报告记录
	report := &model.InspectionReport{
		ScheduleID:   &schedule.ID,
		ScheduleType: schedule.ScheduleType,
		ClusterIDs:   schedule.ClusterIDs,
		HostIDs:      schedule.HostIDs,
		Status:       model.InspectionReportRunning,
		StartTime:    time.Now(),
	}
	if err := s.db.Create(report).Error; err != nil {
		fmt.Printf("[InspectionScheduler] 创建报告记录失败: %v\n", err)
		return
	}

	// 执行巡检 (最长超时 15 分钟)
	execCtx, execCancel := context.WithTimeout(s.ctx, 15*time.Minute)
	defer execCancel()

	result, err := s.executor.Execute(execCtx, clusterIDs, checkItems, schedule.ScheduleType)
	if err != nil {
		report.Status = model.InspectionReportFailed
		report.EndTime = (*time.Time)(timePtr(time.Now()))
		s.db.Save(report)
		fmt.Printf("[InspectionScheduler] 执行巡检失败: %v\n", err)
		return
	}

	// 保存报告
	reportData, _ := json.Marshal(result)
	report.Status = model.InspectionReportCompleted
	report.Score = result.Score
	report.TotalChecks = result.TotalChecks
	report.PassedChecks = result.PassedChecks
	report.WarningChecks = result.WarningChecks
	report.FailedChecks = result.FailedChecks
	report.Duration = int(time.Since(report.StartTime).Seconds())
	report.ReportData = string(reportData)
	report.EndTime = (*time.Time)(timePtr(time.Now()))
	s.db.Save(report)

	// 发送通知
	if len(schedule.NoticeObjectIDs) > 0 {
		var noticeObjectIDs []uint
		if err := json.Unmarshal([]byte(schedule.NoticeObjectIDs), &noticeObjectIDs); err == nil {
			s.notifier.SendReport(report, result, noticeObjectIDs)
		}
	}

	fmt.Printf("[InspectionScheduler] 调度执行完成: %s, 评分: %d\n", schedule.Name, result.Score)
}

// updateNextRunTime 更新下次执行时间
func (s *InspectionScheduler) updateNextRunTime(schedule *model.InspectionSchedule) {
	var nextRun time.Time
	now := time.Now()

	switch schedule.ScheduleType {
	case model.ScheduleTypeQuick:
		nextRun = now.Add(1 * time.Hour)
	case model.ScheduleTypeHourly:
		nextRun = now.Add(6 * time.Hour)
	case model.ScheduleTypeDaily:
		// 每天凌晨2点执行
		nextRun = time.Date(now.Year(), now.Month(), now.Day()+1, 2, 0, 0, 0, now.Location())
	default:
		nextRun = now.Add(1 * time.Hour)
	}

	schedule.NextRunTime = &nextRun
	schedule.LastRunTime = &now
	s.db.Save(schedule)
}

// InitializeDefaultSchedules 初始化默认调度
func (s *InspectionScheduler) InitializeDefaultSchedules() error {
	// 检查是否已存在调度
	var count int64
	if err := s.db.Model(&model.InspectionSchedule{}).Count(&count).Error; err != nil {
		return err
	}

	if count > 0 {
		// 平滑迁移旧数据中的内置调度名称与描述
		s.db.Model(&model.InspectionSchedule{}).
			Where("schedule_type = ? AND (name LIKE ? OR name LIKE ?)", model.ScheduleTypeQuick, "%5分钟%", "%快速巡检%").
			Updates(map[string]interface{}{
				"name":        "快速巡检(1小时)",
				"description": "每1小时执行一次快速健康检查，检查节点状态、Pod异常、核心组件",
			})
		s.db.Model(&model.InspectionSchedule{}).
			Where("schedule_type = ? AND (name LIKE ? OR name LIKE ?)", model.ScheduleTypeHourly, "%1小时%", "%深度巡检%").
			Updates(map[string]interface{}{
				"name":        "深度巡检(6小时)",
				"description": "每6小时执行一次深度检查，包括资源使用率、磁盘、证书等",
			})
		return nil
	}

	now := time.Now()

	// 创建默认调度配置
	schedules := []model.InspectionSchedule{
		{
			Name:         "快速巡检(1小时)",
			Description:  "每1小时执行一次快速健康检查，检查节点状态、Pod异常、核心组件",
			Enabled:      true,
			ScheduleType: model.ScheduleTypeQuick,
			CheckItems:   mustMarshal(model.DefaultQuickCheckItems),
			NextRunTime:  timePtr(now.Add(1 * time.Hour)),
		},
		{
			Name:         "深度巡检(6小时)",
			Description:  "每6小时执行一次深度检查，包括资源使用率、磁盘、证书等",
			Enabled:      true,
			ScheduleType: model.ScheduleTypeHourly,
			CheckItems:   mustMarshal(model.DefaultHourlyCheckItems),
			NextRunTime:  timePtr(now.Add(6 * time.Hour)),
		},
		{
			Name:         "每日巡检报告",
			Description:  "每天凌晨2点生成完整的巡检日报",
			Enabled:      true,
			ScheduleType: model.ScheduleTypeDaily,
			CheckItems:   mustMarshal(model.DefaultDailyCheckItems),
			NextRunTime:  timePtr(time.Date(now.Year(), now.Month(), now.Day()+1, 2, 0, 0, 0, now.Location())),
		},
	}

	for _, schedule := range schedules {
		if err := s.db.Create(&schedule).Error; err != nil {
			return err
		}
	}

	fmt.Println("[InspectionScheduler] 已初始化默认调度配置")
	return nil
}

// GetSchedules 获取所有调度
func (s *InspectionScheduler) GetSchedules() ([]model.InspectionSchedule, error) {
	var schedules []model.InspectionSchedule
	if err := s.db.Order("created_at DESC").Find(&schedules).Error; err != nil {
		return nil, err
	}
	return schedules, nil
}

// GetSchedule 获取单个调度
func (s *InspectionScheduler) GetSchedule(id uint) (*model.InspectionSchedule, error) {
	var schedule model.InspectionSchedule
	if err := s.db.First(&schedule, id).Error; err != nil {
		return nil, err
	}
	return &schedule, nil
}

// CreateSchedule 创建调度
func (s *InspectionScheduler) CreateSchedule(schedule *model.InspectionSchedule) error {
	// 设置下次执行时间
	now := time.Now()
	switch schedule.ScheduleType {
	case model.ScheduleTypeQuick:
		schedule.NextRunTime = timePtr(now.Add(1 * time.Hour))
	case model.ScheduleTypeHourly:
		schedule.NextRunTime = timePtr(now.Add(6 * time.Hour))
	case model.ScheduleTypeDaily:
		schedule.NextRunTime = timePtr(time.Date(now.Year(), now.Month(), now.Day()+1, 2, 0, 0, 0, now.Location()))
	}

	return s.db.Create(schedule).Error
}

// UpdateSchedule 更新调度
func (s *InspectionScheduler) UpdateSchedule(schedule *model.InspectionSchedule) error {
	return s.db.Save(schedule).Error
}

// DeleteSchedule 删除调度
func (s *InspectionScheduler) DeleteSchedule(id uint) error {
	return s.db.Delete(&model.InspectionSchedule{}, id).Error
}

// GetReports 获取报告列表
func (s *InspectionScheduler) GetReports(limit int) ([]model.InspectionReport, error) {
	var reports []model.InspectionReport
	query := s.db.Order("created_at DESC")
	if limit > 0 {
		query = query.Limit(limit)
	}
	if err := query.Find(&reports).Error; err != nil {
		return nil, err
	}
	return reports, nil
}

// GetReport 获取单个报告
func (s *InspectionScheduler) GetReport(id uint) (*model.InspectionReport, error) {
	var report model.InspectionReport
	if err := s.db.First(&report, id).Error; err != nil {
		return nil, err
	}
	return &report, nil
}

// DeleteReport 删除单个报告
func (s *InspectionScheduler) DeleteReport(id uint) error {
	return s.db.Delete(&model.InspectionReport{}, id).Error
}

// GetReportsPage 分页获取报告列表 (支持类型过滤与是否仅看异常)
func (s *InspectionScheduler) GetReportsPage(page, pageSize int, scheduleType string, onlyIssues bool) ([]model.InspectionReport, int64, error) {
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 20
	}
	offset := (page - 1) * pageSize

	query := s.db.Model(&model.InspectionReport{})
	if scheduleType != "" && scheduleType != "all" {
		query = query.Where("schedule_type = ?", scheduleType)
	}
	if onlyIssues {
		query = query.Where("warning_checks > 0 OR failed_checks > 0 OR status = ?", model.InspectionReportFailed)
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var reports []model.InspectionReport
	if err := query.Order("created_at DESC").Offset(offset).Limit(pageSize).Find(&reports).Error; err != nil {
		return nil, 0, err
	}

	return reports, total, nil
}

// GetReportStats 获取报告统计指标数据
func (s *InspectionScheduler) GetReportStats() (map[string]interface{}, error) {
	var totalReports int64
	s.db.Model(&model.InspectionReport{}).Count(&totalReports)

	var completedReports int64
	s.db.Model(&model.InspectionReport{}).Where("status = ?", model.InspectionReportCompleted).Count(&completedReports)

	var failedReports int64
	s.db.Model(&model.InspectionReport{}).Where("status = ?", model.InspectionReportFailed).Count(&failedReports)

	var avgScore float64
	s.db.Model(&model.InspectionReport{}).Where("status = ?", model.InspectionReportCompleted).Select("COALESCE(AVG(score), 0)").Scan(&avgScore)

	var lastReport model.InspectionReport
	hasLast := s.db.Order("created_at DESC").First(&lastReport).Error == nil

	return map[string]interface{}{
		"totalReports":     totalReports,
		"completedReports": completedReports,
		"failedReports":    failedReports,
		"avgScore":         int(avgScore),
		"hasLastReport":    hasLast,
		"lastScore":        lastReport.Score,
		"lastRunTime":      lastReport.StartTime,
	}, nil
}

// ClearReports 清空/批量清理历史报告 (支持按 scheduleType 清理与按天数清理)
func (s *InspectionScheduler) ClearReports(keepDays int, scheduleType string) error {
	query := s.db.Model(&model.InspectionReport{})

	if keepDays > 0 {
		cutoff := time.Now().AddDate(0, 0, -keepDays)
		query = query.Where("created_at < ?", cutoff)
		_ = s.db.Exec("DELETE FROM k8s_cluster_inspections WHERE created_at < ?", cutoff).Error
	}

	if scheduleType != "" && scheduleType != "all" {
		query = query.Where("schedule_type = ?", scheduleType)
	}

	return query.Delete(&model.InspectionReport{}).Error
}

// RunManualInspection 手动执行巡检
func (s *InspectionScheduler) RunManualInspection(clusterIDs []uint64, checkItems []model.InspectionCheckItem) (*model.InspectionReport, error) {
	// 创建报告记录
	report := &model.InspectionReport{
		ScheduleType: "manual",
		Status:       model.InspectionReportRunning,
		StartTime:    time.Now(),
	}

	clusterIDsJSON, _ := json.Marshal(clusterIDs)
	report.ClusterIDs = string(clusterIDsJSON)

	if err := s.db.Create(report).Error; err != nil {
		return nil, err
	}

	// 异步执行巡检
	go func() {
		result, err := s.executor.Execute(s.ctx, clusterIDs, checkItems, "manual")
		if err != nil {
			report.Status = model.InspectionReportFailed
			now := time.Now()
			report.EndTime = &now
			s.db.Save(report)
			return
		}

		reportData, _ := json.Marshal(result)
		report.Status = model.InspectionReportCompleted
		report.Score = result.Score
		report.TotalChecks = result.TotalChecks
		report.PassedChecks = result.PassedChecks
		report.WarningChecks = result.WarningChecks
		report.FailedChecks = result.FailedChecks
		report.Duration = int(time.Since(report.StartTime).Seconds())
		report.ReportData = string(reportData)
		now := time.Now()
		report.EndTime = &now
		s.db.Save(report)
	}()

	return report, nil
}

// TriggerSchedule 立即触发某调度
func (s *InspectionScheduler) TriggerSchedule(id uint) error {
	schedule, err := s.GetSchedule(id)
	if err != nil {
		return err
	}
	go s.executeSchedule(*schedule)
	return nil
}

// 辅助函数
func timePtr(t time.Time) *time.Time {
	return &t
}

func mustMarshal(v interface{}) string {
	data, _ := json.Marshal(v)
	return string(data)
}
