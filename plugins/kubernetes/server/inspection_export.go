package server

import (
	"bytes"
	"fmt"
	"html/template"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/xuri/excelize/v2"

	"github.com/ydcloud-dy/opshub/plugins/kubernetes/model"
	"github.com/ydcloud-dy/opshub/plugins/kubernetes/service"
)

func renderInspectionHTML(document *service.ReportDocument) ([]byte, error) {
	var output bytes.Buffer
	if err := inspectionHTMLTemplate.Execute(&output, document); err != nil {
		return nil, err
	}
	return output.Bytes(), nil
}

func reportSeverityLabel(severity string) string {
	switch severity {
	case "critical":
		return "严重"
	case "major":
		return "重要"
	case "minor":
		return "一般"
	default:
		return "-"
	}
}

func reportStatusLabel(status string) string {
	switch status {
	case "success":
		return "正常"
	case "completed":
		return "已完成"
	case "warning":
		return "警告"
	case "error":
		return "异常"
	case "failed":
		return "失败"
	case "running":
		return "运行中"
	case "pending":
		return "等待执行"
	default:
		return status
	}
}

func reportLongText(value string) bool {
	return utf8.RuneCountInString(value) > 80
}

func reportTime(value *time.Time) string {
	if value == nil || value.IsZero() {
		return "-"
	}
	return value.Format("2006-01-02 15:04:05")
}

