# Stratos 个人告警中转 · Windows v2.3.24

## 已配对用户升级

仅替换 Windows 程序，兼容平台 v2.3.22 / v2.3.23。保留原服务账号、令牌和 relay.dat。无需重新执行 Linux 升级或配对。服务端程序目录应仅允许管理员修改。请在原绑定账号下执行离线检查，确认个人绑定为 true。示例使用无空格的本机目录，需按实际位置调整。

```powershell
C:\OpsHubRelay\v2324\opshub-alert-relay.exe --check --config-dir "$env:APPDATA\OpsHubAlertRelay"
```

先退出原前台实例，停止旧服务。管理员 PowerShell 中核实服务账号与绑定账号一致，按实际账号修改下方 USER。服务配置也可省略 --config-dir，自动使用服务账号的漫游配置目录。

```powershell
sc.exe config OpsHubAlertRelay binPath= "C:\OpsHubRelay\v2324\opshub-alert-relay.exe --config-dir C:\Users\USER\AppData\Roaming\OpsHubAlertRelay"
Start-Service OpsHubAlertRelay
Start-Sleep -Seconds 8
Get-CimInstance Win32_Service -Filter "Name='OpsHubAlertRelay'" | Format-List State,StartName,ExitCode,ServiceSpecificExitCode,ProcessId
Get-Content "$env:APPDATA\OpsHubAlertRelay\relay.log" -Encoding UTF8 -Tail 12
```

Running 表示本地初始化完成。确认新认证日志和平台心跳后，再执行 `sc.exe config OpsHubAlertRelay start= delayed-auto`。如需要回退，停止服务后将 binPath 恢复为原 EXE 路径，不带额外参数。回退无需重置令牌。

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

## 全新安装

Linux ARM64 保留采集和告警队列。常开的 Windows x64 主动访问 OpsHub 和企业微信，Windows 无需开放入站端口，无需 Git、Python 或 Go。仅使用一台中转机，机器人限制为本人可用，勿同时运行其他连接此机器人的程序。

## 1. 升级平台

在服务器上确认当前版本为原版 v2.3.21，备份数据库并确保平台账号有建表权限。将差分包放在 /tmp，使用 root 执行以下命令。

```bash
cd /tmp &&
mkdir -p opshub-2322 && cd opshub-2322 &&
tar -xzf ../opshub-delta-arm64-2.3.21-2.3.22.tar.gz &&
bash delta/update.sh check && bash delta/update.sh &&
systemctl is-active opshub
```

校验失败请停止，保留输出。保存升级脚本打印的回滚命令和备份目录。回滚前先停用推送、撤销代理并关闭 Windows 程序。文件回滚会保留新增的配置、事件和投递记录表。

## 2. 配对与测试

1. Ctrl + F5 刷新。管理员打开「通知对象 → 个人告警中转」，选择「生成令牌」。令牌只显示一次，建议通过可信 HTTPS 管理页面获取。请勿把截图、令牌或 Secret 发到聊天、工单或命令行。
2. 在能同时访问平台和企业微信的 Windows 电脑上解压 ZIP。程序未签名，若安全软件限制运行，请由安全管理员审核。保持 Windows 与 Linux 时间同步，偏差须小于 90 秒。
3. 普通用户双击 opshub-alert-relay.exe，输入平台根地址（含 http:// 或 https:// 和端口，不含登录路径）、代理令牌、智能机器人 Bot ID、Secret。两项密钥输入时不回显。不要填群机器人的 Webhook。代理与平台的交换报文加密，机器人 Secret 仅在 Windows 配置并用于企业微信认证。
4. 看到「企业微信长连接认证成功」后，将控制台的 bind- 配对码原样单聊发给机器人。自程序启动起 10 分钟内有效，过期请重启。不要发到群里。绑定后不再处理其他人的配对消息。
5. 看到「已绑定个人单聊」后等约 30 秒，在平台点击「发送 test」并确认。企业微信回执表示接口受理，请核实本人实际收到 test 后，再勾选来源、开启正式推送并保存。推送内容可能包含集群、节点地址、命名空间、卷名及容量，请遵守内网数据外发规定。

## 3. 推送范围

- 正式推送默认关闭。启用时所选来源覆盖平台已纳入监测的集群。原群通知渠道和网页广播保持独立。
- 活跃文件系统 PVC 每 5 分钟采集。空间或 inode 使用率达到 90% 或预测剩余时间不超过 24 小时，严重持续 10 分钟推送。达到 95% 在该轮采集后即可发送。仅预测不超过 6 小时触发紧急时需连续两次确认。普通预警、未挂载卷、识别出的对象存储及缺指标项不单独发送。
- 节点离线持续 1 分钟，CPU 或内存达到 85% 持续 5 分钟（可选）。检测依赖平台节点监测及 Prometheus，未接入的独立主机不在范围内。
- 同集群同类同级合并。离线和紧急每 30 分钟提醒，严重每 4 小时提醒。已投递事件连续两次正常后通知恢复，缺样本不算恢复。失败自动重试，过期数据不补发。断线或回执丢失时可能重复投递。停用来源会清除该来源待发事件，已交给代理的消息可能仍会到达。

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
