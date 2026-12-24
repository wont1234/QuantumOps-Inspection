# Stratos 企微告警中转 · Windows v2.3.28

## 已配对用户升级

群聊功能需先将 Linux 平台从 v2.3.27 升级到 v2.3.28，再替换 Windows 程序。旧中转可继续收个人消息。保留原服务账号、令牌和 relay.dat。无需重置令牌或重新进行个人配对。服务端程序目录应仅允许管理员修改。请在原绑定账号下执行离线检查，确认个人绑定为 true。示例使用无空格的本机目录，需按实际位置调整。

```powershell
C:\OpsHubRelay\v2328\opshub-alert-relay.exe --check --config-dir "$env:APPDATA\OpsHubAlertRelay"
```

先退出原前台实例，停止旧服务。管理员 PowerShell 中核实服务账号与绑定账号一致，按实际账号修改下方 USER。服务配置也可省略 --config-dir，自动使用服务账号的漫游配置目录。

```powershell
Stop-Service OpsHubAlertRelay -ErrorAction Stop
sc.exe config OpsHubAlertRelay binPath= "C:\OpsHubRelay\v2328\opshub-alert-relay.exe --config-dir C:\Users\USER\AppData\Roaming\OpsHubAlertRelay"
Start-Service OpsHubAlertRelay
Start-Sleep -Seconds 8
Get-CimInstance Win32_Service -Filter "Name='OpsHubAlertRelay'" | Format-List State,StartName,ExitCode,ServiceSpecificExitCode,ProcessId
Get-Content "$env:APPDATA\OpsHubAlertRelay\relay.log" -Encoding UTF8 -Tail 12
```

Running 表示本地初始化完成。确认新认证日志和平台心跳后，再执行 `sc.exe config OpsHubAlertRelay start= delayed-auto`。回退前先在新版平台解绑群聊并确认恢复仅个人模式。停止服务后将 binPath 恢复为原 EXE 路径及原 --config-dir 参数。回退无需重置令牌。

| ServiceSpecificExitCode | 检查内容 |
|---|---|
| 101 | 配置目录不存在或不可访问 |
| 102 | 已有实例或互斥锁权限异常 |
| 103 | relay.dat 缺失或读取失败 |
| 104 | DPAPI 解密失败，检查绑定账号与用户配置文件 |
| 105 | 配置内容损坏或不完整 |
| 106 | 尚未完成个人绑定 |
| 107 | 日志文件写入失败 |
| 108 | 其他启动错误 |

## 添加一个运维群

1. 先完成个人绑定及个人 test。管理员进入「监控中心 → 通知对象 → 企微告警中转」，确认代理在线。此次升级无需重建服务。保留原有延迟自启与故障恢复设置。
2. 将同一个机器人加入目标群。点击「生成群配对码」。由已绑定的本人在群内通过 @ 菜单选中机器人，空一格后发送页面显示的 `绑定告警 配对码`。配对码仅用一次，10 分钟有效。不要发送个人配对码、代理令牌、Bot Secret。
3. 等页面显示已绑定，点击「群聊发送 test」。确认目标群实际收到 test 后再选择「个人和群聊」，配置群聊来源和 PVC 等级，开启正式推送并保存。仅群聊模式会停止个人正式推送。修改前确认群成员有权接收内网信息。
4. 群与个人独立确认、合并、重试和恢复。群紧急最多每 30 秒一批，其余正式消息最多每分钟一批。已交付代理的消息可能在停用后到达。切换群时先解绑，再配对新群。解绑会取消群待发消息并恢复仅个人模式，保留正式推送总开关。
5. 群内未收到 test 时检查个人账号是否与配对者一致、机器人是否仍在目标群并可接收 @ 消息、代理版本和投递记录。不要同时运行新旧两个程序。

## 全新安装

Linux ARM64 保留采集和告警队列。常开的 Windows x64 主动访问 OpsHub 和企业微信，Windows 无需开放入站端口，无需 Git、Python 或 Go。仅使用一台中转机，勿同时运行其他连接此机器人的程序。

## 1. 升级平台

在服务器上确认当前版本为原版 v2.3.27，备份数据库并确保平台账号有建表、加列权限。将差分包放在 /tmp，使用 root 执行以下命令。

```bash
cd /tmp &&
mkdir -p opshub-2328 && cd opshub-2328 &&
tar -xzf ../opshub-delta-arm64-2.3.27-2.3.28.tar.gz &&
bash delta/update.sh check && bash delta/update.sh &&
systemctl is-active opshub
```

校验失败请停止，保留输出。保存升级脚本打印的回滚命令和备份目录。回滚前先解绑群聊并停止 Windows 服务。文件回滚会保留新增的配置、事件和投递记录表。

## 2. 配对与测试

