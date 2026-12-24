package service

import (
	"fmt"
	"github.com/ydcloud-dy/opshub/pkg/alertrelay"
	"strings"
)

// 只对有效的文件系统剩余量使用 GiB 阈值。inode 与空间百分比分别判定。
func (r *CapacityRow) applyPolicy(policy alertrelay.VolumePolicy) {
	category, rule := policy.For(r.Engine)
	r.Category, r.SeverePct = category, rule.Severe
	r.Level, r.Trigger, r.Delay = 0, "", 0
	if r.specialStorage() {
		return
	}
	var reasons []string
	hit := func(level, delay int, why string) {
		if level < r.Level {
			return
		}
		if level > r.Level {
			r.Level = level
			r.Delay = delay
			reasons = nil
		}
		r.Delay = min(r.Delay, delay)
		reasons = append(reasons, why)
	}
	for _, m := range []struct {
		name  string
		value float64
	}{{"空间", r.UsedPct}, {"inode", r.InodePct}} {
		switch {
		case m.value >= float64(rule.Urgent):
			hit(3, 0, fmt.Sprintf("%s ≥ %d%%", m.name, rule.Urgent))
		case m.value >= float64(rule.Severe):
			hit(2, rule.Delay, fmt.Sprintf("%s ≥ %d%%", m.name, rule.Severe))
		case m.value >= float64(rule.Warn):
			hit(1, 0, fmt.Sprintf("%s ≥ %d%%", m.name, rule.Warn))
		}
	}
	if r.Size > 0 && r.Free >= 0 && r.Free <= r.Size && r.UsedPct >= float64(rule.Floor) {
		free := r.Free / (1 << 30)
		if free <= rule.CriticalFree {
			hit(3, 0, fmt.Sprintf("剩余 ≤ %g GiB", rule.CriticalFree))
		} else if free <= rule.Free {
			hit(2, rule.FreeDelay, fmt.Sprintf("剩余 ≤ %g GiB", rule.Free))
		}
	}
	if r.Hours >= 0 {
		switch {
		case r.Hours <= float64(rule.CriticalHours):
			hit(3, rule.TrendDelay, fmt.Sprintf("预计耗尽 ≤ %d 小时", rule.CriticalHours))
		case r.Hours <= float64(rule.Hours):
			hit(2, max(rule.Delay, rule.TrendDelay), fmt.Sprintf("预计耗尽 ≤ %d 小时", rule.Hours))
		case r.Hours <= 72:
			hit(1, 0, "预计耗尽 ≤ 72 小时")
		}
	}
	r.Trigger = strings.Join(reasons, "，")
}

func (r CapacityRow) volumeSample(policy alertrelay.VolumePolicy) alertrelay.Sample {
	_, rule := policy.For(r.Engine)
	repeat := rule.Repeat
	if r.Level == 3 {
		repeat = rule.CriticalRepeat
	}
	detail := r.alertIdentity()
	free := int64(-1)
	if r.UsedPct >= 0 && r.Size > 0 {
		free = int64(r.Free)
		detail += fmt.Sprintf("\n空间 %.1f%% · 剩余 %.2f / %.2f GiB", r.UsedPct, r.Free/(1<<30), r.Size/(1<<30))
	}
	if r.InodePct >= float64(rule.Warn) {
		detail += fmt.Sprintf("\ninode %.1f%%", r.InodePct)
	}
	if r.Hours >= 0 && r.Hours <= 72 {
		detail += fmt.Sprintf("\n预计 %.1f 小时耗尽", r.Hours)
		if r.Forecast == "本地快照" {
			detail += " · 本地快照"
		}
		if r.Window > 0 {
			detail += fmt.Sprintf("（近 %d 小时趋势）", r.Window)
		}
	}
	if r.Level >= 2 {
		detail += "\n触发 " + r.Trigger
	}
	return alertrelay.Sample{Identity: r.Namespace + "/" + r.Claim + "/" + r.uid, Kind: "PVC", Cluster: r.Cluster, Detail: detail, Level: r.Level, Immediate: r.Level == 3 && r.Delay == 0, PolicyVersion: policy.Version, DelaySeconds: int64(r.Delay) * 60, RepeatSeconds: int64(repeat) * 3600, MeasuredFree: free, NearFull: r.Hours >= 0 && r.Hours <= 2}
}