var inspectionHTMLTemplate = template.Must(template.New("inspection-report").Funcs(template.FuncMap{
	"severityLabel": reportSeverityLabel,
	"statusLabel":   reportStatusLabel,
	"reportTime":    reportTime,
	"longText":      reportLongText,
}).Parse(`<!DOCTYPE html>
<html lang="zh-CN">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>Kubernetes 巡检总报告</title>
<style>
:root{color-scheme:light;--ink:#172033;--muted:#64748b;--line:#dbe3ee;--brand:#1d4ed8;--bg:#f4f7fb}
*{box-sizing:border-box}body{margin:0;background:var(--bg);color:var(--ink);font-family:"Microsoft YaHei","PingFang SC",Arial,sans-serif;font-size:13px;line-height:1.55}[hidden]{display:none!important}
main{max-width:1500px;margin:auto;padding:28px}h1{margin:0 0 8px;font-size:28px}h2{margin:28px 0 12px;padding:10px 14px;background:#1e3a8a;color:#fff;border-radius:8px}h3{margin:20px 0 8px;font-size:17px;border-left:4px solid var(--brand);padding-left:10px}a{color:#1d4ed8}:focus-visible{outline:3px solid #d97706;outline-offset:3px}.sr-only{position:absolute;width:1px;height:1px;padding:0;margin:-1px;overflow:hidden;clip:rect(0,0,0,0);white-space:nowrap;border:0}
.cover,.card,.filters,.directory{background:#fff;border:1px solid var(--line);border-radius:10px;padding:18px;margin-bottom:16px}.muted{color:var(--muted)}.stats{display:flex;flex-wrap:wrap;gap:10px;margin:16px 0}.stat{background:#fff;border:1px solid var(--line);border-radius:8px;padding:10px 16px;min-width:120px}.stat strong{display:block;font-size:22px}.legend{margin-top:8px}.legend .badge{margin-right:5px}
.directory ul{display:flex;flex-wrap:wrap;gap:6px 20px;margin:8px 0;padding-left:22px}.directory ul ul{flex-basis:100%;margin-top:2px}.directory li{max-width:100%;overflow-wrap:anywhere}.directory>ul>li:first-child{list-style:none;margin-left:-22px;flex-basis:100%}#checklist,.cluster-section,.cluster-section>section{scroll-margin-top:150px}.cluster-section:target>h2,.cluster-section>section:target>h3{background:#fef3c7}
.filters{position:sticky;top:0;z-index:5}.filter-grid{display:grid;grid-template-columns:minmax(180px,2fr) repeat(4,minmax(120px,1fr));gap:10px}.filter-actions{display:flex;align-items:center;gap:14px;flex-wrap:wrap;margin-top:12px}label{display:inline-flex;align-items:center;gap:6px}input,select,button{font:inherit}input,select{width:100%;border:1px solid #bac7d8;border-radius:6px;padding:7px 9px;background:#fff;color:var(--ink)}button{border:1px solid #9fb0c7;border-radius:6px;padding:6px 11px;background:#fff;color:#1e3a8a;cursor:pointer}button:hover{background:#eef4ff}button:disabled{cursor:not-allowed;opacity:.5}.check-label{white-space:nowrap}.check-label input{width:auto}.count{font-weight:600;color:#1e3a8a}.copy-feedback{min-height:1.5em}.pagination{display:flex;align-items:center;justify-content:center;gap:14px;flex-wrap:wrap;margin:12px 0}.print-summary{display:none}.empty button{margin-left:8px}
.table-wrap{overflow-x:auto;background:#fff;margin-bottom:14px;border:1px solid var(--line);border-radius:8px}table{width:100%;border-collapse:collapse}th,td{border-bottom:1px solid var(--line);border-right:1px solid var(--line);padding:8px 9px;text-align:left;vertical-align:top;white-space:pre-wrap;overflow-wrap:anywhere}th:last-child,td:last-child{border-right:0}tr:last-child td{border-bottom:0}th{background:#eaf0f8;font-weight:600;white-space:nowrap}tbody tr:nth-child(even) td{background:#fafcff}.check-table{min-width:1180px}.check-table td:nth-child(4){min-width:150px}.check-table td:nth-child(n+7){min-width:130px;max-width:320px}
.badge{display:inline-block;border-radius:4px;padding:1px 7px;font-weight:600;white-space:nowrap}.status-success,.status-completed{color:#15803d;background:#dcfce7}.status-warning,.status-pending,.status-running{color:#a16207;background:#fef9c3}.status-error,.status-failed{color:#b91c1c;background:#fee2e2}.severity-critical{color:#b91c1c;background:#fee2e2}.severity-major{color:#c2410c;background:#ffedd5}.severity-minor{color:#1d4ed8;background:#dbeafe}
.cluster-meta{display:flex;gap:16px;flex-wrap:wrap}.empty{padding:14px;color:var(--muted);background:#fff;border:1px dashed var(--line);border-radius:8px;margin:10px 0}.resource-details{background:#fff;border:1px solid var(--line);border-radius:8px;margin:8px 0;padding:0 12px}.resource-details>summary,.long-text>summary,.targets>summary{cursor:pointer;color:#1d4ed8;padding:8px 0}.resource-details>.table-wrap{margin-top:4px}.targets{min-width:170px;max-width:340px}.targets ol{margin:4px 0 8px;padding-left:22px}.targets li{margin-bottom:5px}.target-note{display:block;color:var(--muted);margin:4px 0}.copy-targets{padding:3px 8px;font-size:12px}.long-text{max-width:360px}.long-text>div{padding:4px 0 8px;white-space:pre-wrap}.noscript{color:#b91c1c}
@page{size:A4 landscape;margin:10mm}@media print{body{background:#fff;font-size:10px}main{max-width:none;padding:0}.filters,.copy-targets,.no-print{display:none!important}.print-summary{display:block!important;padding:8px 0;margin:8px 0;border-top:1px solid #172033;border-bottom:1px solid #172033;white-space:pre-wrap}.cover,.card{break-inside:avoid}h2{background:#fff;color:#172033;border-bottom:2px solid #1e3a8a;border-radius:0}h2,h3{break-after:avoid}.table-wrap{overflow:visible;border:0}table{break-ins:auto;min-width:0!important}thead{display:table-header-group}tr{break-inside:auto}th,td{padding:4px;max-width:none!important}th{background:#eaf0f8!important;-webkit-print-color-adjust:exact;print-color-adjust:exact}.resource-details{break-inside:auto}}
@media(max-width:900px){main{padding:12px}.filter-grid{grid-template-columns:1fr 1fr}.filters{position:static}}
</style>
</head>
<body><main>
<section class="cover"><h1>Kubernetes 巡检总报告</h1><div class="muted">生成时间：{{.GeneratedAt.Format "2006-01-02 15:04:05"}} · 请求 {{.Total}} 个巡检任务</div>
<div class="stats"><div class="stat"><strong>{{.SuccessCount}}</strong>成功导出集群</div><div class="stat"><strong>{{.FailureCount}}</strong>未导出任务</div><div class="stat"><strong>{{.SeverityStats.Total}}</strong>异常检查项</div><div class="stat"><strong>{{.SeverityStats.Critical}}</strong>严重异常</div><div class="stat"><strong>{{.SeverityStats.Major}}</strong>重要异常</div><div class="stat"><strong>{{.SeverityStats.Minor}}</strong>一般异常</div></div>
<div><strong>评分口径：</strong>正常计 1、警告计 0.5、异常计 0，重要级别不参与评分；评分与执行状态、重要级别相互独立。</div><div class="legend"><span class="badge severity-critical">严重</span><span class="badge severity-major">重要</span><span class="badge severity-minor">一般</span><span class="badge status-success">正常</span><span class="badge status-warning">警告</span><span class="badge status-error">异常</span></div></section>
<h2 id="overview">批次总览</h2><div class="table-wrap" role="region" aria-label="批次总览表格" tabindex="0"><table><caption class="sr-only">批次任务执行与导出状态</caption><thead><tr><th scope="col">巡检ID</th><th scope="col">集群</th><th scope="col">状态</th><th scope="col">导出</th><th scope="col">评分</th><th scope="col">耗时(秒)</th><th scope="col">开始时间</th><th scope="col">结束时间</th><th scope="col">说明</th></tr></thead><tbody>{{range .Entries}}<tr><td>{{.InspectionID}}</td><td>{{if .ClusterName}}{{.ClusterName}}{{else}}-{{end}}</td><td><span class="badge status-{{.Status}}">{{statusLabel .Status}}</span></td><td>{{if .Exported}}是{{else}}否{{end}}</td><td>{{.Score}}</td><td>{{.Duration}}</td><td>{{reportTime .StartTime}}</td><td>{{reportTime .EndTime}}</td><td>{{if .Reason}}{{.Reason}}{{else}}-{{end}}</td></tr>{{end}}</tbody></table></div>
<nav class="directory no-print" aria-label="集群与分区目录"><strong>集群与分区目录</strong><ul><li><a href="#checklist">统一检查项清单</a></li>{{range $clusterIndex, $cluster := .Clusters}}<li><a href="#cluster-{{$clusterIndex}}">集群：{{if $cluster.ClusterName}}{{$cluster.ClusterName}}{{else}}未命名集群{{end}}</a>{{if $cluster.Sections}}<ul>{{range $sectionIndex, $section := $cluster.Sections}}<li><a href="#cluster-{{$clusterIndex}}-section-{{$sectionIndex}}">{{$section.Name}}</a></li>{{end}}</ul>{{end}}</li>{{end}}</ul></nav>
<h2 id="checklist">统一检查项清单</h2>
<section class="filters no-print" aria-label="报告筛选"><div class="filter-grid"><input id="keyword" type="search" placeholder="关键词：检查项、目标、详情或资源明细" aria-label="关键词"><select id="clusterFilter" aria-label="集群"><option value="">全部集群</option></select><select id="sectionFilter" aria-label="分区"><option value="">全部分区</option></select><select id="statusFilter" aria-label="状态"><option value="">全部状态</option><option value="error">异常</option><option value="warning">警告</option><option value="success">正常</option></select><select id="severityFilter" aria-label="重要级别"><option value="">全部级别</option><option value="critical">严重</option><option value="major">重要</option><option value="minor">一般</option></select></div><div class="filter-actions"><label class="check-label"><input id="issuesOnly" type="checkbox" checked>仅看问题</label><label class="check-label">排序<select id="sortOrder"><option value="severity">严重度优先</option><option value="original">原始顺序</option></select></label><button id="resetFilters" type="button">重置</button><button id="printReport" type="button">打印当前筛选结果</button><span class="count" id="matchCount" role="status" aria-live="polite" aria-atomic="true">0/0</span><span class="muted" id="resourceCount"></span><span class="muted copy-feedback" id="copyFeedback" role="status" aria-live="polite" aria-atomic="true"></span></div><noscript><div class="noscript">当前浏览器禁用了 JavaScript，筛选、分页与复制不可用；全部报告内容仍可阅读和打印。</div></noscript></section>
<div id="printSummary" class="print-summary" aria-label="当前筛选与计数摘要">打印筛选摘要：全部检查项与资源明细。</div>
{{if .Items}}<div class="table-wrap" role="region" aria-label="统一检查项清单表格" tabindex="0"><table class="check-table"><caption class="sr-only">统一检查项清单，包含集群、分区、状态、定位目标、详情与建议</caption><thead><tr><th scope="col">集群</th><th scope="col">分区</th><th scope="col">类别</th><th scope="col">检查项</th><th scope="col">等级</th><th scope="col">状态</th><th scope="col">当前值</th><th scope="col">期望值</th><th scope="col">定位目标</th><th scope="col">详情</th><th scope="col">建议</th></tr></thead><tbody id="checkRows">{{range .Items}}<tr class="check-row" data-cluster="{{.ClusterName}}" data-section="{{.Section}}" data-status="{{.Status}}" data-severity="{{.Severity}}"><td>{{.ClusterName}}</td><td>{{.Section}}</td><td>{{.Category}}</td><td>{{.Name}}</td><td><span class="badge severity-{{.Severity}}">{{severityLabel .Severity}}</span></td><td><span class="badge status-{{.Status}}">{{statusLabel .Status}}</span></td><td>{{if .Value}}{{.Value}}{{else}}-{{end}}</td><td>{{if .Expected}}{{.Expected}}{{else}}-{{end}}</td><td>{{if or .Targets .TargetTotal}}<details class="targets"><summary>已加载 {{len .Targets}} / 总数 {{.TargetTotal}}</summary>{{if .Targets}}<ol class="target-list">{{range .Targets}}<li>{{.String}}</li>{{end}}</ol><button class="copy-targets" type="button">复制已加载目标</button>{{end}}{{if gt .TargetTotal (len .Targets)}}<span class="target-note">仅加载前 {{len .Targets}} 个，未补采其余历史目标。</span>{{end}}</details>{{else}}-{{end}}</td><td>{{if .Detail}}{{if longText .Detail}}<details class="long-text"><summary>查看详情</summary><div>{{.Detail}}</div></details>{{else}}{{.Detail}}{{end}}{{else}}-{{end}}</td><td>{{if .Suggestion}}{{if longText .Suggestion}}<details class="long-text"><summary>查看建议</summary><div>{{.Suggestion}}</div></details>{{else}}{{.Suggestion}}{{end}}{{else}}-{{end}}</td></tr>{{end}}</tbody></table></div><nav id="checkPagination" class="pagination no-print" aria-label="检查项分页" hidden><button id="previousPage" type="button">上一页</button><span id="pageStatus" class="muted" aria-live="polite"></span><button id="nextPage" type="button">下一页</button></nav><div id="noCheckMatches" class="empty" hidden>当前筛选无匹配检查项。<button id="clearFilters" class="no-print" type="button">清除筛选</button></div>{{else}}<div class="empty">无可展示的检查项；全部任务状态和失败原因见批次总览。</div>{{end}}
<h2 id="resources">集群资源明细</h2><div class="muted">普通资源明细默认折叠；关键词、集群和分区筛选同时作用于本区域。</div><div id="noResourceMatches" class="empty" hidden>当前筛选无匹配资源明细。</div><div id="noResourceData" class="empty"{{if .Clusters}} hidden{{end}}>{{if .Clusters}}无可展示的资源明细。{{else}}无成功导出的集群资源明细。{{end}}</div>
{{range $clusterIndex, $cluster := .Clusters}}<section class="cluster-section" id="cluster-{{$clusterIndex}}"><h2>集群：{{.ClusterName}}（巡检ID {{.InspectionID}}）</h2><div class="card cluster-meta"><span>评分：<strong>{{.Score}}/100</strong></span><span>检查项：{{.Summary.TotalChecks}}</span><span>正常：{{.Summary.PassedChecks}}</span><span>警告：{{.Summary.WarningChecks}}</span><span>异常：{{.Summary.FailedChecks}}</span><span>耗时：{{.Duration}} 秒</span><span>开始：{{reportTime .StartTime}}</span><span>结束：{{reportTime .EndTime}}</span><span>评分口径：正常 1 / 警告 0.5 / 异常 0，级别不参与评分</span></div>
{{range $sectionIndex, $section := $cluster.Sections}}<section id="cluster-{{$clusterIndex}}-section-{{$sectionIndex}}"><h3>{{.Name}}</h3>{{range .Tables}}<details class="resource-block resource-details" data-cluster="{{$cluster.ClusterName}}" data-section="{{$section.Name}}"><summary>{{.Name}}（{{len .Rows}} 行）</summary><div class="table-wrap"><table><caption class="sr-only">{{$cluster.ClusterName}} / {{$section.Name}} / {{.Name}}</caption><thead><tr>{{range .Headers}}<th scope="col">{{.}}</th>{{end}}</tr></thead><tbody>{{range .Rows}}<tr>{{range .}}<td>{{.}}</td>{{end}}</tr>{{else}}<tr><td colspan="{{len .Headers}}">{{if .EmptyText}}{{.EmptyText}}{{else}}无明细数据。{{end}}</td></tr>{{end}}</tbody></table></div></details>{{end}}</section>{{end}}</section>{{end}}
</main>
<script>
(function(){
'use strict';
var rows=Array.prototype.slice.call(document.querySelectorAll('.check-row'));
var resources=Array.prototype.slice.call(document.querySelectorAll('.resource-block'));
var keyword=document.getElementById('keyword');
var cluster=document.getElementById('clusterFilter');
var section=document.getElementById('sectionFilter');
var status=document.getElementById('statusFilter');
var severity=document.getElementById('severityFilter');
var issuesOnly=document.getElementById('issuesOnly');
var sortOrder=document.getElementById('sortOrder');
var matchCount=document.getElementById('matchCount');
var resourceCount=document.getElementById('resourceCount');
var noCheckMatches=document.getElementById('noCheckMatches');
var noResourceMatches=document.getElementById('noResourceMatches');
var noResourceData=document.getElementById('noResourceData');
var pagination=document.getElementById('checkPagination');
var previousPage=document.getElementById('previousPage');
var nextPage=document.getElementById('nextPage');
var pageStatus=document.getElementById('pageStatus');
var printSummary=document.getElementById('printSummary');
var copyFeedback=document.getElementById('copyFeedback');
var pageSize=100;
var currentPage=1;
var matchedRows=[];
var matchedResources=[];
var filterTimer=0;
var feedbackTimer=0;
var printDetails=null;
rows.forEach(function(row,index){
row.dataset.order=String(index);
row.searchText=row.textContent.toLowerCase();
});
resources.forEach(function(block){block.searchText=block.textContent.toLowerCase();});
function fillOptions(select,values){
Array.from(new Set(values.filter(Boolean))).sort(function(a,b){return a.localeCompare(b,'zh-CN');}).forEach(function(value){var option=document.createElement('option');option.value=value;option.textContent=value;select.appendChild(option);});
}
fillOptions(cluster,rows.concat(resources).map(function(row){return row.dataset.cluster;}));
fillOptions(section,rows.concat(resources).map(function(row){return row.dataset.section;}));
function selectedText(control,fallback){
return control.selectedIndex>=0?control.options[control.selectedIndex].textContent:fallback;
}
function updatePrintSummary(){
printSummary.textContent=['打印筛选摘要','关键词：'+(keyword.value.trim()||'全部'),'集群：'+selectedText(cluster,'全部集群'),'分区：'+selectedText(section,'全部分区'),'状态：'+selectedText(status,'全部状态'),'重要级别：'+selectedText(severity,'全部级别'),'仅看问题：'+(issuesOnly.checked?'是':'否'),'排序：'+selectedText(sortOrder,'严重度优先'),'检查项 '+matchedRows.length+'/'+rows.length,'资源表 '+matchedResources.length+'/'+resources.length].join('；');
}
function renderPage(){
if(!pagination){return;}
var pageCount=Math.ceil(matchedRows.length/pageSize);
if(pageCount===0){currentPage=1;}else{if(currentPage>pageCount){currentPage=pageCount;}if(currentPage<1){currentPage=1;}}
var start=(currentPage-1)*pageSize;
matchedRows.forEach(function(row,index){row.hidden=index<start||index>=start+pageSize;});
pagination.hidden=matchedRows.length<=pageSize;
pageStatus.textContent=pageCount?'第 '+currentPage+'/'+pageCount+' 页，每页最多 '+pageSize+' 项':'第 0/0 页';
previousPage.disabled=currentPage<=1;
nextPage.disabled=pageCount===0||currentPage>=pageCount;
}
function applyFilters(){
var query=keyword.value.trim().toLowerCase();
matchedRows=[];
matchedResources=[];
rows.forEach(function(row){
var matches=(!query||row.searchText.indexOf(query)>=0)&&(!cluster.value||row.dataset.cluster===cluster.value)&&(!section.value||row.dataset.section===section.value)&&(!status.value||row.dataset.status===status.value)&&(!severity.value||row.dataset.severity===severity.value)&&(!issuesOnly.checked||row.dataset.status==='error'||row.dataset.status==='warning');
row.filterMatch=matches;
row.hidden=!matches;
if(matches){matchedRows.push(row);}
});
resources.forEach(function(block){
var matches=(!query||block.searchText.indexOf(query)>=0)&&(!cluster.value||block.dataset.cluster===cluster.value)&&(!section.value||block.dataset.section===section.value);
block.filterMatch=matches;
block.hidden=!matches;
if(matches){matchedResources.push(block);}
});
matchCount.textContent='检查项 '+matchedRows.length+'/'+rows.length;
resourceCount.textContent='资源表 '+matchedResources.length+'/'+resources.length;
if(noCheckMatches){noCheckMatches.hidden=matchedRows.length!==0;}
noResourceMatches.hidden=resources.length===0||matchedResources.length!==0;
noResourceData.hidden=resources.length!==0;
renderPage();
updatePrintSummary();
}
function sortRows(){
var body=document.getElementById('checkRows');
if(!body){return;}
var severityRank={critical:0,major:1,minor:2};
var statusRank={error:0,warning:1,success:2};
rows=rows.slice().sort(function(a,b){
if(sortOrder.value==='severity'){
var level=(severityRank[a.dataset.severity]===undefined?9:severityRank[a.dataset.severity])-(severityRank[b.dataset.severity]===undefined?9:severityRank[b.dataset.severity]);
if(level){return level;}
var state=(statusRank[a.dataset.status]===undefined?9:statusRank[a.dataset.status])-(statusRank[b.dataset.status]===undefined?9:statusRank[b.dataset.status]);
if(state){return state;}
var clusterOrder=a.dataset.cluster.localeCompare(b.dataset.cluster,'zh-CN');
if(clusterOrder){return clusterOrder;}
}
return Number(a.dataset.order)-Number(b.dataset.order);
});
var fragment=document.createDocumentFragment();
rows.forEach(function(row){fragment.appendChild(row);});
body.appendChild(fragment);
}
function cancelScheduledFilter(){if(filterTimer){window.clearTimeout(filterTimer);filterTimer=0;}}
function applyControlFilters(){cancelScheduledFilter();currentPage=1;applyFilters();}
function scheduleFilters(){cancelScheduledFilter();currentPage=1;filterTimer=window.setTimeout(function(){filterTimer=0;applyFilters();},180);}
function reset(){cancelScheduledFilter();keyword.value='';cluster.value='';section.value='';status.value='';severity.value='';issuesOnly.checked=true;sortOrder.value='severity';currentPage=1;sortRows();applyFilters();}
keyword.addEventListener('input',scheduleFilters);
[cluster,section,status,severity,issuesOnly].forEach(function(control){control.addEventListener('change',applyControlFilters);});
sortOrder.addEventListener('change',function(){currentPage=1;sortRows();applyFilters();});
document.getElementById('resetFilters').addEventListener('click',reset);
var clear=document.getElementById('clearFilters');
if(clear){clear.addEventListener('click',reset);}
if(pagination){
previousPage.addEventListener('click',function(){if(currentPage>1){currentPage--;renderPage();}});
nextPage.addEventListener('click',function(){if(currentPage<Math.ceil(matchedRows.length/pageSize)){currentPage++;renderPage();}});
}
function fallbackCopy(text){
var area=document.createElement('textarea');area.value=text;area.setAttribute('readonly','');area.style.position='fixed';area.style.opacity='0';document.body.appendChild(area);area.select();var copied=false;try{copied=document.execCommand('copy');}catch(e){copied=false;}document.body.removeChild(area);return copied;
}
document.querySelectorAll('.copy-targets').forEach(function(button){button.addEventListener('click',function(){
var details=button.closest('.targets');
var text=Array.prototype.map.call(details.querySelectorAll('.target-list li'),function(item){return item.textContent;}).join('\n');
copyFeedback.textContent='';
function done(copied){
button.textContent=copied?'已复制':'复制失败';
copyFeedback.textContent=copied?'已复制当前检查项的已加载目标':'复制失败，请手动选择目标文本';
window.clearTimeout(feedbackTimer);
feedbackTimer=window.setTimeout(function(){copyFeedback.textContent='';},3000);
window.setTimeout(function(){button.textContent='复制已加载目标';},1600);
}
if(navigator.clipboard&&window.isSecureContext){navigator.clipboard.writeText(text).then(function(){done(true);},function(){done(fallbackCopy(text));});}else{done(fallbackCopy(text));}
});});
function collectPrintDetails(root){
if(root.tagName==='DETAILS'){printDetails.push({element:root,open:root.open});root.open=true;}
Array.prototype.forEach.call(root.querySelectorAll('details'),function(details){printDetails.push({element:details,open:details.open});details.open=true;});
}
function preparePrint(){
if(printDetails!==null){return;}
cancelScheduledFilter();
applyFilters();
printDetails=[];
matchedRows.forEach(function(row){row.hidden=false;collectPrintDetails(row);});
matchedResources.forEach(function(block){block.hidden=false;collectPrintDetails(block);});
}
function restorePrint(){
if(printDetails===null){return;}
printDetails.forEach(function(state){state.element.open=state.open;});
printDetails=null;
renderPage();
}
window.addEventListener('beforeprint',preparePrint);
window.addEventListener('afterprint',restorePrint);
document.getElementById('printReport').addEventListener('click',function(){window.print();});
sortRows();applyFilters();
})();
</script>
</body></html>`))

