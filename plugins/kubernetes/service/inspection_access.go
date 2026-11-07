package service

import (
	"context"
	"errors"
	"fmt"

	"gorm.io/gorm"

	"github.com/ydcloud-dy/opshub/plugins/kubernetes/model"
)

// ErrInspectionAccessDenied 对不存在和越权记录使用相同错误，避免泄露归属。
var ErrInspectionAccessDenied = errors.New("记录不存在或无权限")

func (s *InspectionService) clusterAccessAllowed(ctx context.Context, clusterID, userID uint64) (bool, error) {
	if s.clusterAccess != nil {
		return s.clusterAccess(ctx, clusterID, userID)
	}
	if s.clusterService == nil {
		return false, nil
	}
	return s.clusterService.HasClusterAccess(ctx, clusterID, userID)
}

func (s *InspectionService) clusterAdminAllowed(ctx context.Context, clusterID, userID uint64) (bool, error) {
	if s.clusterAdmin != nil {
		return s.clusterAdmin(ctx, clusterID, userID)
	}
	if s.clusterService == nil {
		return false, nil
	}
	return s.clusterService.hasClusterAdminAccess(ctx, uint(clusterID), uint(userID))
}

func (s *InspectionService) requireClusterAccess(ctx context.Context, clusterIDs []uint64, userID uint64) error {
	if userID == 0 {
		return ErrInspectionAccessDenied
	}
	for _, clusterID := range clusterIDs {
		allowed, err := s.clusterAccessAllowed(ctx, clusterID, userID)
		if err != nil {
			return fmt.Errorf("校验集群权限失败: %w", err)
		}
		if !allowed {
			return ErrInspectionAccessDenied
		}
	}
	return nil
}

func (s *InspectionService) hasInspectionAccess(ctx context.Context, inspection model.ClusterInspection, userID uint64) (bool, error) {
	if userID == 0 {
		return false, nil
	}
	if inspection.UserID == userID {
		return true, nil
	}
	return s.clusterAccessAllowed(ctx, inspection.ClusterID, userID)
}

func (s *InspectionService) getAccessibleInspection(ctx context.Context, inspectionID, userID uint64) (*model.ClusterInspection, error) {
	var inspection model.ClusterInspection
	if err := s.db.WithContext(ctx).First(&inspection, inspectionID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrInspectionAccessDenied
		}
		return nil, err
	}
	allowed, err := s.hasInspectionAccess(ctx, inspection, userID)
	if err != nil {
		return nil, err
	}
	if !allowed {
		return nil, ErrInspectionAccessDenied
	}
	s.populateScheduleName(ctx, &inspection)
	return &inspection, nil
}

// accessibleInspections 按请求顺序返回可见记录；部分越权时只处理可见ID。
func (s *InspectionService) accessibleInspections(ctx context.Context, inspectionIDs []uint64, userID uint64) ([]model.ClusterInspection, error) {
	ids := uniqueClusterIDs(inspectionIDs)
	if len(ids) == 0 || len(ids) > MaxReportInspectionIDs {
		return nil, fmt.Errorf("巡检ID数量必须为1-%d", MaxReportInspectionIDs)
	}
	var inspections []model.ClusterInspection
	if err := s.db.WithContext(ctx).Where("id IN ?", ids).Find(&inspections).Error; err != nil {
		return nil, err
	}
	byID := make(map[uint64]model.ClusterInspection, len(inspections))
	for _, inspection := range inspections {
		byID[inspection.ID] = inspection
	}
	accessible := make([]model.ClusterInspection, 0, len(ids))
	for _, id := range ids {
		inspection, ok := byID[id]
		if !ok {
			continue
		}
		allowed, err := s.hasInspectionAccess(ctx, inspection, userID)
		if err != nil {
			return nil, err
		}
		if allowed {
			accessible = append(accessible, inspection)
		}
	}
	if len(accessible) == 0 {
		return nil, ErrInspectionAccessDenied
	}
	return accessible, nil
}

func (s *InspectionService) visibleClusterIDs(ctx context.Context, userID uint64) ([]uint64, error) {
	clusters, err := s.clusterService.ListClusters(ctx)
	if err != nil {
		return nil, err
	}
	ids := make([]uint64, 0, len(clusters))
	for _, cluster := range clusters {
		allowed, err := s.clusterAccessAllowed(ctx, uint64(cluster.ID), userID)
		if err != nil {
			return nil, err
		}
		if allowed {
			ids = append(ids, uint64(cluster.ID))
		}
	}
	return ids, nil
}

func (s *InspectionService) populateScheduleName(ctx context.Context, inspection *model.ClusterInspection) {
	if inspection.ScheduleID == nil {
		return
	}
	var schedule model.ClusterInspectionSchedule
	if err := s.db.WithContext(ctx).Select("id", "name").First(&schedule, *inspection.ScheduleID).Error; err == nil {
		inspection.ScheduleName = schedule.Name
	}
}
