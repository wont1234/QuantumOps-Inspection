package server

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"

	"github.com/ydcloud-dy/opshub/plugins/kubernetes/model"
	"github.com/ydcloud-dy/opshub/plugins/kubernetes/service"
)

func testReportDocument() *service.ReportDocument {
	return &service.ReportDocument{
		GeneratedAt: time.Date(2026, 11, 4, 12, 0, 0, 0, time.Local), Total: 1, SuccessCount: 1,
		Entries: []service.ReportEntry{{InspectionID: 7, ClusterName: "cluster-a", Status: "completed", Exported: true}},
		Issues:  []service.ReportIssue{{ClusterName: "cluster-a", Section: "节点健康", Name: "CPU", Severity: "major", Status: "warning", TargetText: "Node node-a"}},
		Items: []service.ReportCheckItem{{
			InspectionID: 7,
			ClusterName:  "cluster-a", Section: "节点健康", Category: "节点OS", Name: "=HYPERLINK(\"bad\")",
			Severity: "major", Status: "warning", Value: "93.8%", Expected: "<90%",
			Targets: []model.CheckTarget{{Kind: "Node", Name: "node-a"}}, TargetTotal: 1,
		}},
		Clusters: []service.ClusterReport{{
			InspectionID: 7, ClusterName: "cluster-a<script>alert(1)</script>",
			Sections: []service.ReportSection{{
				Name:   "节点健康",
				Items:  []service.ReportCheckItem{{Category: "节点OS", Name: "=HYPERLINK(\"bad\")", Severity: "major", Status: "warning", TargetText: "Node node-a"}},
				Tables: []service.ReportTable{{Name: "节点实测", Headers: []string{"节点", "CPU实际使用率"}, Rows: [][]string{{"node-a", "93.8%"}}}},
			}},
		}},
	}
}

func TestRenderInspectionHTMLSelfContainedAndEscaped(t *testing.T) {
	data, err := renderInspectionHTML(testReportDocument())
	if err != nil {
		t.Fatal(err)
	}
	html := string(data)
	if strings.Contains(html, "cluster-a<script>") || !strings.Contains(html, "cluster-a&lt;script&gt;") {
		t.Fatal("HTML 未正确转义集群名称")
	}
	if strings.Contains(html, "<script src=") || strings.Contains(html, "src=\"http") || strings.Contains(html, "href=\"http") || strings.Contains(html, "innerHTML") {
		t.Fatal("HTML 必须自包含，且不得加载外部资源或动态拼接 HTML")
	}
	for _, text := range []string{"批次总览", "统一检查项清单", "节点实测", "93.8%", "重要", "复制已加载目标", "评分口径"} {
		if !strings.Contains(html, text) {
			t.Fatalf("HTML 缺少 %q", text)
		}
	}
	if strings.Contains(html, "跨集群问题清单</h2>") || strings.Count(html, "=HYPERLINK") != 1 {
		t.Fatal("HTML 仍重复渲染问题或分区检查项")
	}
}

func TestRenderInspectionExcelCanReopen(t *testing.T) {
	data, err := renderInspectionExcel(testReportDocument())
	if err != nil {
		t.Fatal(err)
	}
	file, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	for _, sheet := range []string{"批次总览", "跨集群问题", "定位目标明细", "节点健康"} {
		if index, err := file.GetSheetIndex(sheet); err != nil || index < 0 {
			t.Fatalf("缺少 Sheet %q: index=%d err=%v", sheet, index, err)
		}
	}
	rows, err := file.GetRows("节点健康")
	if err != nil {
		t.Fatal(err)
	}
	foundNode := false
	for _, row := range rows {
		for _, cell := range row {
			if cell == "93.8%" {
				foundNode = true
			}
		}
	}
	if !foundNode {
		t.Fatal("Excel 未包含节点实测使用率")
	}
}

func TestRenderInspectionMultiClusterReport(t *testing.T) {
	document := testReportDocument()
	document.Clusters[0].ClusterName = "cluster-a"
	second := document.Clusters[0]
	second.InspectionID = 8
	second.ClusterName = "cluster-b"
	document.Total = 2
	document.SuccessCount = 2
	document.Entries = append(document.Entries, service.ReportEntry{InspectionID: 8, ClusterName: "cluster-b", Status: "completed", Exported: true})
	document.Clusters = append(document.Clusters, second)

	htmlData, err := renderInspectionHTML(document)
	if err != nil {
		t.Fatal(err)
	}
	html := string(htmlData)
	if !strings.Contains(html, "集群：cluster-a") || !strings.Contains(html, "集群：cluster-b") {
		t.Fatal("HTML 总报告未包含全部集群分区")
	}

	excelData, err := renderInspectionExcel(document)
	if err != nil {
		t.Fatal(err)
	}
	file, err := excelize.OpenReader(bytes.NewReader(excelData))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	rows, err := file.GetRows("节点健康")
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	for _, row := range rows {
		if len(row) > 0 && (row[0] == "cluster-a" || row[0] == "cluster-b") {
			found[row[0]] = true
		}
	}
	if !found["cluster-a"] || !found["cluster-b"] {
		t.Fatalf("Excel 多集群明细首列不完整: %v", found)
	}
}