type excelReportStyles struct {
	title, header, body, success, warning, failure int
}

func renderInspectionExcel(document *service.ReportDocument) ([]byte, error) {
	f := excelize.NewFile()
	defer f.Close()
	styles := newExcelReportStyles(f)
	f.SetSheetName("Sheet1", "批次总览")
	writeExcelOverview(f, styles, document)
	writeExcelIssues(f, styles, document.Issues)
	writeExcelTargets(f, styles, document)
	if len(document.Clusters) > 0 {
		for _, sectionName := range document.Clusters[0].Sections {
			writeExcelSection(f, styles, document.Clusters, sectionName.Name)
		}
	}
	var output bytes.Buffer
	if err := f.Write(&output); err != nil {
		return nil, err
	}
	return output.Bytes(), nil
}

func newExcelReportStyles(f *excelize.File) excelReportStyles {
	base := excelize.Style{Alignment: &excelize.Alignment{Vertical: "top", WrapText: true}, Border: []excelize.Border{{Type: "left", Color: "#CBD5E1", Style: 1}, {Type: "right", Color: "#CBD5E1", Style: 1}, {Type: "top", Color: "#CBD5E1", Style: 1}, {Type: "bottom", Color: "#CBD5E1", Style: 1}}}
	title, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true, Size: 15, Color: "#FFFFFF"}, Fill: excelize.Fill{Type: "pattern", Color: []string{"#1E3A8A"}, Pattern: 1}, Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"}})
	header, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true, Color: "#FFFFFF"}, Fill: excelize.Fill{Type: "pattern", Color: []string{"#334155"}, Pattern: 1}, Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center", WrapText: true}, Border: base.Border})
	body, _ := f.NewStyle(&base)
	success, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Color: "#15803D"}, Alignment: base.Alignment, Border: base.Border})
	warning, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Color: "#A16207"}, Alignment: base.Alignment, Border: base.Border})
	failure, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Color: "#B91C1C"}, Alignment: base.Alignment, Border: base.Border})
	return excelReportStyles{title, header, body, success, warning, failure}
}

