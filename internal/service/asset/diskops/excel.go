package diskops

import (
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/xuri/excelize/v2"
	"github.com/ydcloud-dy/opshub/internal/service/rbac"
	"github.com/ydcloud-dy/opshub/pkg/response"
)

func parseRows(file io.Reader) ([]Input, error) {
	f, e := excelize.OpenReader(file, excelize.Options{UnzipSizeLimit: 20 << 20, UnzipXMLSizeLimit: 20 << 20})
	if e != nil {
		return nil, errors.New("无法读取 xlsx，请检查文件及大小")
	}
	defer f.Close()
	rs, e := f.Rows(f.GetSheetName(0))
	if e != nil {
		return nil, errors.New("未找到工作表")
	}
	defer rs.Close()
	var out []Input
	idx := map[string]int{}
	for line := 1; rs.Next(); line++ {
		if line > 1000 {
			return nil, errors.New("请清除表尾多余空行")
		}
		row, e := rs.Columns()
		if e != nil {
			return nil, fmt.Errorf("第 %d 行读取失败", line)
		}
		if line == 1 {
			for i, v := range row {
				key := strings.TrimSpace(v)
				if strings.HasPrefix(key, "节点类型") {
					key = "节点类型"
				}
				if key != "" {
					if _, dup := idx[key]; dup {
						return nil, errors.New("表头重复")
					}
					idx[key] = i
				}
			}
			continue
		}
		if strings.TrimSpace(strings.Join(row, "")) == "" {
			continue
		}
		get := func(names ...string) string {
			for _, key := range names {
				if i, ok := idx[key]; ok && i < len(row) {
					if strings.Contains(key, "密码") {
						return row[i]
					}
					return strings.TrimSpace(row[i])
				}
			}
			return ""
		}
		in := Input{IP: get("IP", "内网IP"), EIP: get("EIP", "节点EIP"), User: get("账号"), Password: get("密码"), Role: get("节点类型"), Jump: get("部署机EIP", "部署机IP"), JumpUser: get("部署机账号"), JumpPassword: get("部署机密码"), Line: line}
		if in.User == "" {
			in.User = "root"
		}
		if in.EIP != "" {
			in.Jump, in.JumpUser, in.JumpPassword = "", "", ""
		}
		for k, v := range map[string]*int{"端口": &in.Port, "部署机端口": &in.JumpPort} {
			*v = 22
			if raw := get(k); raw != "" {
				n, err := strconv.Atoi(raw)
				if err != nil || n < 1 || n > 65535 {
					return nil, fmt.Errorf("第 %d 行%s无效", line, k)
				}
				*v = n
			}
		}
		if raw := get("盘符"); raw != "" {
			in.Disks = strings.Split(strings.ReplaceAll(raw, "，", ","), ",")
		}
		if _, err := resolve(in, Login{User: in.User, Password: in.Password}); err != nil {
			return nil, fmt.Errorf("第 %d 行 %w", line, err)
		}
		out = append(out, in)
		if len(out) > 50 {
			return nil, errors.New("每批最多 50 台")
		}
	}
	if len(out) == 0 || rs.Error() != nil {
		return nil, errors.New("请检查首张表中的表头与数据")
	}
	return out, nil
}
func (m *Manager) importRows(c *gin.Context) {
	r, err := c.Request.MultipartReader()
	if err != nil {
		bad(c, "请选择 xlsx")
		return
	}
	part, err := r.NextPart()
	if err != nil {
		bad(c, "请选择 xlsx")
		return
	}
	defer part.Close()
	rows, err := parseRows(part)
	if err != nil {
		bad(c, err.Error())
		return
	}
	for i := range rows {
		data := rows[i]
		key := m.save(ticket{owner: rbac.GetUserID(c), input: &data})
		if key == "" {
			bad(c, "临时缓存已满")
			return
		}
		rows[i].Password, rows[i].JumpPassword, rows[i].Ticket = "", "", key
	}
	response.Success(c, rows)
}
func workbook(c *gin.Context, name string, rows [][]string) {
	f := excelize.NewFile()
	defer f.Close()
	sheet := f.GetSheetName(0)
	_ = f.SetColWidth(sheet, "A", "O", 22)
	style, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true, Color: "FFFFFF"}, Fill: excelize.Fill{Type: "pattern", Color: []string{"28547A"}, Pattern: 1}})
	_ = f.SetRowStyle(sheet, 1, 1, style)
	for i, row := range rows {
		for j, s := range row {
			cell, _ := excelize.CoordinatesToCellName(j+1, i+1)
			if err := f.SetCellStr(sheet, cell, s); err != nil {
				bad(c, "表格写入失败")
				return
			}
		}
	}
	data, e := f.WriteToBuffer()
	if e != nil {
		bad(c, "导出失败")
		return
	}
	c.Header("Content-Disposition", "attachment; filename="+name+".xlsx")
	c.Data(200, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", data.Bytes())
}
func template(c *gin.Context) {
	workbook(c, "node-disks", [][]string{{"IP", "EIP", "端口", "账号", "密码", "节点类型", "部署机EIP", "部署机端口", "部署机账号", "部署机密码", "盘符"}})
}
func report(c *gin.Context) {
	var data []Result
	if c.ShouldBindJSON(&data) != nil || len(data) == 0 || len(data) > 50 {
		bad(c, "请先检查主机")
		return
	}
	rows := [][]string{{"Excel行", "IP", "连接地址", "连接方式", "部署机", "节点类型", "主机名", "阶段", "挂载检查", "阻断", "提醒", "操作记录", "fstab备份", "错误", "分盘计划"}}
	for _, r := range data {
		var plans []string
		for _, v := range r.Changes {
			plans = append(plans, v.Disk+" → "+v.VG+" "+v.Path+" "+v.Action)
		}
		rows = append(rows, []string{strconv.Itoa(r.Line), r.IP, r.Address, r.Mode, r.Via, r.Role, r.Hostname, r.Stage, r.Check, strings.Join(r.Blocks, "\n"), strings.Join(r.Warnings, "\n"), strings.Join(r.Steps, "\n"), r.Backup, r.Error, strings.Join(plans, "\n")})
	}
	workbook(c, "disk-report", rows)
}
