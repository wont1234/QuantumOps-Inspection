# 中间件数量统计 · 多 Master 版 1.1.0

## 更新现有脚本

1. 在脚本库找到“中间件数量统计”，先备份原文和参数。编辑原记录，完整替换成 middleware_count.py，保留原记录 ID，检查已绑定的定时任务。仅上传新的 .py 可能会新增另一条记录。
2. 增加一个可选参数，参数名 `master_file`，标签“Master 清单”，类型选文件，默认值留空。建议脚本超时 600 秒，单请求 timeout 默认 20 秒。保存并确认已发布。已有 ssh_hosts 等参数可保留。若只希望改脚本正文，可直接把平台机上的 CSV 绝对路径填到原 ssh_hosts。定时任务建议引用长期保存的 CSV 路径。
3. 用 Excel 编辑 masters.csv，替换全部示例行，另存为 CSV UTF-8。执行时上传，或通过 ssh_hosts 填写文件路径。清单优先于 ssh_hosts 和本地 kubeconfig。原 ssh_hosts 直接填写 user@host:port 的格式也可继续使用。
4. 查看执行记录中的 middleware_summary.csv（去重汇总）、middleware_count.csv（类型、实例清单和 CRD 来源）和 middleware_masters.csv（各入口是否计入、跳转地址和失败原因）。不要把含有内部资产信息的报表公开分享。

## 清单与认证

- 一行一个 Master。集群列仅用于展示，Master 填地址，端口默认 22，账号默认使用 ssh_user 或 root。建议一个集群填一台，填多台可作为备用。同名 context 会按 UID 分开，不同名称但同一 UID 只计一次。
- 直连时部署机四列全部留空。需跳转时填写部署机地址，部署机端口默认 22，账号默认 root。使用 OpenSSH -W 转发，部署机应允许到目标 SSH 端口的 TCP 转发。无需在部署机上安装 kubectl。
- 两列私钥路径均指运行脚本的 Linux 平台机上的绝对路径，不能含空格。文件应由平台执行账号持有并限制读取权限，如 0600。缺省时 Master 可沿用原 ssh_key_path 或默认 SSH 身份，部署机使用默认 SSH 身份。可通过平台执行账号的 SSH 配置和 agent 管理不同身份。部署机须支持非交互密钥登录。若使用原 ssh_password 参数，它仅作为未指定密钥的目标 Master 的公共密码。不要在清单中放密码或私钥正文，平台可能留存上传文件和脚本参数。
- 新版严格校验主机密钥。由平台实际执行账号通过可信渠道核对并预置各 Master 和部署机的 known_hosts，非 22 端口使用 [主机]:端口。不要关闭指纹校验。与原版不同，未预置信任的主机会失败。
- 默认模板只填 SSH 信息，脚本参数 ssh_kubeconfig 和 remote_kubeconfig 留空。无需上传 admin.conf。脚本直接在 Master 上使用非交互 SSH 会话中 kubectl 的默认配置，统计全部 context。可按需在 CSV 末尾追加 kubeconfig 和 context 列，分别指定远端配置路径和单个上下文。平台需 Python 3.7+ 和 OpenSSH，目标需 kubectl，远端账号须能读取 kube-system 命名空间和目标 CR 列表。建议单独使用只读账号。脚本不修改集群，不查询 Secret。
- 命名空间范围可用 namespaces 参数指定，多个用逗号分隔。未安装的 CRD 不计。保留原脚本的十类 CR 口径，按类型和命名空间/资源名统计，不按 Pod 数量。RocketMQ 没有实例级资源时沿用组件级估算，查看明细中的“组件级CR”。不包括 Kingbase。

## 异常处理

无法获取 kube-system UID 的入口不计入，避免重算。一个入口出现部分权限错误时尝试同 UID 的其他入口，只采用缺失类型最少的一份。未识别入口或最终仍有查询失败时返回码 2，平台可能显示失败，仍可下载报表。汇总的星号表示该类型不完整，不能把 0* 当作确定为零。返回码 1 代表配置或运行错误。首次运行建议选一台直连和一台跳转，再加同集群备用入口验证去重。