func writeExcelOverview(f *excelize.File, styles excelReportStyles, document *service.ReportDocument) {
	headers := []string{"巡检ID", "集群ID", "集群名称", "状态", "已导出", "原因", "评分", "耗时(秒)", "开始时间", "结束时间"}
	rows := make([][]string, 0, len(document.Entries))
	for _, entry := range document.Entries {
		rows = append(rows, []string{strconv.FormatUint(entry.InspectionID, 10), strconv.FormatUint(entry.ClusterID, 10), emptyReportText(entry.ClusterName), reportStatusLabel(entry.Status), strconv.FormatBool(entry.Exported), emptyReportText(entry.Reason), strconv.Itoa(entry.Score), strconv.Itoa(entry.Duration), reportTime(entry.StartTime), reportTime(entry.EndTime)})
	}
	summary := fmt.Sprintf("批次总览：成功 %d，未导出 %d；严重/重要/一般异常 %d/%d/%d", document.SuccessCount, document.FailureCount, document.SeverityStats.Critical, document.SeverityStats.Major, document.SeverityStats.Minor)
	writeExcelTable(f, styles, "批次总览", 1, summary, headers, rows, true)
	setExcelWidthsAndFreeze(f, "批次总览", len(headers), 3)
}

func writeExcelIssues(f *excelize.File, styles excelReportStyles, issues []service.ReportIssue) {
	headers := []string{"集群", "巡检ID", "分区", "类别", "检查项", "等级", "状态", "当前值", "期望值", "定位目标", "详情", "建议"}
	rows := make([][]string, 0, len(issues))
	for _, issue := range issues {
		rows = append(rows, []string{issue.ClusterName, strconv.FormatUint(issue.InspectionID, 10), issue.Section, issue.Category, issue.Name, reportSeverityLabel(issue.Severity), reportStatusLabel(issue.Status), issue.Value, issue.Expected, boundedExcelTargetSummary(issue.TargetTotal, issue.Targets), issue.Detail, issue.Suggestion})
	}
	_, _ = f.NewSheet("跨集群问题")
	writeExcelTable(f, styles, "跨集群问题", 1, "跨集群问题清单（评分：正常1、警告0.5、异常0；超长单元格将显式注明截断）", headers, rows, true)
	setExcelWidthsAndFreeze(f, "跨集群问题", len(headers), 3)
}

