import{d as P,o as fe,m as u,aJ as ge,q as h,c as w,a as i,b as a,w as n,g as c,a3 as _e,W as be,v as ve,L as J,M as A,b9 as he,e as y,aR as ye,K as $e,t as m,aI as Te,y as j,a5 as Fe,aL as ke,aM as we,A as Ce,r as f,bX as s,i as Ve,j as H,E as C,aQ as Se,_ as xe}from"./index-Dj1FyXuD.js";import{a1 as Oe,a3 as z,a4 as Re,a5 as Me}from"./monitor-datasource-DtfBB5QN.js";import"./vendor-xterm-FlpVGzzu.js";const Ne={class:"notice-template-page"},Le={class:"page-head"},Qe={class:"page-title-group"},De={class:"page-title-icon"},Ue={class:"head-actions"},Je={class:"template-layout"},Ae={class:"type-rail"},Be=["onClick"],Ee={class:"table-panel"},Ze={class:"name-cell"},We={class:"type-chip"},qe={class:"table-actions"},Pe={class:"drawer-section"},je={class:"form-grid"},He={class:"form-grid"},ze={class:"drawer-section"},Ke={class:"template-editor-grid"},Ie=P({__name:"NoticeTemplates",setup(Xe){const K={background:"#fafbfc",color:"#606266",fontWeight:"600"},x=f(!1),O=f(!1),g=f(!1),V=f("新建通知模板"),R=f(""),_=f(""),M=f([]),N=f(),$=[{label:"飞书",value:"FeiShu",logo:"feishu"},{label:"邮件",value:"Email",logo:"email"},{label:"钉钉",value:"DingDing",logo:"dingtalk"},{label:"企业微信",value:"WeChat",logo:"wecom"},{label:"Webhook",value:"WebHook",logo:"webhook"}],B=P({name:"PlatformLogo",props:{type:{type:String,required:!0},logo:{type:String,default:""},mini:{type:Boolean,default:!1}},setup(t){const e={viewBox:"0 0 48 48","aria-hidden":"true"};return()=>{const r=t.type,d=t.logo||W(r),T=r==="FeiShu"?[s("path",{fill:"#2262ff",d:"M10 29.4 22.6 36.6c2.9 1.7 6.6 1.2 9-1.2l8.9-8.9c1.1-1.1.1-3-1.4-2.7l-12.8 2.4c-1.5.3-3.1-.1-4.3-1.1L11.7 16.4c-1.2-1-3 .1-2.7 1.7l1 5.5c.4 2.4 1.8 4.5 4 5.8Z"}),s("path",{fill:"#0cc7a3",d:"M17.7 11.1 29.5 25l9.4-1.8c1.8-.3 2.6-2.5 1.3-3.8L29.9 9.4c-2.8-2.7-7-3.2-10.3-1.2l-1.4.8c-.8.5-1 1.4-.5 2.1Z"}),s("path",{fill:"#7c5cff",d:"M10 17.2 22 26.8c1.2 1 2.8 1.4 4.3 1.1l3.2-.6-12-14.1c-.6-.7-1.6-.9-2.4-.4L10.7 15c-.9.5-1 1.6-.7 2.2Z"})]:r==="Email"?[s("rect",{x:"7",y:"11",width:"34",height:"26",rx:"7",fill:"#2f80ed"}),s("path",{fill:"#fff",d:"M11.6 17.7c.5-.7 1.5-.9 2.2-.4L24 24.5l10.2-7.2c.7-.5 1.7-.3 2.2.4.5.7.3 1.7-.4 2.2l-11.1 7.8c-.5.4-1.2.4-1.8 0L12 19.9c-.7-.5-.9-1.5-.4-2.2Z"})]:r==="DingDing"?[s("path",{fill:"#38a3ff",d:"M35.8 7.8c1.3.6 1.7 2.3.8 3.4l-16.8 22c-.9 1.1-2.7.8-3.1-.6l-2-6.8-6.4-2.5c-1.3-.5-1.4-2.3-.2-3L35.8 7.8Z"}),s("path",{fill:"#64c4ff",d:"m19.9 33.3 3.6 7.4c.6 1.2 2.3 1.2 2.8.1l10.1-22.1-16.5 14.6Z"})]:r==="WeChat"?[s("path",{fill:"#12b76a",d:"M22.3 13.2c-8 0-14.4 5.1-14.4 11.4 0 3.4 1.9 6.5 4.8 8.5l-1 4.2 5-2.3c1.7.6 3.6 1 5.6 1 8 0 14.4-5.1 14.4-11.4s-6.4-11.4-14.4-11.4Z"}),s("path",{fill:"#2f80ed",d:"M31 20.9c5.8 0 10.5 3.8 10.5 8.4 0 2.5-1.4 4.8-3.6 6.3l.7 3.1-3.7-1.7c-1.2.5-2.6.7-4 .7-5.8 0-10.5-3.8-10.5-8.4s4.8-8.4 10.6-8.4Z"}),s("circle",{cx:"17.4",cy:"23.3",r:"1.8",fill:"#fff"}),s("circle",{cx:"26",cy:"23.3",r:"1.8",fill:"#fff"})]:[s("path",{fill:"#4bb8f3",d:"M18.6 9.5h10.8l1.1 5.2c1 .4 1.9.9 2.8 1.6l5.1-1.7 5.4 9.4-4 3.5c.1.6.2 1.2.2 1.8s-.1 1.2-.2 1.8l4 3.5-5.4 9.4-5.1-1.7c-.9.7-1.8 1.2-2.8 1.6l-1.1 5.2H18.6l-1.1-5.2c-1-.4-1.9-.9-2.8-1.6l-5.1 1.7-5.4-9.4 4-3.5c-.1-.6-.2-1.2-.2-1.8s.1-1.2.2-1.8l-4-3.5 5.4-9.4 5.1 1.7c.9-.7 1.8-1.2 2.8-1.6l1.1-5.2Z"}),s("circle",{cx:"24",cy:"29.3",r:"7.1",fill:"#fff"}),s("circle",{cx:"24",cy:"29.3",r:"3.3",fill:"#4bb8f3"})];return s("span",{class:["platform-logo",`logo-${d}`,{mini:t.mini}]},[s("svg",e,T)])}}}),L={FeiShu:{enableFeiShuJsonCard:!0,firing:`{
  "schema": "2.0",
  "config": {
    "width_mode": "fill",
    "enable_forward": true
  },
  "header": {
    "template": "red",
    "title": {
      "tag": "plain_text",
      "content": "【告警中】- QuantumOps 业务系统 🔥"
    }
  },
  "body": {
    "elements": [
	      { "tag": "markdown", "content": "**🤖 告警类型:** \${rule_name}\\n**🫧 告警指纹:** \${fingerprint}\\n**📌 告警等级:** \${severity}\\n**🖥 告警主机:** \${labels.instance}\\n**🕘 开始时间:** {{ .FirstTriggerTime | formatTime }}\\n**👤 值班人员:** \${duty_user_feishu_at}\\n**📝 告警事件:** \${annotations}\\n\${matched_logs_block}\\n[查看事件](\${event_url})" },
      { "tag": "hr" },
      { "tag": "markdown", "content": "🧑‍💻 QuantumOps - 运维团队" }
    ]
  }
}`,recover:`{
  "schema": "2.0",
  "config": {
    "width_mode": "fill",
    "enable_forward": true
  },
  "header": {
    "template": "green",
    "title": {
      "tag": "plain_text",
      "content": "【已恢复】- QuantumOps 业务系统 ✨"
    }
  },
  "body": {
    "elements": [
	      { "tag": "markdown", "content": "**🤖 告警类型:** \${rule_name}\\n**🫧 告警指纹:** \${fingerprint}\\n**📌 告警等级:** \${severity}\\n**🖥 告警主机:** \${labels.instance}\\n**🕘 开始时间:** {{ .FirstTriggerTime | formatTime }}\\n**🕘 恢复时间:** {{ .RecoverTime | formatTime }}\\n**👤 值班人员:** \${duty_user_feishu_at}\\n**📝 告警事件:** \${annotations}\\n\${matched_logs_block}\\n[查看事件](\${event_url})" },
      { "tag": "hr" },
      { "tag": "markdown", "content": "🧑‍💻 QuantumOps - 运维团队" }
    ]
  }
}`},DingDing:{firing:`### 🔥 QuantumOps 告警中

> **\${rule_name}**
> 等级：**\${severity}**  ｜ 当前值：**\${value}**
> 实例：\${labels.instance}

**基础信息**

- 开始时间：{{ .FirstTriggerTime | formatTime }}
- 值班人员：\${duty_user}
- 通知对象：\${duty_user_dingtalk_at}
- 事件指纹：\${fingerprint}

**告警详情**

> \${annotations}

\${matched_logs_block}

[🔎 查看事件](\${event_url})

---
QuantumOpsQuantumOps 监控中心`,recover:`### ✅ QuantumOps 已恢复

> **\${rule_name}**
> 等级：**\${severity}**
> 实例：\${labels.instance}

**恢复信息**

- 开始时间：{{ .FirstTriggerTime | formatTime }}
- 恢复时间：{{ .RecoverTime | formatTime }}
- 值班人员：\${duty_user}
- 通知对象：\${duty_user_dingtalk_at}
- 事件指纹：\${fingerprint}

**恢复详情**

> \${annotations}

\${matched_logs_block}

[🔎 查看事件](\${event_url})

---
QuantumOps 监控中心`},WeChat:{firing:`## 🔥 QuantumOps 告警中
> 规则：\${rule_name}
> 指纹：\${fingerprint}
> 等级：<font color="warning">\${severity}</font>
> 实例：\${labels.instance}
> 当前值：{{value}}
> 开始时间：{{ .FirstTriggerTime | formatTime }}
> 值班人员：\${duty_user}
> 事件说明：\${annotations}

\${matched_logs_block}

[查看事件](\${event_url})`,recover:`## ✅ QuantumOps 已恢复
> 规则：\${rule_name}
> 指纹：\${fingerprint}
> 等级：<font color="info">\${severity}</font>
> 实例：\${labels.instance}
> 开始时间：{{ .FirstTriggerTime | formatTime }}
> 恢复时间：{{ .RecoverTime | formatTime }}
> 值班人员：\${duty_user}
> 事件说明：\${annotations}

\${matched_logs_block}

[查看事件](\${event_url})`},Email:{firing:`<div style="font-family:Arial,'PingFang SC',sans-serif;color:#111827;line-height:1.7">
  <h2 style="margin:0 0 12px;color:#dc2626">QuantumOps 告警中</h2>
  <p><b>规则：</b>\${rule_name}</p>
  <p><b>指纹：</b>\${fingerprint}</p>
  <p><b>等级：</b>\${severity}</p>
  <p><b>实例：</b>\${labels.instance}</p>
  <p><b>当前值：</b>{{value}}</p>
  <p><b>开始时间：</b>{{ .FirstTriggerTime | formatTime }}</p>
  <p><b>值班人员：</b>\${duty_user}</p>
  <p><b>事件说明：</b>\${annotations}</p>
  <p><b>命中日志：</b></p>
  <pre style="padding:12px;background:#f8fafc;border:1px solid #e5e7eb;border-radius:6px;white-space:pre-wrap">\${matched_logs}</pre>
  <p><a href="\${event_url}" style="color:#2563eb">查看事件</a></p>
  <hr/>
  <p style="color:#667085">QuantumOps 运维平台</p>
</div>`,recover:`<div style="font-family:Arial,'PingFang SC',sans-serif;color:#111827;line-height:1.7">
  <h2 style="margin:0 0 12px;color:#16a34a">QuantumOps 已恢复</h2>
  <p><b>规则：</b>\${rule_name}</p>
  <p><b>指纹：</b>\${fingerprint}</p>
  <p><b>等级：</b>\${severity}</p>
  <p><b>实例：</b>\${labels.instance}</p>
  <p><b>开始时间：</b>{{ .FirstTriggerTime | formatTime }}</p>
  <p><b>恢复时间：</b>{{ .RecoverTime | formatTime }}</p>
  <p><b>值班人员：</b>\${duty_user}</p>
  <p><b>事件说明：</b>\${annotations}</p>
  <p><b>命中日志：</b></p>
  <pre style="padding:12px;background:#f8fafc;border:1px solid #e5e7eb;border-radius:6px;white-space:pre-wrap">\${matched_logs}</pre>
  <p><a href="\${event_url}" style="color:#2563eb">查看事件</a></p>
  <hr/>
  <p style="color:#667085">QuantumOps 运维平台</p>
</div>`},WebHook:{firing:'{"status":"firing","platform":"QuantumOps","ruleName":"${rule_name}","fingerprint":"${fingerprint}","severity":"${severity}","instance":"${labels.instance}","value":"{{value}}","startedAt":"{{ .FirstTriggerTime | formatTime }}","dutyUser":"${duty_user}","annotations":"${annotations}","matchedLogs":"${matched_logs}","matchedLogCount":"${matched_log_count}","eventUrl":"${event_url}"}',recover:'{"status":"recovered","platform":"QuantumOps","ruleName":"${rule_name}","fingerprint":"${fingerprint}","severity":"${severity}","instance":"${labels.instance}","startedAt":"{{ .FirstTriggerTime | formatTime }}","recoveredAt":"{{ .RecoverTime | formatTime }}","dutyUser":"${duty_user}","annotations":"${annotations}","matchedLogs":"${matched_logs}","matchedLogCount":"${matched_log_count}","eventUrl":"${event_url}"}'}},S=t=>t&&Object.prototype.hasOwnProperty.call(L,t)?L[t]:L.FeiShu,o=Ve({name:"",noticeType:"FeiShu",description:"",template:"",templateFiring:"",templateRecover:"",enableFeiShuJsonCard:!1,enabled:!0}),I={name:[{required:!0,message:"请输入模板名称",trigger:"blur"}],noticeType:[{required:!0,message:"请选择通知类型",trigger:"change"}],templateFiring:[{required:!0,message:"请输入触发模板",trigger:"blur"}],templateRecover:[{required:!0,message:"请输入恢复模板",trigger:"blur"}]},X=H(()=>$.map(t=>({...t,count:M.value.filter(e=>e.noticeType===t.value).length}))),Y=H(()=>{const t=R.value.trim().toLowerCase();return M.value.filter(e=>{const r=G(e.noticeType),d=!_.value||e.noticeType===_.value,T=!t||e.name.toLowerCase().includes(t)||(e.description||"").toLowerCase().includes(t);return r&&d&&T})}),G=t=>$.some(e=>e.value===t),k=async()=>{x.value=!0;try{M.value=await Oe()||[]}finally{x.value=!1}},ee=t=>{_.value=_.value===t?"":t},te=()=>{Q(),E(o.noticeType),V.value="新建通知模板",g.value=!0},le=t=>{Q();const e=S(t.noticeType);Object.assign(o,{...t,template:"",templateFiring:t.templateFiring||t.template||e.firing,templateRecover:t.templateRecover||t.template||e.recover}),o.enabled=t.enabled??!0,o.enableFeiShuJsonCard=t.enableFeiShuJsonCard??e.enableFeiShuJsonCard??!1,V.value="编辑通知模板",g.value=!0},ae=t=>{Q();const e=S(t.noticeType);Object.assign(o,{...t,id:void 0,name:`${t.name}-复制`,template:"",templateFiring:t.templateFiring||t.template||e.firing,templateRecover:t.templateRecover||t.template||e.recover,enabled:!0}),V.value="复制通知模板",g.value=!0},ne=async t=>{if(t.id)try{await z(t.id,Z(t)),C.success("状态已更新")}catch{t.enabled=!t.enabled}},oe=async t=>{t.id&&(await Se.confirm(`确定删除通知模板「${t.name}」吗？`,"删除确认",{type:"warning",confirmButtonText:"删除",cancelButtonText:"取消"}),await Re(t.id),C.success("删除成功"),await k())},ie=async()=>{var e;if(await((e=N.value)==null?void 0:e.validate()),!String(o.templateFiring||"").trim()||!String(o.templateRecover||"").trim()){C.warning("请填写触发模板和恢复模板");return}const t=Z(o);O.value=!0;try{o.id?(await z(o.id,t),C.success("更新成功")):(await Me(t),C.success("创建成功")),g.value=!1,await k()}finally{O.value=!1}},Q=()=>{var t;Object.assign(o,{id:void 0,name:"",noticeType:"FeiShu",description:"",template:"",templateFiring:"",templateRecover:"",enableFeiShuJsonCard:!0,enabled:!0}),(t=N.value)==null||t.clearValidate()},re=t=>{E(t)},E=t=>{const e=S(t);o.template="",o.templateFiring=e.firing,o.templateRecover=e.recover,o.enableFeiShuJsonCard=e.enableFeiShuJsonCard??!1},Z=t=>{const e=S(t.noticeType);return{...t,template:"",templateFiring:String(t.templateFiring||t.template||e.firing).trim(),templateRecover:String(t.templateRecover||t.template||e.recover).trim(),enableFeiShuJsonCard:t.noticeType==="FeiShu"?t.enableFeiShuJsonCard??e.enableFeiShuJsonCard??!0:!1}},se=t=>{var e;return((e=$.find(r=>r.value===t))==null?void 0:e.label)||t||"-"},W=t=>{var e;return((e=$.find(r=>r.value===t))==null?void 0:e.logo)||"webhook"},ue=t=>{if(!t)return"-";const e=new Date(t);if(Number.isNaN(e.getTime()))return"-";const r=d=>String(d).padStart(2,"0");return`${e.getFullYear()}-${r(e.getMonth()+1)}-${r(e.getDate())} ${r(e.getHours())}:${r(e.getMinutes())}:${r(e.getSeconds())}`};return fe(k),(t,e)=>{const r=u("el-icon"),d=u("el-input"),T=u("el-option"),q=u("el-select"),b=u("el-button"),p=u("el-table-column"),D=u("el-switch"),U=u("el-tooltip"),de=u("el-table"),v=u("el-form-item"),ce=u("el-form"),pe=u("el-drawer"),me=ge("loading");return h(),w("div",Ne,[i("div",Le,[i("div",Qe,[i("div",De,[a(r,null,{default:n(()=>[a(c(_e))]),_:1})]),e[11]||(e[11]=i("div",null,[i("h2",null,"通知模板"),i("p",null,"按通知类型维护触发模板和恢复模板")],-1))]),i("div",Ue,[a(d,{modelValue:R.value,"onUpdate:modelValue":e[0]||(e[0]=l=>R.value=l),placeholder:"搜索模板名称或描述",clearable:"",class:"head-search",onKeyup:ve(k,["enter"])},{prefix:n(()=>[a(r,null,{default:n(()=>[a(c(be))]),_:1})]),_:1},8,["modelValue"]),a(q,{modelValue:_.value,"onUpdate:modelValue":e[1]||(e[1]=l=>_.value=l),clearable:"",placeholder:"通知类型",class:"type-filter"},{default:n(()=>[(h(),w(J,null,A($,l=>a(T,{key:l.value,label:l.label,value:l.value},null,8,["label","value"])),64))]),_:1},8,["modelValue"]),a(b,{onClick:k},{default:n(()=>[a(r,null,{default:n(()=>[a(c(he))]),_:1}),e[12]||(e[12]=y(" 刷新 ",-1))]),_:1}),a(b,{type:"primary",onClick:te},{default:n(()=>[a(r,null,{default:n(()=>[a(c(ye))]),_:1}),e[13]||(e[13]=y(" 新建模板 ",-1))]),_:1})])]),i("div",Je,[i("aside",Ae,[(h(!0),w(J,null,A(X.value,l=>(h(),w("button",{key:l.value,type:"button",class:$e(["type-item",{active:_.value===l.value}]),onClick:F=>ee(l.value)},[a(c(B),{type:l.value,logo:l.logo},null,8,["type","logo"]),i("span",null,[i("strong",null,m(l.label),1),i("em",null,m(l.count)+" 个模板",1)])],10,Be))),128))]),i("main",Ee,[Te((h(),j(de,{data:Y.value,class:"dense-table","header-cell-style":K},{default:n(()=>[a(p,{label:"模板名称","min-width":"220","show-overflow-tooltip":""},{default:n(({row:l})=>[i("div",Ze,[i("strong",null,m(l.name),1),i("span",null,"ID "+m(l.id),1)])]),_:1}),a(p,{label:"类型",width:"132"},{default:n(({row:l})=>[i("span",We,[a(c(B),{type:l.noticeType,logo:W(l.noticeType),mini:""},null,8,["type","logo"]),i("span",null,m(se(l.noticeType)),1)])]),_:1}),a(p,{label:"描述",prop:"description","min-width":"180","show-overflow-tooltip":""}),a(p,{label:"触发模板","min-width":"260","show-overflow-tooltip":""},{default:n(({row:l})=>[y(m(l.templateFiring||"-"),1)]),_:1}),a(p,{label:"恢复模板","min-width":"220","show-overflow-tooltip":""},{default:n(({row:l})=>[y(m(l.templateRecover||"-"),1)]),_:1}),a(p,{label:"状态",width:"92",align:"center"},{default:n(({row:l})=>[a(D,{modelValue:l.enabled,"onUpdate:modelValue":F=>l.enabled=F,onChange:F=>ne(l)},null,8,["modelValue","onUpdate:modelValue","onChange"])]),_:1}),a(p,{label:"更新时间",width:"170"},{default:n(({row:l})=>[y(m(ue(l.updatedAt)),1)]),_:1}),a(p,{label:"操作",width:"118",fixed:"right",align:"center"},{default:n(({row:l})=>[i("div",qe,[a(U,{content:"复制",placement:"top"},{default:n(()=>[a(b,{link:"",class:"icon-btn",onClick:F=>ae(l)},{default:n(()=>[a(r,null,{default:n(()=>[a(c(Fe))]),_:1})]),_:1},8,["onClick"])]),_:2},1024),a(U,{content:"编辑",placement:"top"},{default:n(()=>[a(b,{link:"",class:"icon-btn",onClick:F=>le(l)},{default:n(()=>[a(r,null,{default:n(()=>[a(c(ke))]),_:1})]),_:1},8,["onClick"])]),_:2},1024),a(U,{content:"删除",placement:"top"},{default:n(()=>[a(b,{link:"",class:"icon-btn danger",onClick:F=>oe(l)},{default:n(()=>[a(r,null,{default:n(()=>[a(c(we))]),_:1})]),_:1},8,["onClick"])]),_:2},1024)])]),_:1})]),_:1},8,["data"])),[[me,x.value]])])]),a(pe,{modelValue:g.value,"onUpdate:modelValue":e[10]||(e[10]=l=>g.value=l),title:V.value,size:"960px",class:"monitor-drawer","close-on-click-modal":!1},{footer:n(()=>[a(b,{onClick:e[9]||(e[9]=l=>g.value=!1)},{default:n(()=>[...e[15]||(e[15]=[y("取消",-1)])]),_:1}),a(b,{type:"primary",loading:O.value,onClick:ie},{default:n(()=>[...e[16]||(e[16]=[y("保存",-1)])]),_:1},8,["loading"])]),default:n(()=>[a(ce,{ref_key:"formRef",ref:N,model:o,rules:I,"label-width":"104px"},{default:n(()=>[i("div",Pe,[i("div",je,[a(v,{label:"模板名称",prop:"name"},{default:n(()=>[a(d,{modelValue:o.name,"onUpdate:modelValue":e[2]||(e[2]=l=>o.name=l),placeholder:"例如：飞书生产告警模板"},null,8,["modelValue"])]),_:1}),a(v,{label:"通知类型",prop:"noticeType"},{default:n(()=>[a(q,{modelValue:o.noticeType,"onUpdate:modelValue":e[3]||(e[3]=l=>o.noticeType=l),style:{width:"100%"},disabled:!!o.id,onChange:re},{default:n(()=>[(h(),w(J,null,A($,l=>a(T,{key:l.value,label:l.label,value:l.value},null,8,["label","value"])),64))]),_:1},8,["modelValue","disabled"])]),_:1})]),a(v,{label:"描述"},{default:n(()=>[a(d,{modelValue:o.description,"onUpdate:modelValue":e[4]||(e[4]=l=>o.description=l),placeholder:"模板用途、适用团队或渠道"},null,8,["modelValue"])]),_:1}),i("div",He,[a(v,{label:"启用"},{default:n(()=>[a(D,{modelValue:o.enabled,"onUpdate:modelValue":e[5]||(e[5]=l=>o.enabled=l)},null,8,["modelValue"])]),_:1}),o.noticeType==="FeiShu"?(h(),j(v,{key:0,label:"飞书卡片"},{default:n(()=>[a(D,{modelValue:o.enableFeiShuJsonCard,"onUpdate:modelValue":e[6]||(e[6]=l=>o.enableFeiShuJsonCard=l)},null,8,["modelValue"])]),_:1})):Ce("",!0)])]),i("div",ze,[e[14]||(e[14]=i("div",{class:"section-title"},[i("span",null,"模板内容"),i("em",null,"支持 ${rule_name}、${severity}、${labels.instance}、${matched_logs}、${event_url} 等变量")],-1)),i("div",Ke,[a(v,{label:"触发模板",prop:"templateFiring",class:"template-editor-card"},{default:n(()=>[a(d,{modelValue:o.templateFiring,"onUpdate:modelValue":e[7]||(e[7]=l=>o.templateFiring=l),type:"textarea",rows:18,placeholder:"告警触发时使用",resize:"none"},null,8,["modelValue"])]),_:1}),a(v,{label:"恢复模板",prop:"templateRecover",class:"template-editor-card"},{default:n(()=>[a(d,{modelValue:o.templateRecover,"onUpdate:modelValue":e[8]||(e[8]=l=>o.templateRecover=l),type:"textarea",rows:18,placeholder:"告警恢复时使用",resize:"none"},null,8,["modelValue"])]),_:1})])])]),_:1},8,["model"])]),_:1},8,["modelValue","title"])])}}}),tt=xe(Ie,[["__scopeId","data-v-71fcdca6"]]);export{tt as default};
