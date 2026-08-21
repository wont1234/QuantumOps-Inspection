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
	"bytes"
	"encoding/json"
	"fmt"
	"html/template"
	"net/http"
	"time"

	"gorm.io/gorm"

	"github.com/ydcloud-dy/opshub/plugins/monitor/model"
)

// InspectionNotifier 巡检通知器
type InspectionNotifier struct {
	db *gorm.DB
}

// NewInspectionNotifier 创建巡检通知器
func NewInspectionNotifier(db *gorm.DB) *InspectionNotifier {
	return &InspectionNotifier{db: db}
}

// SendReport 发送巡检报告
func (n *InspectionNotifier) SendReport(report *model.InspectionReport, result *InspectionResult, noticeObjectIDs []uint) {
	for _, noticeObjectID := range noticeObjectIDs {
		go n.sendToNoticeObject(report, result, noticeObjectID)
	}
}

// sendToNoticeObject 发送到通知对象
func (n *InspectionNotifier) sendToNoticeObject(report *model.InspectionReport, result *InspectionResult, noticeObjectID uint) {
	var noticeObject model.NoticeObject
	if err := n.db.First(&noticeObject, noticeObjectID).Error; err != nil {
		fmt.Printf("[InspectionNotifier] 获取通知对象失败: %v\n", err)
		return
	}

	// 解析路由配置
	var routes []map[string]interface{}
	if err := json.Unmarshal([]byte(noticeObject.Routes), &routes); err != nil {
		fmt.Printf("[InspectionNotifier] 解析路由失败: %v\n", err)
		return
	}

	for _, route := range routes {
		routeType, _ := route["type"].(string)
		config, _ := route["config"].(map[string]interface{})

		switch routeType {
		case "email":
			n.sendEmail(report, result, config)
		case "dingtalk":
			n.sendDingTalk(report, result, config)
		case "feishu":
			n.sendFeishu(report, result, config)
		case "webhook":
			n.sendWebhook(report, result, config)
		default:
			fmt.Printf("[InspectionNotifier] 不支持的路由类型: %s\n", routeType)
		}
	}
}

// sendEmail 发送邮件
func (n *InspectionNotifier) sendEmail(report *model.InspectionReport, result *InspectionResult, config map[string]interface{}) {
	// TODO: 实现邮件发送
	fmt.Println("[InspectionNotifier] 邮件发送功能待实现")
}

// sendDingTalk 发送钉钉
func (n *InspectionNotifier) sendDingTalk(report *model.InspectionReport, result *InspectionResult, config map[string]interface{}) {
	webhook, _ := config["webhook"].(string)
	if webhook == "" {
		fmt.Println("[InspectionNotifier] 钉钉 webhook 未配置")
		return
	}

	// 构建消息
	message := n.buildDingTalkMessage(report, result)

	// 发送请求
	payload := map[string]interface{}{
		"msgtype": "markdown",
		"markdown": map[string]string{
			"title": "QuantumOps 巡检报告",
			"text":  message,
		},
	}

	jsonData, _ := json.Marshal(payload)
	resp, err := http.Post(webhook, "application/json", bytes.NewBuffer(jsonData))
	if err != nil {
		fmt.Printf("[InspectionNotifier] 发送钉钉失败: %v\n", err)
		return
	}
	defer resp.Body.Close()

	fmt.Printf("[InspectionNotifier] 钉钉发送成功，状态码: %d\n", resp.StatusCode)
}

// sendFeishu 发送飞书
func (n *InspectionNotifier) sendFeishu(report *model.InspectionReport, result *InspectionResult, config map[string]interface{}) {
	webhook, _ := config["webhook"].(string)
	if webhook == "" {
		fmt.Println("[InspectionNotifier] 飞书 webhook 未配置")
		return
	}

	// 构建消息
	message := n.buildFeishuMessage(report, result)

	// 发送请求
	payload := map[string]interface{}{
		"msg_type": "interactive",
		"card":     message,
	}

	jsonData, _ := json.Marshal(payload)
	resp, err := http.Post(webhook, "application/json", bytes.NewBuffer(jsonData))
	if err != nil {
		fmt.Printf("[InspectionNotifier] 发送飞书失败: %v\n", err)
		return
	}
	defer resp.Body.Close()

	fmt.Printf("[InspectionNotifier] 飞书发送成功，状态码: %d\n", resp.StatusCode)
}

// sendWebhook 发送通用 Webhook
func (n *InspectionNotifier) sendWebhook(report *model.InspectionReport, result *InspectionResult, config map[string]interface{}) {
	webhook, _ := config["webhook"].(string)
	if webhook == "" {
		fmt.Println("[InspectionNotifier] Webhook 未配置")
		return
	}

	// 构建消息
	payload := map[string]interface{}{
		"type":       "inspection_report",
		"score":      result.Score,
		"summary":    result.Summary,
		"total":      result.TotalChecks,
		"passed":     result.PassedChecks,
		"warning":    result.WarningChecks,
		"failed":     result.FailedChecks,
		"duration":   report.Duration,
		"executedAt": result.ExecutedAt.Format(time.RFC3339),
		"clusters":   result.Clusters,
	}

	jsonData, _ := json.Marshal(payload)
	resp, err := http.Post(webhook, "application/json", bytes.NewBuffer(jsonData))
	if err != nil {
		fmt.Printf("[InspectionNotifier] 发送 Webhook 失败: %v\n", err)
		return
	}
	defer resp.Body.Close()

	fmt.Printf("[InspectionNotifier] Webhook 发送成功，状态码: %d\n", resp.StatusCode)
}