const excelTargetRepresentativeLimit = 3

func boundedExcelTargetSummary(total int, targets []model.CheckTarget) string {
	if total < len(targets) {
		total = len(targets)
	}
	if total == 0 {
		return "-"
	}
	summary := fmt.Sprintf("总数 %d，已加载 %d", total, len(targets))
	representativeCount := len(targets)
	if representativeCount > excelTargetRepresentativeLimit {
		representativeCount = excelTargetRepresentativeLimit
	}
	if representativeCount > 0 {
		representatives := make([]string, 0, representativeCount)
		for _, target := range targets[:representativeCount] {
			representatives = append(representatives, target.String())
		}
		summary += "；代表目标：" + strings.Join(representatives, "；")
	}
	if len(targets) > representativeCount {
		summary += "；其余已加载目标见“定位目标明细”"
	}
	return summary
}

func writeExcelTargets(f *excelize.File, styles excelReportStyles, document *service.ReportDocument) {
	headers := []string{"巡检ID", "集群", "分区", "类别", "检查项", "目标序号", "Kind", "Namespace", "Name", "Node", "Container", "Path"}
	items := document.Items
	if len(items) == 0 && len(document.Issues) > 0 {
		items = make([]service.ReportCheckItem, 0, len(document.Issues))
		for _, issue := range document.Issues {
			items = append(items, service.ReportCheckItem{InspectionID: issue.InspectionID, ClusterName: issue.ClusterName, Section: issue.Section, Category: issue.Category, Name: issue.Name, Targets: issue.Targets, TargetTotal: issue.TargetTotal})
		}
	}
	rows := make([][]string, 0)
	for _, item := range items {
		for index, target := range item.Targets {
			rows = append(rows, []string{strconv.FormatUint(item.InspectionID, 10), item.ClusterName, item.Section, item.Category, item.Name, strconv.Itoa(index + 1), target.Kind, target.Namespace, target.Name, target.Node, target.Container, target.Path})
		}
	}
	_, _ = f.NewSheet("定位目标明细")
	writeExcelTable(f, styles, "定位目标明细", 1, "仅列实际已加载目标；目标序号在单个检查项内从 1 开始，未加载目标不补造", headers, rows, true)
	setExcelWidthsAndFreeze(f, "定位目标明细", len(headers), 3)
}