func TestRenderInspectionHTMLNavigationPrintingAndAccessibility(t *testing.T) {
	data, err := renderInspectionHTML(testReportDocument())
	if err != nil {
		t.Fatal(err)
	}
	html := string(data)
	for _, snippet := range []string{
		"aria-label=\"集群与分区目录\"", "href=\"#cluster-0\"", "id=\"cluster-0\"",
		"href=\"#cluster-0-section-0\"", "id=\"cluster-0-section-0\"",
		"id=\"printReport\"", "id=\"printSummary\"", "window.print();",
		"window.addEventListener('beforeprint',preparePrint)", "window.addEventListener('afterprint',restorePrint)",
		"matchedRows.forEach(function(row){row.hidden=false;collectPrintDetails(row);});", "state.element.open=state.open",
		"id=\"matchCount\" role=\"status\" aria-live=\"polite\"", "id=\"copyFeedback\" role=\"status\" aria-live=\"polite\"",
		":focus-visible", "<caption class=\"sr-only\">", "scope=\"col\"",
		"data-cluster=\"cluster-a\"", "data-section=\"节点健康\"", "data-status=\"warning\"", "data-severity=\"major\"",
		"keyword.addEventListener('input',scheduleFilters)", "filterTimer=window.setTimeout",
		"var pageSize=100", "id=\"checkPagination\"", "document.createDocumentFragment()", "body.appendChild(fragment)",
		`.join('\n')`,
	} {
		if !strings.Contains(html, snippet) {
			t.Errorf("HTML 缺少交互或语义标记 %q", snippet)
		}
	}
	if got := strings.Count(html, "row.textContent.toLowerCase()"); got != 1 {
		t.Fatalf("检查项搜索文本初始化次数=%d，应仅为 1", got)
	}
	if got := strings.Count(html, "block.textContent.toLowerCase()"); got != 1 {
		t.Fatalf("资源搜索文本初始化次数=%d，应仅为 1", got)
	}
	if got := strings.Count(html, "class=\"check-row\""); got != 1 {
		t.Fatalf("统一清单检查项重复渲染，行数=%d", got)
	}
}

func TestRenderInspectionHTMLEmptyStates(t *testing.T) {
	data, err := renderInspectionHTML(&service.ReportDocument{GeneratedAt: time.Date(2026, 11, 4, 12, 0, 0, 0, time.Local)})
	if err != nil {
		t.Fatal(err)
	}
	html := string(data)
	if !strings.Contains(html, "无可展示的检查项；全部任务状态和失败原因见批次总览。") {
		t.Fatal("原始无检查项状态缺失")
	}
	if strings.Contains(html, "id=\"noCheckMatches\"") {
		t.Fatal("原始无检查项时不应渲染筛选无结果提示")
	}
	if !strings.Contains(html, "id=\"noResourceData\" class=\"empty\">无成功导出的集群资源明细。") {
		t.Fatal("原始无资源明细状态缺失或与筛选无结果混淆")
	}
}

func TestRenderInspectionExcelAutoFilters(t *testing.T) {
	data, err := renderInspectionExcel(testReportDocument())
	if err != nil {
		t.Fatal(err)
	}
	for sheet, filterRange := range map[string]string{
		"批次总览":   "A3:J4",
		"跨集群问题":  "A3:L4",
		"定位目标明细": "A3:L4",
		"节点健康":   "A3:J4",
	} {
		xml := strings.ReplaceAll(inspectionWorksheetXML(t, data, sheet), "$", "")
		if !strings.Contains(xml, "<autoFilter ref=\""+filterRange+"\"") {
			t.Errorf("Sheet %q 缺少 AutoFilter %q: %s", sheet, filterRange, xml)
		}
	}
}

