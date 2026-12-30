# 中间件数量统计 · 业务统计版 1.3.2

## 从 v2.3.40 升级

先更新平台后端至 v2.3.41，再在脚本库把原记录的正文完整替换为本目录的 middleware_count.py。保留 master_file 参数。v2.3.41 还支持原 v1.2.0 和 v1.3.1 的加密上传，旧脚本仍按旧规则计数。升级不会覆盖数据库中的脚本。

## 业务口径

- PostgreSQL 默认排除平台自用的 baseline/baseline-checker-pg，保留 baseline 其他实例。若明确将 baseline 配为 business_namespaces，恢复统计该库。旧版 v1.3.1 可使用文本参数 exclude_instances，填入 baseline/baseline-checker-pg，已有值用逗号追加。该规则在所选集群中统一生效。
- 按同一命名空间的 PostgreSQL 实例控制器合并主备工作负载，支持 pgsql 镜像和部分自定义 PG 控制器。状态为 SyncFailed 的实例仍计入。没有父资源证据时，名称相似的独立实例不会仅凭主备后缀合并。

- 统计原十类中间件，按集群 UID、类型、命名空间和实例名去重。CR 为主要依据，通过 StatefulSet 和 Deployment 的控制器、镜像、容器名和常见命名规则补充。多个 rs 副本集按同一 MongoDB 实例归并。Operator、Exporter、管理组件及无实例归属的 RocketMQ 组件不作为单独实例。未覆盖的自定义命名、仅裸 Pod 或外部托管实例可能漏计。未包含 Kingbase。
- 只输出每个集群各类型业务实例数和合计。已部署但未就绪也计入，不查询副本状态。
- 默认精确排除 kube-system、kube-public、kube-node-lease、caas-system、sisyphus-system、middleware-operator、monitoring、logging、harbor-system、cert-manager、kube-prometheus-stack、ingress-nginx、istio-system、cattle-system、kubeblocks-system、velero。其他空间默认按业务判断，不通过 devops 或 system 子串排除。系统自用和业务混布时需核对明细。
- 可在脚本库添加可选文本参数，多个值用英文逗号分隔，作用于本次全部集群。exclude_namespaces 追加系统空间，business_namespaces 恢复被排除的空间，exclude_instances 按 命名空间/实例名 排除混合空间中的特定实例。namespaces 仍用于限定查询范围。
- Python 输出 middleware_count.csv，每个集群一行、每种类型一列，末行总计。平台 v2.3.40 起执行后自动生成 middleware_by_cluster.csv，按集群分块，每块首行为集群名，随后十行展示中间件类型和数量。集群之间留空行，不重复计入总计。自定义横表文件名与纵表冲突时，纵表使用 middleware_vertical.csv。
- 权限需包含 list statefulsets.apps 和 deployments.apps。默认每个独立集群增加两次工作负载列表查询，指定命名空间时逐空间查询。SSH 路径用 kubectl JSONPath 只输出所需字段，不按 Pod 逐个查询。没有写入集群、重启或告警推送行为。

## 加密清单

1. 确认 Linux 平台已升级，刷新浏览器。脚本库 → 中间件数量统计 → 编辑，使用本目录 middleware_count.py 的完整 v1.3.2 原文。平台会比较脚本正文，忽略换行格式与首尾空白，版本文本无需参与校验。上传功能仅供本配套脚本。
2. 设置 master_file 参数为「表格/文件」，必填，清空默认值。不要同时在其他参数中填写密码。参照 masters-password.csv 填写，直连填前五列，跳转再填部署机列。密码列应使用文本格式。服务器 SSH 主机指纹和登录前提见下文。
3. 打开执行页，确认出现「选择 Master 清单 CSV」，选择文件，看到「已加密」后 15 分钟内点击开始执行。仅支持非空 CSV，最大 512 KiB。选择文件时获取一次性公钥，浏览器本地加密。开始执行才会发送密文。再次执行需重新选择文件，不适合无人值守调度。未看到专用入口时请勿使用普通文件上传。
4. WebSocket 和 HTTP 执行路径均通过匿名管道向 Python 提供 /proc/self/fd/3。清单不写入普通上传目录、main.py 或报表。结果文件仍包含主机、集群和业务资源名称。脚本进程在执行期间会接触密码。加密无法保证 HTTP 页面或公钥未被网络中间人替换，请使用可信 HTTPS 访问平台。功能仅覆盖专用清单，不覆盖普通文件和其他参数。旧上传记录不会自动删除。
5. 当出现脚本不匹配时请重新粘贴配套原文，票据失效时重新选择文件。若需定时执行，改用下方私有路径模式。平台运行环境需支持 Linux procfs。

## 逐台使用密码（原有服务器路径方式）