func writeExcelSection(f *excelize.File, styles excelReportStyles, clusters []service.ClusterReport, sectionName string) {
	sheet := sectionName
	_, _ = f.NewSheet(sheet)
	itemHeaders := []string{"集群", "类别", "检查项", "等级", "状态", "当前值", "期望值", "定位目标", "详情", "建议"}
	itemRows := [][]string{}
	for _, cluster := range clusters {
		section := findReportSection(cluster, sectionName)
		for _, item := range section.Items {
			itemRows = append(itemRows, []string{cluster.ClusterName, item.Category, item.Name, reportSeverityLabel(item.Severity), reportStatusLabel(item.Status), item.Value, item.Expected, boundedExcelTargetSummary(item.TargetTotal, item.Targets), item.Detail, item.Suggestion})
		}
	}
	nextRow := writeExcelTable(f, styles, sheet, 1, sectionName+" - 检查项", itemHeaders, itemRows, true) + 2
	tableNames := []string{}
	seen := map[string]bool{}
	for _, cluster := range clusters {
		for _, table := range findReportSection(cluster, sectionName).Tables {
			if !seen[table.Name] {
				seen[table.Name] = true
				tableNames = append(tableNames, table.Name)
			}
		}
	}
	for _, tableName := range tableNames {
		var headers []string
		rows := [][]string{}
		for _, cluster := range clusters {
			for _, table := range findReportSection(cluster, sectionName).Tables {
				if table.Name != tableName {
					continue
				}
				if headers == nil {
					headers = append([]string{"集群"}, table.Headers...)
				}
				for _, row := range table.Rows {
					rows = append(rows, append([]string{cluster.ClusterName}, row...))
				}
			}
		}
		nextRow = writeExcelTable(f, styles, sheet, nextRow, tableName, headers, rows, false) + 2
	}
	setExcelWidthsAndFreeze(f, sheet, len(itemHeaders), 3)
}

