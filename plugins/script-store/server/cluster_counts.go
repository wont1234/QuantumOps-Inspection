package server

import (
	"encoding/csv"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/ydcloud-dy/opshub/plugins/script-store/model"
)

// 只转置本次配套脚本的最终汇总，不读取上传的清单，不再次查询集群。
func clusterCounts(script *model.PythonScript, dir string) string {
	if !officialCount(script.Content) {
		return ""
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	for _, entry := range entries {
		if !entry.Type().IsRegular() || !strings.EqualFold(filepath.Ext(entry.Name()), ".csv") {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		f, err := os.Open(path)
		if err != nil {
			continue
		}
		reader := csv.NewReader(f)
		header, err := reader.Read()
		if err != nil || len(header) != 12 || strings.TrimPrefix(header[0], "\ufeff") != "集群" || header[11] != "合计" {
			f.Close()
			continue
		}
		rows, err := reader.ReadAll()
		f.Close()
		if err != nil || len(rows) < 2 {
			return "\n纵表生成失败，请检查汇总文件。\n"
		}
		// 末行是跨集群合计，不把它当成独立集群，也不改动带 * 的不完整数量。
		last := rows[len(rows)-1][0]
		if last != "总计" && last != "已获取小计" {
			continue
		}
		var report, console strings.Builder
		report.WriteString("\ufeff")
		w := csv.NewWriter(&report)
		w.UseCRLF = true
		for i, row := range rows[:len(rows)-1] {
			if i > 0 {
				_ = w.Write([]string{"", ""})
			}
			_ = w.Write([]string{row[0], ""})
			fmt.Fprintf(&console, "\n%s\n", row[0])
			for j := 1; j < len(header)-1; j++ {
				_ = w.Write([]string{header[j], row[j]})
				fmt.Fprintf(&console, "%-14s  %s\n", header[j], row[j])
			}
		}
		w.Flush()
		name := "middleware_by_cluster.csv"
		if strings.EqualFold(name, entry.Name()) {
			name = "middleware_vertical.csv"
		}
		out, err := os.OpenFile(filepath.Join(dir, name), os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
		if err != nil {
			return console.String() + "纵表保存失败，原汇总保留。\n"
		}
		_, err = out.WriteString(report.String())
		if closeErr := out.Close(); err != nil || closeErr != nil {
			_ = os.Remove(filepath.Join(dir, name))
			return console.String() + "纵表写入失败，原汇总保留。\n"
		}
		return console.String()
	}
	return ""
}
