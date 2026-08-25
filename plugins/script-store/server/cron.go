// Copyright (c) 2026 DYCloud J.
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

package server

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// parsedCron 表示解析后的 5 位 Cron 表达式
type parsedCron struct {
	minutes map[int]bool
	hours   map[int]bool
	doms    map[int]bool
	months  map[int]bool
	dows    map[int]bool
	isEvery bool
	everyD  time.Duration
}

// normalizeCron 处理别名和快捷写法
func normalizeCron(expr string) (string, bool, time.Duration, error) {
	expr = strings.TrimSpace(expr)
	lower := strings.ToLower(expr)

	if strings.HasPrefix(lower, "@every ") {
		durStr := strings.TrimSpace(expr[7:])
		dur, err := time.ParseDuration(durStr)
		if err != nil {
			return "", true, 0, fmt.Errorf("无效的 @every 周期: %w", err)
		}
		if dur < 10*time.Second {
			return "", true, 0, fmt.Errorf("周期不能小于 10 秒")
		}
		return expr, true, dur, nil
	}

	switch lower {
	case "@hourly":
		return "0 * * * *", false, 0, nil
	case "@daily", "@midnight":
		return "0 0 * * *", false, 0, nil
	case "@weekly":
		return "0 0 * * 0", false, 0, nil
	case "@monthly":
		return "0 0 1 * *", false, 0, nil
	case "@yearly", "@annually":
		return "0 0 1 1 *", false, 0, nil
	}

	return expr, false, 0, nil
}

// parseField 解析单个 Cron 字段（如 "*/15", "1-5", "1,2,5", "*"）
func parseField(field string, minVal, maxVal int) (map[int]bool, error) {
	result := make(map[int]bool)
	field = strings.TrimSpace(field)

	if field == "*" || field == "?" {
		for i := minVal; i <= maxVal; i++ {
			result[i] = true
		}
		return result, nil
	}

	parts := strings.Split(field, ",")
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}

		if strings.Contains(part, "/") {
			subParts := strings.Split(part, "/")
			if len(subParts) != 2 {
				return nil, fmt.Errorf("无效的步进表达式: %s", part)
			}
			step, err := strconv.Atoi(subParts[1])
			if err != nil || step <= 0 {
				return nil, fmt.Errorf("无效的步进值: %s", subParts[1])
			}

			start := minVal
			end := maxVal
			if subParts[0] != "*" && subParts[0] != "" {
				if strings.Contains(subParts[0], "-") {
					rangeParts := strings.Split(subParts[0], "-")
					s, err1 := strconv.Atoi(rangeParts[0])
					e, err2 := strconv.Atoi(rangeParts[1])
					if err1 != nil || err2 != nil || s > e {
						return nil, fmt.Errorf("无效的范围: %s", subParts[0])
					}
					start, end = s, e
				} else {
					s, err := strconv.Atoi(subParts[0])
					if err != nil {
						return nil, fmt.Errorf("无效的起始值: %s", subParts[0])
					}
					start = s
				}
			}

			for i := start; i <= end; i += step {
				if i >= minVal && i <= maxVal {
					result[i] = true
				}
			}
		} else if strings.Contains(part, "-") {
			rangeParts := strings.Split(part, "-")
			if len(rangeParts) != 2 {
				return nil, fmt.Errorf("无效的范围: %s", part)
			}
			s, err1 := strconv.Atoi(rangeParts[0])
			e, err2 := strconv.Atoi(rangeParts[1])
			if err1 != nil || err2 != nil || s > e {
				return nil, fmt.Errorf("无效的范围数值: %s", part)
			}
			for i := s; i <= e; i++ {
				if i >= minVal && i <= maxVal {
					result[i] = true
				}
			}
		} else {
			val, err := strconv.Atoi(part)
			if err != nil {
				return nil, fmt.Errorf("无效的数值: %s", part)
			}
			if val == 7 && minVal == 0 && maxVal == 6 { // 星期 7 转换为 0 (周日)
				val = 0
			}
			if val < minVal || val > maxVal {
				return nil, fmt.Errorf("数值超出范围 [%d, %d]: %d", minVal, maxVal, val)
			}
			result[val] = true
		}
	}

	if len(result) == 0 {
		return nil, fmt.Errorf("空字段或未匹配任何有效值: %s", field)
	}

	return result, nil
}