1. 在脚本库编辑原记录，替换 middleware_count.py，控制台启动时应显示 v1.3.2。将参数 master_file 的类型改为文本，值填 Linux 平台机上清单的绝对路径，例如 /opt/opshub/private/masters.csv。已有 ssh_hosts 可选留空。不要将密码直接填入脚本参数。
2. 参考 masters-password.csv 在受控目录创建清单。将示例地址替换为现场地址，密码按文本填写。直连只填前五列。需部署机跳转时，另填部署机地址、账号、端口和密码。密码包含逗号或双引号时使用标准 CSV 引号转义。不要在同一台机器上同时填写密码和私钥路径。
3. 清单含明文，建议在平台机以实际服务账号执行 umask 077，在权限 700 的私有目录内创建文件，文件权限 600。请勿上传含密码清单到网页、提交到代码仓库或通过聊天传输。新脚本会拒绝组或其他用户可访问的含密码清单。密钥模板仍可使用文件上传。
4. 部署机密码认证依赖平台机 OpenSSH 支持 SSH_ASKPASS_REQUIRE=force 及临时目录允许执行辅助脚本。密码不写入辅助脚本或 SSH 命令行。平台机必须已经核验目标及部署机的 SSH 主机公钥，目标账号应能在非交互 SSH 会话执行 kubectl。优先使用受限只读账号。
5. 支持 UTF-8（含 BOM）、GBK / GB18030、带 BOM 的 UTF-16 和制表符文本。请勿直接改名 .xlsx 文件。

## 使用密钥或已有 SSH 配置

1. 在脚本库找到“中间件数量统计”，先备份原文和参数。编辑原记录，完整替换成 middleware_count.py，保留原记录 ID，检查已绑定的定时任务。仅上传新的 .py 可能会新增另一条记录。
2. 增加一个可选参数，参数名 `master_file`，标签“Master 清单”，类型选文件，默认值留空。建议脚本超时 600 秒，单请求 timeout 默认 20 秒。保存并确认已发布。已有 ssh_hosts 等参数可保留。若只希望改脚本正文，可直接把平台机上的 CSV 绝对路径填到原 ssh_hosts。定时任务建议引用长期保存的 CSV 路径。
3. 用 Excel 编辑 masters.csv，替换全部示例行，另存为 CSV UTF-8。执行时上传，或通过 ssh_hosts 填写文件路径。清单优先于 ssh_hosts 和本地 kubeconfig。原 ssh_hosts 直接填写 user@host:port 的格式也可继续使用。
4. 在执行记录中下载横向汇总和分集群纵表。

## 清单与认证

- 一行一个 Master。集群列仅用于展示，Master 填地址，端口默认 22，账号默认使用 ssh_user 或 root。建议一个集群填一台，填多台可作为备用。同名 context 会按 UID 分开，不同名称但同一 UID 只计一次。
- 直连时部署机四列全部留空。需跳转时填写部署机地址，部署机端口默认 22，账号默认 root。使用 OpenSSH -W 转发，部署机应允许到目标 SSH 端口的 TCP 转发。无需在部署机上安装 kubectl。
- 两列私钥路径均指运行脚本的 Linux 平台机上的绝对路径，不能含空格。文件应由平台执行账号持有并限制读取权限，如 0600。缺省时 Master 可沿用原 ssh_key_path 或默认 SSH 身份，部署机使用默认 SSH 身份。可通过平台执行账号的 SSH 配置和 agent 管理不同身份。若使用原 ssh_password 参数，它仅作为未指定密钥的目标 Master 的公共密码。不要在网页上传的清单中放密码或私钥正文，平台可能留存上传文件和脚本参数。
- 新版严格校验主机密钥。由平台实际执行账号通过可信渠道核对并预置各 Master 和部署机的 known_hosts，非 22 端口使用 [主机]:端口。不要关闭指纹校验。与原版不同，未预置信任的主机会失败。
- 默认模板只填 SSH 信息，脚本参数 ssh_kubeconfig 和 remote_kubeconfig 留空。无需上传 admin.conf。脚本直接在 Master 上使用非交互 SSH 会话中 kubectl 的默认配置，统计全部 context。可按需在 CSV 末尾追加 kubeconfig 和 context 列，分别指定远端配置路径和单个上下文。平台需 Python 3.7+ 和 OpenSSH，目标需 kubectl，远端账号须能读取 kube-system 命名空间和目标 CR 列表。建议单独使用只读账号。脚本不修改集群，不查询 Secret。
- 命名空间范围可用 namespaces 参数指定，多个用逗号分隔。未安装对应 CRD 时仍会尝试按工作负载补查。

## 异常处理

同集群不同入口仅计一次。无法获取 kube-system UID 的入口不计入，避免重算。部分入口失败或类型数据不完整时使用“已获取小计”，星号表示不完整值。没有成功取得任何集群数据时不会生成虚假的全零报表。