1. Ctrl + F5 刷新。管理员打开「通知对象 → 企微告警中转」，选择「生成令牌」。令牌只显示一次，建议通过可信 HTTPS 管理页面获取。请勿把截图、令牌或 Secret 发到聊天、工单或命令行。
2. 在能同时访问平台和企业微信的 Windows 电脑上解压 ZIP。程序未签名，若安全软件限制运行，请由安全管理员审核。保持 Windows 与 Linux 时间同步，偏差须小于 90 秒。
3. 普通用户双击 opshub-alert-relay.exe，输入平台根地址（含 http:// 或 https:// 和端口，不含登录路径）、代理令牌、智能机器人 Bot ID、Secret。两项密钥输入时不回显。不要填群机器人的 Webhook。代理与平台的交换报文加密，机器人 Secret 仅在 Windows 配置并用于企业微信认证。
4. 看到「企业微信长连接认证成功」后，将控制台的 bind- 配对码原样单聊发给机器人。自程序启动起 10 分钟内有效，过期请重启。不要发到群里。绑定后不再处理其他人的配对消息。
5. 看到「已绑定个人单聊」后等约 30 秒，在平台点击「发送 test」并确认。企业微信回执表示接口受理，请核实本人实际收到 test 后，再勾选来源、开启正式推送并保存。推送内容可能包含集群、节点地址、命名空间、卷名及容量，请遵守内网数据外发规定。

## 3. 推送范围

- 正式推送默认关闭。启用时所选来源覆盖平台已纳入监测的集群。原群通知渠道和网页广播保持独立。
- 活跃文件系统 PVC 每 5 分钟采集，使用「中间件监控 → 告警策略」中的分类型水位、剩余容量和趋势规则。预警仅展示，严重和紧急默认每 12 和 2 小时重复。
- v2.3.30 起，已关联的数据源优先按 Kubernetes 节点 UID 跟踪 Ready，False 或 Unknown 持续 1 分钟触发。API 不可用时暂停节点判定，缺失指标、Exporter 不通不会生成单节点离线告警。未绑定数据源只接受带节点名的明确 Ready 指标。CPU 或内存达到 85% 持续 5 分钟可选推送。
- v2.3.31 起，已关联集群在 Prometheus 缺少资源样本时依次尝试 Metrics Server 与 Kubelet。补采成功仅在节点看板提示，真实资源超限仍按资源订阅通知。补采按可分配资源计算百分比，来源变化后重新确认。个人资源消息每分钟至多一批，沿用同集群同级合并。
- 集群有 Ready 节点但 CPU 和内存样本全部不可用持续 15 分钟，按节点订阅发送严重提醒。API 与节点指标同时失联持续 5 分钟时发送紧急提醒。每个接收端同一故障同等级只首报一次，允许升级，连续两次有效恢复后通知。请核对平台使用的集群身份是否能列出 nodes、metrics.k8s.io 的 nodes 及读取 nodes/proxy 的 stats/summary。不要把 kubeconfig 或口令写入告警。
- 同集群同类同级合并。节点离线每 30 分钟提醒，节点资源每 4 小时提醒。已投递事件连续两次正常后通知恢复，缺样本不算恢复。失败自动重试，过期数据不补发。断线或回执丢失时可能重复投递。停用来源会清除该来源待发事件，已交给代理的消息可能仍会到达。

## 4. 日常运行

首次验证时保持窗口打开。关闭窗口、电脑休眠或断网将中断投递，Linux 继续采集。建议在任务计划程序中为原配置账号创建登录触发任务，操作为启动解压后的 EXE，关闭运行时长限制，禁止并行实例。无需最高权限。配置保存在当前用户 %APPDATA%\OpsHubAlertRelay\relay.dat，由 Windows DPAPI 保护，日志在同目录 relay.log。

如需无人登录运行，可由管理员将程序放在仅管理员可修改的固定目录，注册为名为 OpsHubAlertRelay 的 Windows 服务。先完成前台绑定并退出，再用管理员 PowerShell 执行以下命令。

```powershell
sc.exe create OpsHubAlertRelay binPath= "C:\OpsHubRelay\opshub-alert-relay.exe" start= demand
```

启动前在 services.msc 的「登录」中指定完成配对的同一账号，确认已获服务登录权限且用户配置可用。手动启动并验证心跳后再改为自动启动。服务、任务计划和前台三选一。

- 不在线时先检查日志、平台地址及证书、系统时间、代理令牌和 Windows 到 openws.work.weixin.qq.com 的 443 出站访问。WebSocket 握手成功后仍须完成机器人认证。不要关闭安全软件。
- 更换接收人或凭据时先停止代理，平台重置令牌，再在解压目录执行 `.\opshub-alert-relay.exe --configure`，重新配对和测试。重置或撤销会停用正式推送并清除待发队列。
- 退出使用时在平台撤销代理，停止程序并删除本地 relay.dat，按需删除计划任务或服务。凭据泄露时同时在企业微信重置 Secret。
