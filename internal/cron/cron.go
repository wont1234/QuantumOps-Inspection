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

// Package cron 提供不依赖 Web 或数据库层的 Cron 解析和调度计算。
package cron

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Schedule 表示解析后的 Cron 调度表达式。
type Schedule struct {
	minutes map[int]bool
	hours   map[int]bool
	doms    map[int]bool
	months  map[int]bool
	dows    map[int]bool
	isEvery bool
	everyD  time.Duration
}

// Parse 解析并校验 5 位 Cron 表达式，同时兼容 @every 和常用 @ 别名。
func Parse(expr string) (*Schedule, error) {
	normExpr, isEvery, everyD, err := normalize(expr)
	if err != nil {
		return nil, err
	}
	if isEvery {
		return &Schedule{isEvery: true, everyD: everyD}, nil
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

	return &Schedule{
		minutes: mins,
		hours:   hours,
		doms:    doms,
		months:  months,
		dows:    dows,
	}, nil
}

// Validate 校验 Cron 表达式。
func Validate(expr string) error {
	_, err := Parse(expr)
	return err
}

// Next 按 IANA 时区计算严格晚于 from 的下一次执行时间。
func Next(expr string, from time.Time, timeZone string) (time.Time, error) {
	schedule, err := Parse(expr)
	if err != nil {
		return time.Time{}, err
	}
	location, err := time.LoadLocation(timeZone)
	if err != nil {
		return time.Time{}, fmt.Errorf("无效的时区 %q: %w", timeZone, err)
	}
	return schedule.Next(from.In(location))
}

// Next 使用 from 所在的时区计算严格晚于它的下一次执行时间。
func (s *Schedule) Next(from time.Time) (time.Time, error) {
	if s.isEvery {
		return from.Add(s.everyD), nil
	}

	// 沿实际时间线逐分钟搜索，可自然跳过不存在的本地时间，并保留重复时间。
	t := from.Truncate(time.Minute).Add(time.Minute)
	maxYear := t.Year() + 5

	for t.Year() <= maxYear {
		if s.months[int(t.Month())] &&
			s.doms[t.Day()] &&
			s.dows[int(t.Weekday())] &&
			s.hours[t.Hour()] &&
			s.minutes[t.Minute()] {
			return t, nil
		}
		t = t.Add(time.Minute)
	}

	return time.Time{}, fmt.Errorf("未能在未来 5 年内找到匹配的执行时间")
}

// normalize 处理别名和快捷写法。
func normalize(expr string) (string, bool, time.Duration, error) {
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

// parseField 解析单个 Cron 字段（如 "*/15", "1-5", "1,2,5", "*"）。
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
					if len(rangeParts) != 2 {
						return nil, fmt.Errorf("无效的范围: %s", subParts[0])
					}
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
					if s == 7 && minVal == 0 && maxVal == 6 {
						end = 7
					}
				}
			}

			for i := start; i <= end; i += step {
				value := i
				if value == 7 && minVal == 0 && maxVal == 6 {
					value = 0
				}
				if value >= minVal && value <= maxVal {
					result[value] = true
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
				value := i
				if value == 7 && minVal == 0 && maxVal == 6 {
					value = 0
				}
				if value >= minVal && value <= maxVal {
					result[value] = true
				}
			}
		} else {
			val, err := strconv.Atoi(part)
			if err != nil {
				return nil, fmt.Errorf("无效的数值: %s", part)
			}
			if val == 7 && minVal == 0 && maxVal == 6 {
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