func findReportSection(cluster service.ClusterReport, name string) service.ReportSection {
	for _, section := range cluster.Sections {
		if section.Name == name {
			return section
		}
	}
	return service.ReportSection{Name: name}
}

// writeExcelTable 返回最后一行行号。多集群明细始终把集群作为首列。
func writeExcelTable(f *excelize.File, styles excelReportStyles, sheet string, row int, title string, headers []string, rows [][]string, filter bool) int {
	if len(headers) == 0 {
		return row
	}
	lastColumn, _ := excelize.ColumnNumberToName(len(headers))
	f.MergeCell(sheet, cellName(1, row), cellName(len(headers), row))
	f.SetCellStr(sheet, cellName(1, row), safeExcelText(title))
	f.SetCellStyle(sheet, cellName(1, row), cellName(len(headers), row), styles.title)
	f.SetRowHeight(sheet, row, 26)
	headerRow := row + 2
	for column, header := range headers {
		cell := cellName(column+1, headerRow)
		f.SetCellStr(sheet, cell, safeExcelText(header))
		f.SetCellStyle(sheet, cell, cell, styles.header)
	}
	for rowIndex, values := range rows {
		for column := range headers {
			value := "-"
			if column < len(values) && values[column] != "" {
				value = values[column]
			}
			cell := cellName(column+1, headerRow+rowIndex+1)
			f.SetCellStr(sheet, cell, safeExcelText(value))
			style := styles.body
			switch value {
			case "正常":
				style = styles.success
			case "警告", "运行中", "等待执行":
				style = styles.warning
			case "异常":
				style = styles.failure
			}
			f.SetCellStyle(sheet, cell, cell, style)
		}
	}
	lastRow := headerRow
	if len(rows) > 0 {
		lastRow += len(rows)
		if filter {
			_ = f.AutoFilter(sheet, fmt.Sprintf("A%d:%s%d", headerRow, lastColumn, lastRow), nil)
		}
	} else {
		f.SetCellStr(sheet, "A"+strconv.Itoa(headerRow+1), "无数据")
		f.SetCellStyle(sheet, "A"+strconv.Itoa(headerRow+1), cellName(len(headers), headerRow+1), styles.body)
		lastRow++
	}
	return lastRow
}