// buildDingTalkMessage 构建钉钉消息
func (n *InspectionNotifier) buildDingTalkMessage(report *model.InspectionReport, result *InspectionResult) string {
	// 确定状态图标
	statusIcon := "✅"
	if result.FailedChecks > 0 {
		statusIcon = "❌"
	} else if result.WarningChecks > 0 {
		statusIcon = "⚠️"
	}

	// 构建消息模板
	tmpl := `### {{.StatusIcon}} QuantumOps 巡检报告

**健康评分**: {{.Score}}/100

**检查概况**:
- 总检查项: {{.Total}}
- 通过: {{.Passed}} ✅
- 警告: {{.Warning}} ⚠️
- 失败: {{.Failed}} ❌

**执行耗时**: {{.Duration}}秒

**摘要**: {{.Summary}}

{{if .Recommendations}}
**建议**:
{{range .Recommendations}}
- {{.}}
{{end}}
{{end}}

---
*QuantumOps 量子运维平台*`

	data := map[string]interface{}{
		"StatusIcon":      statusIcon,
		"Score":           result.Score,
		"Total":           result.TotalChecks,
		"Passed":          result.PassedChecks,
		"Warning":         result.WarningChecks,
		"Failed":          result.FailedChecks,
		"Duration":        report.Duration,
		"Summary":         result.Summary,
		"Recommendations": result.Recommendations,
	}

	t, err := template.New("dingtalk").Parse(tmpl)
	if err != nil {
		return fmt.Sprintf("巡检报告: 评分 %d, %s", result.Score, result.Summary)
	}

	var buf bytes.Buffer
	if err := t.Execute(&buf, data); err != nil {
		return fmt.Sprintf("巡检报告: 评分 %d, %s", result.Score, result.Summary)
	}

	return buf.String()
}

// buildFeishuMessage 构建飞书消息
func (n *InspectionNotifier) buildFeishuMessage(report *model.InspectionReport, result *InspectionResult) map[string]interface{} {
	// 确定状态颜色
	statusColor := "green"
	if result.FailedChecks > 0 {
		statusColor = "red"
	} else if result.WarningChecks > 0 {
		statusColor = "orange"
	}

	// 构建卡片
	card := map[string]interface{}{
		"config": map[string]interface{}{
			"wide_screen_mode": true,
		},
		"header": map[string]interface{}{
			"title": map[string]string{
				"tag":     "plain_text",
				"content": "🔍 QuantumOps 巡检报告",
			},
			"template": statusColor,
		},
		"elements": []map[string]interface{}{
			{
				"tag": "div",
				"text": map[string]interface{}{
					"tag": "lark_md",
					"content": fmt.Sprintf("**健康评分**: %d/100\n\n**检查概况**:\n- 总检查项: %d\n- 通过: %d ✅\n- 警告: %d ⚠️\n- 失败: %d ❌\n\n**执行耗时**: %d秒\n\n**摘要**: %s",
						result.Score,
						result.TotalChecks,
						result.PassedChecks,
						result.WarningChecks,
						result.FailedChecks,
						report.Duration,
						result.Summary,
					),
				},
			},
		},
	}

	// 添加建议
	if len(result.Recommendations) > 0 {
		recommendations := "**建议**:\n"
		for _, rec := range result.Recommendations {
			recommendations += fmt.Sprintf("- %s\n", rec)
		}
		card["elements"] = append(card["elements"].([]map[string]interface{}), map[string]interface{}{
			"tag": "div",
			"text": map[string]interface{}{
				"tag":     "lark_md",
				"content": recommendations,
			},
		})
	}

	// 添加页脚
	card["elements"] = append(card["elements"].([]map[string]interface{}), map[string]interface{}{
		"tag": "note",
		"elements": []map[string]interface{}{
			{
				"tag": "plain_text",
				"content": "QuantumOps 量子运维平台",
			},
		},
	})

	return card
}

// GenerateDailyReport 生成日报
func (n *InspectionNotifier) GenerateDailyReport() (*model.InspectionReport, error) {
	// 获取今天的报告
	now := time.Now()
	startOfDay := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	endOfDay := startOfDay.Add(24 * time.Hour)

	var reports []model.InspectionReport
	if err := n.db.Where("schedule_type = ? AND created_at >= ? AND created_at < ?",
		model.ScheduleTypeDaily, startOfDay, endOfDay).
		Order("created_at DESC").
		Find(&reports).Error; err != nil {
		return nil, err
	}

	if len(reports) == 0 {
		return nil, fmt.Errorf("今日无巡检报告")
	}

	// 返回最新的日报
	return &reports[0], nil
}
