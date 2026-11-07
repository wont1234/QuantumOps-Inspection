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
	"strings"
	"time"

	sharedcron "github.com/ydcloud-dy/opshub/internal/cron"
)

// ParseNextRunTime 根据当前时间和 Cron 表达式计算下一次执行时间。
func ParseNextRunTime(cronExpr string, from time.Time) (time.Time, error) {
	schedule, err := sharedcron.Parse(cronExpr)
	if err != nil {
		return time.Time{}, err
	}
	return schedule.Next(from)
}

// GetNextRunTimes 计算未来的 N 次执行时间点。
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

// ExplainCron 将 Cron 表达式转化为通俗易懂的中文描述。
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