func setExcelWidthsAndFreeze(f *excelize.File, sheet string, columns, freezeRows int) {
	widths := make([]int, columns)
	rows, _ := f.GetRows(sheet)
	for _, row := range rows {
		for column, value := range row {
			if column >= columns {
				continue
			}
			width := 0
			for _, line := range strings.Split(value, "\n") {
				if current := utf8.RuneCountInString(line); current > width {
					width = current
				}
			}
			if width > widths[column] {
				widths[column] = width
			}
		}
	}
	for column, width := range widths {
		width = width*2 + 2
		if width < 10 {
			width = 10
		}
		if width > 60 {
			width = 60
		}
		name, _ := excelize.ColumnNumberToName(column + 1)
		_ = f.SetColWidth(sheet, name, name, float64(width))
	}
	_ = f.SetPanes(sheet, &excelize.Panes{Freeze: true, YSplit: freezeRows, TopLeftCell: "A" + strconv.Itoa(freezeRows+1), ActivePane: "bottomLeft"})
}

func safeExcelText(value string) string {
	if value == "" || value == "-" {
		return "-"
	}
	first, _ := utf8.DecodeRuneInString(value)
	if first == '=' || first == '+' || first == '-' || first == '@' || first == '\t' || first == '\r' {
		value = "'" + value
	}
	const maxCellRunes = 32767
	truncationNote := "…【内容超过Excel单元格上限，已截断】"
	if utf8.RuneCountInString(value) > maxCellRunes {
		runes := []rune(value)
		noteRunes := []rune(truncationNote)
		value = string(runes[:maxCellRunes-len(noteRunes)]) + truncationNote
	}
	return value
}

func cellName(column, row int) string {
	name, _ := excelize.CoordinatesToCellName(column, row)
	return name
}

func emptyReportText(value string) string {
	if strings.TrimSpace(value) == "" {
		return "-"
	}
	return value
}