func TestRenderInspectionExcelBoundedTargetsAndLoadedDetail(t *testing.T) {
	document := testReportDocument()
	targets := make([]model.CheckTarget, 5)
	for index := range targets {
		targets[index] = model.CheckTarget{
			Kind: "Pod", Namespace: fmt.Sprintf("ns-%d", index), Name: fmt.Sprintf("pod-%d", index),
			Node: fmt.Sprintf("node-%d", index), Container: fmt.Sprintf("container-%d", index), Path: fmt.Sprintf("/var/log/%d", index),
		}
	}
	longDetail := strings.Repeat("长", 600)
	document.Items[0].Targets = targets
	document.Items[0].TargetTotal = 9
	document.Items[0].TargetText = "Pod history/not-loaded"
	document.Items[0].Detail = longDetail
	document.Issues[0].InspectionID = 7
	document.Issues[0].Category = "节点OS"
	document.Issues[0].Targets = targets
	document.Issues[0].TargetTotal = 9
	document.Issues[0].TargetText = "Pod history/not-loaded"
	document.Issues[0].Detail = longDetail
	sectionItem := &document.Clusters[0].Sections[0].Items[0]
	sectionItem.Targets = targets
	sectionItem.TargetTotal = 9
	sectionItem.TargetText = "Pod history/not-loaded"
	sectionItem.Detail = longDetail

	data, err := renderInspectionExcel(document)
	if err != nil {
		t.Fatal(err)
	}
	file, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	for sheet, cell := range map[string]string{"跨集群问题": "J4", "节点健康": "H4"} {
		summary, err := file.GetCellValue(sheet, cell)
		if err != nil {
			t.Fatal(err)
		}
		for _, text := range []string{"总数 9", "已加载 5", "pod-0", "pod-1", "pod-2"} {
			if !strings.Contains(summary, text) {
				t.Errorf("%s 定位目标摘要缺少 %q: %q", sheet, text, summary)
			}
		}
		for _, text := range []string{"pod-3", "pod-4", "not-loaded"} {
			if strings.Contains(summary, text) {
				t.Errorf("%s 定位目标摘要包含有界范围外目标 %q: %q", sheet, text, summary)
			}
		}
	}
	for sheet, cell := range map[string]string{"跨集群问题": "K4", "节点健康": "I4"} {
		detail, err := file.GetCellValue(sheet, cell)
		if err != nil {
			t.Fatal(err)
		}
		if detail != longDetail {
			t.Errorf("%s 长详情被提前截断：字符数=%d", sheet, len([]rune(detail)))
		}
	}

	rows, err := file.GetRows("定位目标明细")
	if err != nil {
		t.Fatal(err)
	}
	expectedHeaders := []string{"巡检ID", "集群", "分区", "类别", "检查项", "目标序号", "Kind", "Namespace", "Name", "Node", "Container", "Path"}
	headerFound := false
	loadedRows := 0
	for _, row := range rows {
		if len(row) == len(expectedHeaders) && strings.Join(row, "|") == strings.Join(expectedHeaders, "|") {
			headerFound = true
		}
		if len(row) < len(expectedHeaders) || row[0] != "7" {
			continue
		}
		index := loadedRows
		loadedRows++
		if row[5] != fmt.Sprint(loadedRows) || row[6] != "Pod" || row[7] != fmt.Sprintf("ns-%d", index) || row[8] != fmt.Sprintf("pod-%d", index) || row[9] != fmt.Sprintf("node-%d", index) || row[10] != fmt.Sprintf("container-%d", index) || row[11] != fmt.Sprintf("/var/log/%d", index) {
			t.Errorf("目标明细字段或序号错误: %v", row)
		}
	}
	if !headerFound {
		t.Fatal("定位目标明细缺少必需表头")
	}
	if loadedRows != len(targets) {
		t.Fatalf("定位目标明细行数=%d，只应有 %d 个实际加载目标", loadedRows, len(targets))
	}
}

func inspectionWorksheetXML(t *testing.T, data []byte, sheet string) string {
	t.Helper()
	file, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	index, err := file.GetSheetIndex(sheet)
	if closeErr := file.Close(); closeErr != nil {
		t.Fatal(closeErr)
	}
	if err != nil || index < 0 {
		t.Fatalf("找不到 Sheet %q: index=%d err=%v", sheet, index, err)
	}
	archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	name := fmt.Sprintf("xl/worksheets/sheet%d.xml", index+1)
	for _, entry := range archive.File {
		if entry.Name != name {
			continue
		}
		reader, err := entry.Open()
		if err != nil {
			t.Fatal(err)
		}
		content, readErr := io.ReadAll(reader)
		closeErr := reader.Close()
		if readErr != nil {
			t.Fatal(readErr)
		}
		if closeErr != nil {
			t.Fatal(closeErr)
		}
		return string(content)
	}
	t.Fatalf("找不到工作表 XML %q", name)
	return ""
}

func TestSafeExcelText(t *testing.T) {
	for _, value := range []string{"=1+1", "+cmd", "@sum", "-2+3"} {
		if got := safeExcelText(value); !strings.HasPrefix(got, "'") {
			t.Fatalf("公式样式文本 %q 未转义: %q", value, got)
		}
	}
	if got := safeExcelText("-"); got != "-" {
		t.Fatalf("空值占位符被修改: %q", got)
	}
	longDetail := strings.Repeat("详", 600)
	if got := safeExcelText(longDetail); got != longDetail {
		t.Fatal("600 字详情不应按 500 字截断")
	}
	overLimit := strings.Repeat("x", 32768)
	if got := safeExcelText(overLimit); len([]rune(got)) != 32767 || !strings.Contains(got, "已截断") {
		t.Fatalf("Excel 32767 字符截断不正确：字符数=%d", len([]rune(got)))
	}
	longFormula := "=" + strings.Repeat("x", 32767)
	if got := safeExcelText(longFormula); len([]rune(got)) != 32767 || !strings.HasPrefix(got, "'=") || !strings.Contains(got, "已截断") {
		t.Fatalf("超长公式文本未同时安全转义并限制长度：字符数=%d", len([]rune(got)))
	}
}