// parseCron 解析完整的 Cron 表达式
func parseCron(expr string) (*parsedCron, error) {
	normExpr, isEvery, everyD, err := normalizeCron(expr)
	if err != nil {
		return nil, err
	}
	if isEvery {
		return &parsedCron{isEvery: true, everyD: everyD}, nil
	}

	fields := strings.Fields(normExpr)
	if len(fields) != 5 {
		return nil, fmt.Errorf("Cron 表达式必须包含 5 个字段 (分 时 日 月 周)，当前为 %d 个字段", len(fields))
	}

	mins, err := parseField(fields[0], 0, 59)
	if err != nil {
		return nil, fmt.Errorf("分钟字段解析错误: %w", err)
	}

	hours, err := parseField(fields[1], 0, 23)
	if err != nil {
		return nil, fmt.Errorf("小时字段解析错误: %w", err)
	}

	doms, err := parseField(fields[2], 1, 31)
	if err != nil {
		return nil, fmt.Errorf("日期字段解析错误: %w", err)
	}

	months, err := parseField(fields[3], 1, 12)
	if err != nil {
		return nil, fmt.Errorf("月份字段解析错误: %w", err)
	}

	dows, err := parseField(fields[4], 0, 6)
	if err != nil {
		return nil, fmt.Errorf("星期字段解析错误: %w", err)
	}

	return &parsedCron{
		minutes: mins,
		hours:   hours,
		doms:    doms,
		months:  months,
		dows:    dows,
	}, nil
}

// ParseNextRunTime 根据当前时间和 Cron 表达式计算下一次执行时间
func ParseNextRunTime(cronExpr string, from time.Time) (time.Time, error) {
	pc, err := parseCron(cronExpr)
	if err != nil {
		return time.Time{}, err
	}

	if pc.isEvery {
		return from.Add(pc.everyD), nil
	}

	// 从下一分钟的第 0 秒开始向上搜寻匹配的时间点
	t := from.Truncate(time.Minute).Add(1 * time.Minute)

	// 最多向上搜索 5 年 (防止死循环)
	maxYear := t.Year() + 5

	for t.Year() <= maxYear {
		month := int(t.Month())
		if !pc.months[month] {
			// 跳到下个月初
			t = time.Date(t.Year(), t.Month()+1, 1, 0, 0, 0, 0, t.Location())
			continue
		}

		day := t.Day()
		dow := int(t.Weekday())
		if !pc.doms[day] || !pc.dows[dow] {
			// 跳到下一天
			t = time.Date(t.Year(), t.Month(), t.Day()+1, 0, 0, 0, 0, t.Location())
			continue
		}

		hour := t.Hour()
		if !pc.hours[hour] {
			// 跳到下一个小时
			t = time.Date(t.Year(), t.Month(), t.Day(), t.Hour()+1, 0, 0, 0, t.Location())
			continue
		}

		minute := t.Minute()
		if !pc.minutes[minute] {
			t = t.Add(1 * time.Minute)
			continue
		}

		// 匹配成功
		return t, nil
	}

	return time.Time{}, fmt.Errorf("未能在未来 5 年内找到匹配的执行时间")
}

// GetNextRunTimes 计算未来的 N 次执行时间点
func GetNextRunTimes(cronExpr string, from time.Time, count int) ([]time.Time, error) {
	if count <= 0 {
		count = 5
	}
	if count > 20 {
		count = 20
	}

	var results []time.Time
	cur := from
	for i := 0; i < count; i++ {
		next, err := ParseNextRunTime(cronExpr, cur)
		if err != nil {
			return results, err
		}
		results = append(results, next)
		cur = next
	}
	return results, nil
}

// ExplainCron 将 Cron 表达式转化为通俗易懂的中文描述
func ExplainCron(expr string) string {
	expr = strings.TrimSpace(expr)
	lower := strings.ToLower(expr)
	if strings.HasPrefix(lower, "@every ") {
		return fmt.Sprintf("每隔 %s 周期执行", strings.TrimSpace(expr[7:]))
	}
	switch lower {
	case "@hourly", "0 * * * *":
		return "每小时整点 (00分) 执行"
	case "@daily", "@midnight", "0 0 * * *":
		return "每天凌晨 00:00 执行"
	case "0 2 * * *":
		return "每天凌晨 02:00 执行"
	case "30 6 * * *":
		return "每天清晨 06:30 执行"
	case "0 9 * * *":
		return "每天上午 09:00 执行"
	case "0 */2 * * *":
		return "每隔 2 小时执行一次"
	case "0 */4 * * *":
		return "每隔 4 小时执行一次"
	case "*/10 * * * *":
		return "每隔 10 分钟执行一次"
	case "*/15 * * * *":
		return "每隔 15 分钟执行一次"
	case "*/30 * * * *":
		return "每隔 30 分钟执行一次"
	case "0 9 * * 1-5":
		return "工作日 (周一至周五) 上午 09:00 执行"
	case "@weekly", "0 0 * * 0":
		return "每周日凌晨 00:00 执行"
	case "0 0 * * 1":
		return "每周一凌晨 00:00 执行"
	case "@monthly", "0 0 1 * *":
		return "每月 1 日凌晨 00:00 执行"
	}
	return expr
}
