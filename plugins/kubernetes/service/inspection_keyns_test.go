package service

import (
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func TestAbnormalPodBriefLongTerminating(t *testing.T) {
	deletedAt := metav1.NewTime(time.Now().Add(-terminatingPodWarningThreshold - time.Minute))
	pod := corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: "pod-a", DeletionTimestamp: &deletedAt},
		Status:     corev1.PodStatus{Phase: corev1.PodRunning},
	}
	brief, abnormal := abnormalPodBrief(pod)
	if !abnormal || brief.Phase != "Terminating" {
		t.Fatalf("长期 Terminating Pod 应被识别: brief=%+v abnormal=%v", brief, abnormal)
	}
}

func TestAbnormalPodBriefRecentTerminatingRunning(t *testing.T) {
	deletedAt := metav1.NewTime(time.Now())
	pod := corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: "pod-a", DeletionTimestamp: &deletedAt},
		Status:     corev1.PodStatus{Phase: corev1.PodRunning},
	}
	if _, abnormal := abnormalPodBrief(pod); abnormal {
		t.Fatal("刚进入 Terminating 的 Running Pod 不应立即告警")
	}
}
