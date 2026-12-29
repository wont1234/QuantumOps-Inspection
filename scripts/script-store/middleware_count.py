#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""中间件数量统计（多集群汇总，全程只读）。

统计 MySQL / Redis / PostgreSQL / Elasticsearch / RocketMQ / ZooKeeper /
Kafka / Nacos / RabbitMQ / MongoDB 十类中间件在各个 Kubernetes 集群中的实例数量，
输出对齐的控制台表格与 CSV 报表（UTF-8 BOM，可直接用 Excel 打开）。

数据来源（三种方式自动选择，全部为只读查询）：优先按 ssh_hosts 通过 SSH 登录 master / 跳板机，
在远端用 kubectl 查询；未配置 SSH 时，本机有 kubectl 则直接使用 kubectl；
本机没有 kubectl 时自动改用 kubeconfig 直连 Kubernetes API（仅 Python 标准库，无需安装第三方包）。
未安装对应 CRD 的类型自动跳过，不产生误报；不读取任何 Secret，
不执行任何写操作。

平台脚本库参数（均可留空，建议把脚本超时设为 300 秒以上）：
  方式一：SSH 远端执行 kubectl（运行脚本的机器需有 ssh 命令）
  master_file        可选，UTF-8 / GB18030 / UTF-16 CSV 主机清单，优先于 ssh_hosts，每行独立认证，可混用直连和 SSH 跳转。
                     也可把清单路径填到原 ssh_hosts。密钥路径在平台服务器上，远端只执行 kubectl。
                     多入口按 kube-system UID 去重，返回码 2 表示结果不完整。详见同目录使用说明。
  ssh_hosts          可选，SSH 主机，格式 user@host 或 user@host:port，多个用 , 或 ; 分隔
  ssh_user           可选，ssh_hosts 未写用户名时使用，默认 root
  ssh_port           可选，ssh_hosts 未写端口时使用，默认 22
  ssh_password       可选，SSH 密码（有 sshpass 时用 sshpass，否则用 OpenSSH 的 SSH_ASKPASS）
  ssh_key            可选，SSH 私钥文件的内容（与 ssh_password 二选一）
  ssh_key_path       可选，SSH 私钥文件路径（与 ssh_password 二选一）
  ssh_kubeconfig     可选，远端主机上的 kubeconfig 路径，留空使用远端默认 ~/.kube/config；
                     远端 kubeconfig 中的每个 context 都会作为一个集群统计
  方式二：本机 kubectl
  kubeconfigs        可选，kubeconfig 文件路径，多个用 , 或 ; 分隔；
                      留空则读取 $KUBECONFIG 或 ~/.kube/config 的全部 context
  方式三：kubeconfig 直连 API（本机无 kubectl 时自动启用）
  kubeconfig_content 可选，直接粘贴 kubeconfig 文件的内容（无需在部署机放置文件）
  通用参数
  exclude_namespaces 可选，额外排除的系统命名空间，精确匹配
  exclude_instances  可选，排除混合命名空间中的平台实例，格式 命名空间/实例名
  business_namespaces 可选，明确按业务统计的例外命名空间，优先于排除
  namespaces         可选，限定命名空间，多个用 , 或 ; 分隔；留空统计全部命名空间
  timeout            可选，单次请求超时秒数，默认 20
  output             可选，CSV 文件名，默认 middleware_count.csv
"""

import atexit
import base64
import csv
import json
import io
import os
import re
import shlex
import shutil
import ssl
import subprocess
import sys
import tempfile
import unicodedata
import urllib.error
import urllib.parse
import urllib.request
from concurrent.futures import ThreadPoolExecutor
from datetime import datetime

DEFAULT_TIMEOUT = 20
DEFAULT_OUTPUT = "middleware_count.csv"
MAX_WORKERS = 3
KUBECTL_BIN = "kubectl"
SSH_BIN = "ssh"

# (显示名, [(CRD 组, 资源名, 是否实例级)])
# 实例级 = 一条 CR 代表一套中间件集群；组件级 = 一条 CR 只代表一个组件，
# 无实例归属的组件列入核对清单，避免当作完整实例重复统计。
MIDDLEWARE_TYPES = [
    ("MySQL", [
        ("mysql.oracle.com", "innodbclusters", True),
        ("moco.cybozu.com", "mysqlclusters", True),
        ("mysql.middleware.harmonycloud.cn", "mysqlclusters", True),
    ]),
    ("Redis", [
        ("redis.redis.opstreelabs.in", "redisclusters", True),
        ("redis.redis.opstreelabs.in", "redis", True),
        ("databases.spotahome.com", "redisfailovers", True),
        ("redis.middleware.hc.cn", "redisclusters", True),
    ]),
    ("PostgreSQL", [
        ("postgresql.cnpg.io", "clusters", True),
        ("acid.zalan.do", "postgresqls", True),
    ]),
    ("Elasticsearch", [
        ("elasticsearch.k8s.elastic.co", "elasticsearches", True),
        ("es.middleware.hc.cn", "esclusters", True),
    ]),
    ("RocketMQ", [
        ("rocketmq.middleware.hc.cn", "brokerclusters", True),
        ("rocketmq.apache.org", "nameservices", False),
        ("rocketmq.apache.org", "brokers", False),
    ]),
    ("ZooKeeper", [
        ("zookeeper.middleware.hc.cn", "zookeeperclusters", True),
        ("zookeeper.pravega.io", "zookeeperclusters", True),
    ]),
    ("Kafka", [
        ("kafka.strimzi.io", "kafkas", True),
        ("kafka.middleware.hc.cn", "kafkaclusters", True),
    ]),
    ("Nacos", [
        ("nacos.io", "nacos", True),
    ]),
    ("RabbitMQ", [
        ("rabbitmq.com", "rabbitmqclusters", True),
        ("rabbitmq.middleware.hc.cn", "rabbitmqclusters", True),
    ]),
    ("MongoDB", [
        ("psmdb.percona.com", "perconaservermongodbs", True),
        ("mongodb.middleware.hc.cn", "mongodbclusters", True),
        ("mongodbcommunity.mongodb.com", "mongodbcommunity", True),
        ("mongodb.com", "mongodb", True),
    ]),
]

MISSING_HINTS = (
    "the server doesn't have a resource type",
    "no matches for kind",
    "the server could not find the requested resource",
    "notfound",
)
DENIED_HINTS = (
    "is forbidden",
    "unauthorized",
    "you must be logged in",
    "cannot list resource",
)
UNREACHABLE_HINTS = (
    "unable to connect to the server",
    "connection refused",
    "dial tcp",
    "i/o timeout",
    "context deadline exceeded",
    "tls handshake timeout",
)


# ==================== 参数读取 ====================

def _param(*names, default=""):
    """按 环境变量 -> 平台注入的全局变量 的顺序读取参数。"""
    params = globals().get("PARAMS", {})
    for name in names:
        if isinstance(params, dict) and str(params.get(name) or "").strip():
            return str(params[name]).strip()
    for name in names:
        for key in (name, name.upper(), name.lower()):
            value = os.environ.get(key)
            if value is not None and str(value).strip():
                return str(value).strip()
    for name in names:
        value = globals().get(name)
        if isinstance(value, str) and value.strip():
            return value.strip()
    return default


def _split(value):
    return [x.strip() for x in re.split(r"[,;，；\r\n]+", value) if x.strip()]


# ==================== kubeconfig 解析（仅标准库的精简 YAML 解析器） ====================

_KEY_RE = re.compile(r"""^("[^"]*"|'[^']*'|[^:]+?)\s*:(\s+(.*?))?\s*$""")


def _strip_comment(line):
    quote = ""
    for index, ch in enumerate(line):
        if quote:
            if ch == quote:
                quote = ""
        elif ch in "\"'":
            quote = ch
        elif ch == "#" and (index == 0 or line[index - 1] in " \t"):
            return line[:index]
    return line


def _indent(line):
    return len(line) - len(line.lstrip(" "))


def _scalar(text):
    text = text.strip()
    if not text or text in ("~", "null", "Null", "NULL"):
        return None
    if len(text) >= 2 and text[0] == '"' and text[-1] == '"':
        try:
            return json.loads(text)
        except ValueError:
            return text[1:-1]
    if len(text) >= 2 and text[0] == "'" and text[-1] == "'":
        return text[1:-1].replace("''", "'")
    if text in ("true", "True", "TRUE"):
        return True
    if text in ("false", "False", "FALSE"):
        return False
    if text == "{}":
        return {}
    if text == "[]":
        return []
    return text


def _yaml_block(lines, index, min_indent):
    """解析 lines[index:] 起始、缩进不小于 min_indent 的一个块，返回 (值, 下一个下标)。"""
    if index >= len(lines) or _indent(lines[index]) < min_indent:
        return None, index
    indent = _indent(lines[index])
    is_list = lines[index].lstrip().startswith("-")
    node = [] if is_list else {}
    while index < len(lines):
        line = lines[index]
        if _indent(line) != indent or line.lstrip().startswith("-") != is_list:
            break
        body = line.strip()
        if is_list:
            body = body[1:].strip()
            if not body:
                value, index = _yaml_block(lines, index + 1, indent + 1)
            else:
                lines[index] = " " * (indent + 2) + body
                if not _KEY_RE.match(body):
                    node.append(_scalar(body))
                    index += 1
                    continue
                value, index = _yaml_block(lines, index, indent + 1)
            node.append(value)
            continue
        match = _KEY_RE.match(body)
        if not match:
            raise ValueError(f"无法解析：{body}")
        key = _scalar(match.group(1))
        rest = (match.group(3) or "").strip()
        if rest:
            node[key] = _scalar(rest)
            index += 1
            continue
        value, index = _yaml_block(lines, index + 1, indent + 1)
        # 支持 sequences 不额外缩进的写法（kubeconfig 常见：key 下一行直接是 "- "）
        if value is None and index < len(lines) and _indent(lines[index]) == indent \
                and lines[index].lstrip().startswith("-"):
            value, index = _yaml_block(lines, index, indent)
        node[key] = value
    return node, index


def _yaml_load(text):
    lines = [_strip_comment(raw).rstrip() for raw in text.splitlines()]
    lines = [raw for raw in lines if raw.strip() and not raw.strip().startswith("---")]
    if not lines:
        return {}
    value, index = _yaml_block(lines, 0, 0)
    if index < len(lines):
        raise ValueError(f"不支持的 YAML 结构：{lines[index].strip()}")
    return value


def _load_kubeconfig(path):
    with open(path, encoding="utf-8") as handle:
        text = handle.read()
    if text.lstrip().startswith("{"):
        data = json.loads(text)
    else:
        data = _yaml_load(text)
    return data if isinstance(data, dict) else {}


def _resolve_api(config, context_name):
    """把 context 解析为直连 API 所需的 server / CA / 凭据信息。"""
    def find(section, name):
        for entry in config.get(section) or []:
            if entry.get("name") == name:
                return entry
        return None

    context = find("contexts", context_name)
    if context is None:
        raise ValueError(f"context 不存在：{context_name}")
    body = context.get("context") or {}
    cluster = (find("clusters", body.get("cluster")) or {}).get("cluster") or {}
    user = (find("users", body.get("user")) or {}).get("user") or {}
    server = cluster.get("server")
    if not server:
        raise ValueError("集群缺少 server 地址")
    if user.get("exec") or user.get("auth-provider"):
        raise ValueError("仅支持 token / 证书 / 用户名密码认证，不支持 exec 或 auth-provider")

    ca_data = cluster.get("certificate-authority-data")
    token = user.get("token")
    if not token and user.get("tokenFile"):
        with open(os.path.expanduser(user["tokenFile"]), encoding="utf-8") as handle:
            token = handle.read().strip()
    return {
        "server": server.rstrip("/"),
        "ca_file": os.path.expanduser(cluster.get("certificate-authority") or ""),
        "ca_data": base64.b64decode(ca_data).decode("utf-8") if ca_data else "",
        "insecure": bool(cluster.get("insecure-skip-tls-verify")),
        "cert_data": user.get("client-certificate-data"),
        "key_data": user.get("client-key-data"),
        "token": token,
        "username": user.get("username"),
        "password": user.get("password"),
    }


def _build_opener(api):
    if api["insecure"]:
        context = ssl.create_default_context()
        context.check_hostname = False
        context.verify_mode = ssl.CERT_NONE
    else:
        if api["ca_file"] and not os.path.exists(api["ca_file"]):
            raise ValueError(f"CA 文件不存在：{api['ca_file']}")
        context = ssl.create_default_context(cafile=api["ca_file"] or None, cadata=api["ca_data"] or None)
        if api["cert_data"] and api["key_data"]:
            tmpdir = tempfile.mkdtemp(prefix="mwcount-")
            atexit.register(shutil.rmtree, tmpdir, True)
            cert_path = os.path.join(tmpdir, "client.crt")
            key_path = os.path.join(tmpdir, "client.key")
            with open(cert_path, "wb") as handle:
                handle.write(base64.b64decode(api["cert_data"]))
            with open(key_path, "wb") as handle:
                handle.write(base64.b64decode(api["key_data"]))
            context.load_cert_chain(cert_path, key_path)
    # 不走 HTTP(S)_PROXY，避免内网集群地址被代理拦截
    return urllib.request.build_opener(urllib.request.ProxyHandler({}), urllib.request.HTTPSHandler(context=context))


def _default_kubeconfig_paths():
    env = os.environ.get("KUBECONFIG", "")
    if env:
        return [part for part in env.split(os.pathsep) if part]
    return [os.path.expanduser("~/.kube/config")]


def _write_inline_kubeconfig(content):
    tmpdir = tempfile.mkdtemp(prefix="mwcount-kc-")
    atexit.register(shutil.rmtree, tmpdir, True)
    path = os.path.join(tmpdir, "inline.kubeconfig")
    with open(path, "w", encoding="utf-8") as handle:
        handle.write(content.lstrip("\ufeff"))
    os.chmod(path, 0o600)
    return path


def _build_api_targets(kubeconfigs):
    paths = kubeconfigs or _default_kubeconfig_paths()
    targets = []
    for path in paths:
        path = os.path.expanduser(path)
        if not os.path.exists(path):
            print(f"[警告] kubeconfig 不存在，已跳过：{path}")
            continue
        try:
            config = _load_kubeconfig(path)
            contexts = [entry.get("name") for entry in config.get("contexts") or [] if entry.get("name")]
            if not contexts:
                print(f"[警告] kubeconfig 没有 context，已跳过：{path}")
                continue
            for name in contexts:
                try:
                    api = _resolve_api(config, name)
                    opener = _build_opener(api)
                except (ValueError, OSError, ssl.SSLError, base64.binascii.Error) as exc:
                    print(f"[警告] context「{name}」不可用，已跳过：{exc}")
                    continue
                targets.append({"label": name, "kubeconfig": path, "context": name,
                                "api": api, "opener": opener})
        except (OSError, ValueError) as exc:
            print(f"[警告] kubeconfig 无法解析，已跳过：{path}（{exc}）")
    return targets


# ==================== kubectl 封装 ====================

def _run(cmd, timeout, env=None):
    try:
        proc = subprocess.run(
            cmd,
            capture_output=True,
            text=True,
            encoding="utf-8",
            errors="replace",
            timeout=timeout,
            stdin=subprocess.DEVNULL,
            env=env,
        )
        return proc.returncode, proc.stdout, proc.stderr
    except subprocess.TimeoutExpired:
        return 124, "", "命令执行超时"
    except Exception as exc:  # noqa: BLE001 - 需要把异常转成可读信息
        return 1, "", str(exc)


def _base_args(target):
    args = []
    if target["kubeconfig"]:
        args += ["--kubeconfig", target["kubeconfig"]]
    if target["context"]:
        args += ["--context", target["context"]]
    return args


def _run_kubectl(target, args, timeout):
    """在本地（kubectl）或通过 SSH 在远端主机上执行 kubectl 子命令。"""
    if target.get("ssh"):
        return _ssh_run(target["ssh"], ["kubectl"] + args, timeout)
    return _run([KUBECTL_BIN] + args, timeout)


def _first_line(message):
    text = (message or "").strip()
    return text.splitlines()[0] if text else ""


def list_contexts(kubeconfig, ssh=None):
    probe = {"kubeconfig": kubeconfig, "context": "", "ssh": ssh}
    code, out, err = _run_kubectl(probe, _base_args(probe) + ["config", "get-contexts", "-o", "name"], 30)
    if code != 0:
        return [], _first_line(err or out)
    return [line.strip() for line in out.splitlines() if line.strip()], ""


def build_targets(kubeconfigs, ssh_conns=None, remote_kubeconfig=""):
    if ssh_conns:
        return _build_ssh_targets(ssh_conns, remote_kubeconfig)
    elif KUBECTL_BIN:
        targets = _build_kubectl_targets(kubeconfigs)
    else:
        targets = _build_api_targets(kubeconfigs)
    seen = set()
    for target in targets:
        label = target["label"]
        if label in seen:
            base = target.get("source") or (os.path.basename(target["kubeconfig"]) if target["kubeconfig"] else "kubeconfig")
            label = f"{base}:{label}"
            target["label"] = label
        seen.add(label)
    return targets


def _build_ssh_targets(ssh_conns, remote_kubeconfig):
    def expand(conn):
        path = conn.get("kubeconfig") or remote_kubeconfig
        base = {"source": conn["label"], "label": conn["label"], "kubeconfig": path,
                "context": "", "ssh": conn}
        for endpoint, title in [(conn, "Master"), (conn.get("jump") or {}, "部署机")]:
            key = endpoint.get("key_path")
            if key and (not os.path.isfile(key) or not os.access(key, os.R_OK)):
                return [dict(base, discovery_error=title + "私钥不存在或平台账号不可读")]
        if conn.get("context"):
            contexts = [conn["context"]]
        else:
            contexts, error = list_contexts(path, conn)
            if error or not contexts:
                return [dict(base, discovery_error=error or "没有可用 context")]
        return [dict(base, context=c, label=conn["label"] + " / " + c) for c in contexts]

    with ThreadPoolExecutor(max_workers=4) as pool:
        return [target for group in pool.map(expand, ssh_conns) for target in group]


def _build_kubectl_targets(kubeconfigs):
    targets = []
    if kubeconfigs:
        for path in kubeconfigs:
            if not os.path.exists(path):
                print(f"[警告] kubeconfig 不存在，已跳过：{path}")
                continue
            contexts, _ = list_contexts(path)
            if contexts:
                for context in contexts:
                    targets.append({"label": context, "kubeconfig": path, "context": context})
            else:
                targets.append({"label": os.path.basename(path), "kubeconfig": path, "context": ""})
    else:
        contexts, _ = list_contexts("")
        if contexts:
            for context in contexts:
                targets.append({"label": context, "kubeconfig": "", "context": context})
        else:
            targets.append({"label": "default", "kubeconfig": "", "context": ""})
    return targets


def check_cluster(target, timeout):
    if target.get("api"):
        return api_check_cluster(target, timeout)
    cmd = _base_args(target) + ["version", "-o", "json", f"--request-timeout={timeout}s"]
    code, out, err = _run_kubectl(target, cmd, timeout + 15)
    if code == 0:
        return True, ""
    if target.get("ssh") and code == 255:
        return False, "SSH 登录失败：" + (_first_line(err) or "无法连接远端主机")
    return False, _first_line(err or out) or "无法连接集群"


def fetch_cr(target, group, resource, namespaces, timeout):
    """返回 (状态, [(namespace, name)], 错误信息)。状态取值 ok/missing/denied/unreachable/error。"""
    if target.get("resources") is not None and f"{resource}.{group}" not in target["resources"]:
        return "missing", [], ""
    if target.get("api"):
        return api_fetch_cr(target, group, resource, namespaces, timeout)
    base = _base_args(target)
    # 远端只输出资源元数据，避免通过 SSH 回传 CR 中的业务配置。
    projection = ["-o", r'jsonpath={range .items[*]}{.metadata.namespace}{"\t"}{.metadata.name}{"\n"}{end}']
    scopes = [["-n", ns] for ns in namespaces] if namespaces else [["-A"]]
    items = []
    for scope in scopes:
        cmd = base + ["get", f"{resource}.{group}"] + scope + projection + [f"--request-timeout={timeout}s"]
        code, out, err = _run_kubectl(target, cmd, timeout + 15)
        if code != 0:
            message = (err or out).strip()
            lowered = message.lower()
            if "namespaces " in lowered and "not found" in lowered:
                return "error", [], "命名空间不存在"
            if any(hint in lowered for hint in MISSING_HINTS):
                return "missing", [], ""
            if any(hint in lowered for hint in UNREACHABLE_HINTS):
                return "unreachable", [], _first_line(message) or "集群不可达"
            if any(hint in lowered for hint in DENIED_HINTS):
                return "denied", [], _first_line(message) or "当前账号无读取权限"
            return "error", [], _first_line(message) or "查询失败"
        for line in out.splitlines():
            fields = line.split("\t")
            if len(fields) != 2 or not fields[1]:
                return "error", [], "资源元数据输出格式不正确"
            items.append((fields[0] or "-", fields[1]))
    return "ok", items, ""


# ==================== Kubernetes API 直连（无 kubectl 时使用） ====================

class ApiUnreachable(Exception):
    pass


def _api_request(target, path, timeout):
    """只读 GET，返回 (HTTP 状态码, 响应体)。连接失败抛出 ApiUnreachable。"""
    api = target["api"]
    headers = {"Accept": "application/json"}
    if api["token"]:
        headers["Authorization"] = f"Bearer {api['token']}"
    elif api["username"] and api["password"] is not None:
        raw = f"{api['username']}:{api['password']}".encode("utf-8")
        headers["Authorization"] = "Basic " + base64.b64encode(raw).decode("ascii")
    request = urllib.request.Request(api["server"] + path, headers=headers)
    try:
        with target["opener"].open(request, timeout=timeout) as response:
            return response.status, response.read()
    except urllib.error.HTTPError as exc:
        return exc.code, exc.read()
    except urllib.error.URLError as exc:
        raise ApiUnreachable(_connect_reason(exc.reason)) from None
    except (OSError, ValueError) as exc:
        raise ApiUnreachable(_connect_reason(exc)) from None


def _connect_reason(reason):
    text = str(reason)
    if "CERTIFICATE_VERIFY_FAILED" in text or "certificate verify failed" in text.lower():
        return f"无法连接集群：{text}（证书校验失败，请检查 kubeconfig 的 certificate-authority-data）"
    return f"无法连接集群：{text}"


def _status_message(body):
    try:
        data = json.loads(body)
        message = data.get("message")
        return message if isinstance(message, str) else ""
    except (ValueError, AttributeError):
        return ""


def _is_missing_namespace(body):
    try:
        return (json.loads(body).get("details") or {}).get("kind") == "namespaces"
    except (ValueError, AttributeError):
        return False


def api_check_cluster(target, timeout):
    """通过 GET /apis 同时完成连通性、认证检查与 API 组版本发现。"""
    try:
        code, body = _api_request(target, "/apis", timeout)
    except ApiUnreachable as exc:
        return False, str(exc)
    if code == 401:
        return False, "认证失败（401），请检查 kubeconfig 中的 token 或证书是否有效"
    if code == 403:
        return False, "无权限访问集群 API（403）：" + (_status_message(body) or "")
    if code != 200:
        return False, f"集群 API 返回 HTTP {code}"
    try:
        groups = json.loads(body).get("groups") or []
    except (ValueError, AttributeError):
        return False, "集群 API 返回内容无法解析"
    target["versions"] = {
        group["name"]: [v["name"] for v in group.get("versions") or []]
        for group in groups if group.get("name")
    }
    return True, ""


def api_fetch_cr(target, group, resource, namespaces, timeout):
    try:
        return _api_fetch_cr(target, group, resource, namespaces, timeout)
    except ApiUnreachable as exc:
        return "unreachable", [], str(exc)


def _api_fetch_cr(target, group, resource, namespaces, timeout):
    versions = target.get("versions", {}).get(group)
    if not versions:
        return "missing", [], ""
    scopes = [f"/namespaces/{urllib.parse.quote(ns, safe='')}" for ns in namespaces] if namespaces else [""]
    for version in versions:
        items = []
        not_found = False
        for scope in scopes:
            code, body = _api_request(target, f"/apis/{group}/{version}{scope}/{resource}", timeout)
            if code == 404:
                if scope and _is_missing_namespace(body):
                    return "error", [], _status_message(body) or "命名空间不存在（404）"
                not_found = True
                break
            if code == 401:
                return "denied", [], "认证失败（401），请检查 kubeconfig 中的 token 或证书是否有效"
            if code == 403:
                return "denied", [], _status_message(body) or "当前账号无读取权限（403）"
            if code != 200:
                return "error", [], f"集群 API 返回 HTTP {code}"
            try:
                data = json.loads(body)
            except ValueError:
                return "error", [], "集群 API 返回内容无法解析"
            for item in data.get("items") or []:
                meta = item.get("metadata") or {}
                items.append((meta.get("namespace") or "-", meta.get("name") or "-"))
        if not not_found:
            return "ok", items, ""
    return "missing", [], ""


# ==================== SSH 远端执行 kubectl ====================

def _validate_host(host):
    if not re.fullmatch(r"[A-Za-z0-9_][A-Za-z0-9_.-]*", host["user"]):
        raise ValueError("SSH 用户名格式错误")
    if not re.fullmatch(r"[a-zA-Z0-9][a-zA-Z0-9._:-]*", host["host"]):
        raise ValueError("SSH 主机格式错误")
    if not str(host["port"]).isdigit() or not 1 <= int(host["port"]) <= 65535:
        raise ValueError("SSH 端口必须在 1 到 65535 之间")
    key = host.get("key_path")
    if key and not re.fullmatch(r"/[a-zA-Z0-9._/-]+", key):
        raise ValueError("私钥路径须为平台服务器上的有效绝对路径，不能含空格")
    return host


COLUMNS = ["集群", "Master", "端口", "账号", "私钥路径", "部署机", "部署机端口",
           "部署机账号", "部署机私钥路径", "kubeconfig", "context", "密码", "部署机密码"]


def load_masters(path, user, port):
    conns = []
    with open(path, "rb") as source:
        data = source.read()
        mode = os.fstat(source.fileno()).st_mode
    if data.startswith((b"PK\x03\x04", b"\xd0\xcf\x11\xe0")):
        raise ValueError("这是 Excel 工作簿，请另存为 CSV，不要直接改扩展名")
    encodings = ("utf-16",) if data.startswith((b"\xff\xfe", b"\xfe\xff")) else ("utf-8-sig", "gb18030")
    for encoding in encodings:
        try:
            text = data.decode(encoding)
            break
        except UnicodeError:
            continue
    else:
        raise ValueError("无法识别清单编码，请另存为 CSV UTF-8")
    with io.StringIO(text, newline="") as handle:
        reader = csv.DictReader(handle, delimiter="\t" if "\t" in text.partition("\n")[0] else ",", strict=True)
        if not reader.fieldnames or "Master" not in reader.fieldnames or any(
                k not in COLUMNS for k in reader.fieldnames) or len(set(reader.fieldnames)) != len(reader.fieldnames):
            raise ValueError("请使用新版 CSV 模板的表头，检查列名和分隔符")
        for i, row in enumerate(reader, 2):
            if None in row:
                raise ValueError(f"清单第 {i} 行列数有误")
            r = {key: (row.get(key) or "").strip() for key in COLUMNS}
            for field in ("密码", "部署机密码"):
                r[field] = row.get(field) or ""
                if any(c in r[field] for c in "\n\r\x00"):
                    raise ValueError(f"清单第 {i} 行密码不能包含换行或空字符")
                if r[field] and os.name == "posix" and mode & 0o077:
                    raise ValueError("含密码清单应存放在平台机，权限设为 600，使用 ssh_hosts 指定绝对路径")
            if not any(r.values()):
                continue
            try:
                conn = _validate_host(dict(host=r["Master"], port=r["端口"] or port,
                                           user=r["账号"] or user, key_path=r["私钥路径"]))
                if (r["密码"] and r["私钥路径"]) or (r["部署机密码"] and r["部署机私钥路径"]):
                    raise ValueError("同一主机的密码和私钥路径只能填一项")
                conn.update(kubeconfig=r["kubeconfig"], context=r["context"], password=r["密码"])
                if r["部署机"]:
                    conn["jump"] = _validate_host(dict(host=r["部署机"], port=r["部署机端口"] or 22,
                                                       user=r["部署机账号"] or "root", key_path=r["部署机私钥路径"], password=r["部署机密码"]))
                elif r["部署机密码"] or any(r[k] for k in COLUMNS[6:9]):
                    raise ValueError("缺少部署机地址")
            except ValueError as exc:
                raise ValueError(f"清单第 {i} 行：{exc}") from None
            conn["label"] = (r["集群"] + " " if r["集群"] else "") + conn["host"] + ":" + str(conn["port"])
            conns.append(conn)
    if not conns:
        raise ValueError("Master 清单为空")
    return conns


def _parse_ssh_hosts(value, default_user, default_port):
    """解析 user@host:port 形式的主机列表，user 与 port 可省略。"""
    hosts = []
    for part in _split(value):
        user, _, hostpart = part.rpartition("@")
        if not user:
            hostpart = part
        port = default_port
        if hostpart.count(":") == 1 and hostpart.rsplit(":", 1)[1].isdigit():
            hostpart, port = hostpart.rsplit(":", 1)
        hosts.append({"user": user or default_user, "host": hostpart, "port": port,
                      "label": f"{user or default_user}@{hostpart}"})
    if not hosts:
        raise ValueError("没有有效主机")
    return [_validate_host(h) for h in hosts]


def _build_ssh_conns(hosts, password, key_path):
    """为每个主机生成登录配置；密码认证时使用 sshpass（若已安装），否则使用 OpenSSH 的 SSH_ASKPASS 机制。"""
    sshpass = shutil.which("sshpass")
    conns = []
    for host in hosts:
        conn = dict(host)
        conn["password"] = conn.get("password") or (password if not (conn.get("key_path") or key_path) else "")
        if conn["password"] and sshpass:
            conn["wrapper"] = [sshpass, "-e"]
        if (conn["password"] and not sshpass) or (conn.get("jump") or {}).get("password"):
            tmpdir = tempfile.mkdtemp(prefix="mwcount-askpass-")
            atexit.register(shutil.rmtree, tmpdir, True)
            askpass = os.path.join(tmpdir, "askpass.sh")
            with open(askpass, "w", encoding="utf-8") as handle:
                handle.write('#!/bin/sh\nprintf %s "$MWC_SSH_PASSWORD"\n')
            os.chmod(askpass, 0o700)
            conn["askpass"] = askpass
            if (conn.get("jump") or {}).get("password"):
                helper = os.path.join(tmpdir, "jump.sh")
                with open(helper, "w", encoding="utf-8") as handle:
                    handle.write('#!/bin/sh\nprintf %s "$MWC_JUMP_PASSWORD"\n')
                os.chmod(helper, 0o700)
                conn["jump_askpass"] = helper
        if key_path and not conn.get("key_path") and not conn["password"]:
            conn["key_path"] = key_path
        conns.append(conn)
    return conns


def _write_ssh_key(content):
    tmpdir = tempfile.mkdtemp(prefix="mwcount-key-")
    atexit.register(shutil.rmtree, tmpdir, True)
    path = os.path.join(tmpdir, "id_key")
    with open(path, "w", encoding="utf-8") as handle:
        handle.write(content.lstrip("\ufeff"))
    os.chmod(path, 0o600)
    return path


def _ssh_run(conn, argv, timeout):
    """通过 SSH 在远端主机执行 argv（按 POSIX shell 规则转义），返回 (退出码, stdout, stderr)。"""
    remote = "export PATH=$PATH:/usr/local/bin:/usr/bin:/sbin:/bin; " + " ".join(shlex.quote(arg) for arg in argv)
    options = [
        "-o", "StrictHostKeyChecking=yes", "-o", "ForwardAgent=no",
        "-o", f"ConnectTimeout={min(timeout, 15)}", "-o", "NumberOfPasswordPrompts=1",
        "-o", "LogLevel=ERROR", "-p", str(conn["port"]),
    ]
    jump = conn.get("jump")
    if jump:
        # -W 仅转发 TCP。两个 SSH 客户端均运行在平台机，私钥无需复制到部署机。
        proxy = [SSH_BIN, "-o", "NumberOfPasswordPrompts=1", "-o", "ForwardAgent=no", "-o", "StrictHostKeyChecking=yes",
                 "-o", f"ConnectTimeout={min(timeout, 15)}", "-p", str(jump["port"])]
        if jump.get("password"):
            proxy = ["env", "-u", "MWC_SSH_PASSWORD", "-u", "SSHPASS",
                     "SSH_ASKPASS=" + conn["jump_askpass"], "SSH_ASKPASS_REQUIRE=force",
                     "DISPLAY=mwcount:0"] + proxy
            proxy.extend(["-o", "PubkeyAuthentication=no", "-o", "PreferredAuthentications=password,keyboard-interactive"])
        else:
            proxy.extend(["-o", "BatchMode=yes"])
        if jump.get("key_path"):
            proxy.extend(["-o", "IdentitiesOnly=yes", "-i", jump["key_path"]])
        proxy.extend(["-W", "[%h]:%p", jump["user"] + "@" + jump["host"]])
        options.extend(["-o", "ProxyCommand=" + " ".join(shlex.quote(x) for x in proxy)])
    if not conn.get("password"):
        options += ["-o", "BatchMode=yes"]
    env = dict(os.environ)
    env.pop("SSH_ASKPASS", None)
    if jump and jump.get("password"):
        env["MWC_JUMP_PASSWORD"] = jump["password"]
    if conn.get("key_path"):
        options += ["-i", conn["key_path"], "-o", "IdentitiesOnly=yes"]
    elif conn.get("password"):
        options += ["-o", "PubkeyAuthentication=no", "-o", "PreferredAuthentications=password,keyboard-interactive"]
    cmd = (conn.get("wrapper") or []) + [SSH_BIN] + options + [f"{conn['user']}@{conn['host']}", remote]
    if conn.get("wrapper"):
        env["SSHPASS"] = conn["password"]
    if conn.get("askpass") and conn.get("password") and not conn.get("wrapper"):
        env["SSH_ASKPASS"] = conn["askpass"]
        env["SSH_ASKPASS_REQUIRE"] = "force"
        env["DISPLAY"] = env.get("DISPLAY") or "mwcount:0"
        env["MWC_SSH_PASSWORD"] = conn["password"]
    return _run(cmd, timeout + 30, env=env)


# ==================== 统计 ====================

# 按命名空间精确过滤，不根据 master、devops、system 等子串猜测业务归属。
SYSTEM_NS = set("""
kube-system kube-public kube-node-lease caas-system sisyphus-system middleware-operator
monitoring logging harbor-system cert-manager kube-prometheus-stack ingress-nginx
istio-system cattle-system kubeblocks-system velero
""".split())

ENGINE = {
    "MySQL": ("mysql", "mysqld", "mysql-server", "mysql-community-server", "percona-server"),
    "Redis": ("redis", "redis-server", "redis-cluster"),
    "PostgreSQL": ("postgres", "postgresql", "postgresql-repmgr", "spilo"),
    "Elasticsearch": ("elasticsearch",),
    "RocketMQ": ("rocketmq", "rocketmq-broker", "rocketmq-namesrv"),
    "ZooKeeper": ("zookeeper",),
    "Kafka": ("kafka", "kafka-broker"),
    "Nacos": ("nacos", "nacos-server"),
    "RabbitMQ": ("rabbitmq", "rabbitmq-server"),
    "MongoDB": ("mongo", "mongod", "mongodb", "percona-server-mongodb"),
}
OWNER = {
    "mysqlcluster": "MySQL", "innodbcluster": "MySQL", "rediscluster": "Redis",
    "redisfailover": "Redis", "redis": "Redis", "postgresql": "PostgreSQL",
    "escluster": "Elasticsearch", "elasticsearch": "Elasticsearch",
    "brokercluster": "RocketMQ", "zookeepercluster": "ZooKeeper",
    "kafkacluster": "Kafka", "kafka": "Kafka", "nacos": "Nacos",
    "rabbitmqcluster": "RabbitMQ", "mongodbcluster": "MongoDB",
    "mongodb": "MongoDB", "mongodbcommunity": "MongoDB", "perconaservermongodb": "MongoDB",
}
AUX = re.compile(r"(?:^|-)(?:operator|exporter|manager|dashboard|metrics|console|backup|proxy|sentinel|cruise-control|canary|kafka-ui|kafka-connect|kafka-bridge)(?:-|$)")
WORKLOAD_FIELDS = (
    ".metadata.namespace", ".metadata.name", '.metadata.ownerReferences[?(@.controller==true)].kind',
    '.metadata.ownerReferences[?(@.controller==true)].name', ".spec.replicas", ".status.readyReplicas",
    ".spec.template.spec.containers[*].image", ".spec.template.spec.containers[*].name",
    ".metadata.generation", ".status.observedGeneration",
)


def workload_rows(target, resource, ns, timeout):
    """kubectl 只回传识别字段，避免逐 Pod 查状态或带回环境变量。"""
    if target.get("api"):
        scope = "/namespaces/" + urllib.parse.quote(ns, safe="") if ns else ""
        code, body = _api_request(target, "/apis/apps/v1" + scope + "/" + resource, timeout)
        if code != 200:
            raise ValueError(f"HTTP {code}")
        for obj in json.loads(body)["items"]:
            meta, spec, status = obj["metadata"], obj["spec"], obj.get("status") or {}
            owner = next((r for r in meta.get("ownerReferences") or [] if r.get("controller")), {})
            containers = spec["template"]["spec"]["containers"]
            yield (meta["namespace"], meta["name"], owner.get("kind", ""), owner.get("name", ""),
                   str(spec.get("replicas", 1)), str(status.get("readyReplicas", 0)),
                   " ".join(c["image"] for c in containers), " ".join(c["name"] for c in containers),
                   str(meta.get("generation", "")), str(status.get("observedGeneration", "")))
        return
    fields = r'{"\t"}'.join("{" + f + "}" for f in WORKLOAD_FIELDS)
    projection = 'jsonpath={range .items[*]}' + fields + r'{"\n"}{end}'
    args = _base_args(target) + ["get", resource + ".apps"] + (["-n", ns] if ns else ["-A"])
    code, out, err = _run_kubectl(target, args + ["-o", projection, f"--request-timeout={timeout}s"], timeout+10)
    if code:
        raise ValueError(_first_line(err) or "查询失败")
    for line in out.splitlines():
        row = line.split("\t")
        if len(row) != len(WORKLOAD_FIELDS) or not row[0] or not row[1]:
            raise ValueError("工作负载返回格式异常")
        yield row


def classify_workload(row, crs):
    ns, name, kind, owner, _, _, images, containers, _, _ = row
    # 先找控制器；其次按同命名空间的 CR 名和常见角色后缀关联。
    engine = OWNER.get(kind.lower())
    suffix = re.sub(r"-(?:rs\d+|broker(?:-\d+)?|namesrv|server|kafka|master|replica|slave|redis|rabbitmq|es-[a-z0-9-]+)$", "", name)
    if AUX.search(name[len(owner):] if owner and name.startswith(owner + "-") else name):
        return None
    if engine and owner:
        return engine, owner
    by_name = [t for t in crs if owner and (ns, owner) in crs[t]]
    if len(by_name) == 1:
        return by_name[0], owner
    image_names = {i.rsplit("/", 1)[-1].split("@")[0].split(":")[0].lower() for i in images.split()}
    candidates = [t for t, aliases in ENGINE.items() if image_names.intersection(aliases)]
    if not candidates:
        candidates = [t for t, aliases in ENGINE.items() if set(containers.split()).intersection(aliases)]
    if not candidates and (re.fullmatch(r"mongodb-.+-rs\d+", name) or name == "mongodb-deployment"):
        candidates = ["MongoDB"]
    if len(candidates) != 1:
        return None
    engine = candidates[0]
    if (ns, name) in crs[engine]:
        return engine, name
    if (ns, suffix) in crs[engine]:
        return engine, suffix
    if engine == "MongoDB":
        return engine, re.sub(r"-rs\d+$", "", name)
    if engine == "Kafka":
        return engine, re.sub(r"-(?:broker|kafka)$", "", name)
    if engine == "Redis":
        return engine, re.sub(r"-(?:master|replicas?|slave|redis)$", "", name)
    if engine == "RocketMQ":
        return engine, re.sub(r"-(?:broker(?:-[a-z0-9]+)?|namesrv|nameserver)$", "", name)
    return engine, name


def merge_inventory(results, workloads, failures):
    exclude = (SYSTEM_NS | set(_split(_param("exclude_namespaces")))) - set(_split(_param("business_namespaces")))
    exclude_instances = set(_split(_param("exclude_instances")))
    crs = {name: {} for name, _ in MIDDLEWARE_TYPES}
    notes = {name: list(failures) for name in crs}
    records, excluded = {}, set()
    def add(engine, ns, name, source, replica=None):
        if ns in exclude or ns + "/" + name in exclude_instances:
            reason = "系统命名空间" if ns in exclude else "指定排除实例"
            excluded.add((ns, engine, name, source, reason))
            return
        item = records.setdefault((engine, ns, name), {"sources": set(), "replicas": []})
        item["sources"].add(source)
        if replica is not None:
            item["replicas"].append(replica)

    components = []
    for (engine, group, resource, instance), (status, items, message) in results.items():
        if status == "missing":
            continue
        source = resource + "." + group
        if status != "ok":
            notes[engine].append(source + ": " + message)
            continue
        for ns, name in items:
            if not instance:
                components.append((ns, name, source))
                continue
            crs[engine][ns, name] = True
            add(engine, ns, name, source)
    for resource, row in workloads:
        ns, name, _, _, desired, ready, _, _, generation, observed = row
        match = classify_workload(row, crs)
        if not match:
            if AUX.search(name) and any(x in name.lower() for x in ("mongo", "kafka", "mysql", "redis", "nacos", "rabbit", "rocket", "postgres", "zookeeper", "elastic")):
                excluded.add((ns, "-", name, resource, "辅助组件"))
            continue
        engine, instance = match
        known = desired.isdigit() and (not ready or ready.isdigit()) and (not generation or generation == observed)
        replica = (int(ready or 0), int(desired)) if known else None
        add(engine, ns, instance, resource + "/" + name, replica or (None, None))
    for ns, name, source in components:
        # 组件数量不等于实例数量，没有明确实例归属时仅列出待核对。
        if not any(t == "RocketMQ" and space == ns for t, space, _ in records):
            excluded.add((ns, "RocketMQ", name, source, "系统命名空间" if ns in exclude else "仅组件，实例归属待核对"))
            if ns not in exclude:
                notes["RocketMQ"].append(ns + " 只有组件级资源")
    types, inventory = [], []
    for engine, _ in MIDDLEWARE_TYPES:
        entries, sources = [], set()
        states = {"就绪": 0, "未就绪": 0, "未知": 0}
        for (t, ns, name), item in sorted(records.items()):
            if t != engine:
                continue
            entries.append(ns + "/" + name)
            reps = item["replicas"]
            state = "就绪"
            if failures or not reps or any(d is None for _, d in reps):
                state = "未知"
            if any(d is not None and (d == 0 or r < d) for r, d in reps):
                state = "未就绪"
            states[state] += 1
            ratio = " + ".join(f"{r}/{d}" if d is not None else "未知" for r, d in reps)
            sources.update(x.split("/")[0] for x in item["sources"])
            inventory.append([engine, ns, name, state, ratio or "-", "; ".join(sorted(item["sources"]))])
        types.append(dict(name=engine, partial=bool(notes[engine]), count=len(entries),
                          sources="; ".join(sorted(sources) + notes[engine]), instances="; ".join(entries), states=states))
    return types, inventory, sorted(excluded)


def collect_cluster(target, namespaces, timeout):
    """统计单个集群，返回 dict(label, error, types, total)。"""
    ok, error = check_cluster(target, timeout)
    if not ok:
        return {"label": target["label"], "error": error, "types": [], "total": 0}

    if target.get("ssh"):
        code, out, _ = _run_kubectl(target, _base_args(target) + [
            "api-resources", "--verbs=list", "-o", "name", f"--request-timeout={timeout}s"], timeout + 10)
        if not code and "namespaces" in out.splitlines():
            target["resources"] = set(out.splitlines())
    sources = []
    for type_name, crds in MIDDLEWARE_TYPES:
        for group, resource, is_instance in crds:
            sources.append((type_name, group, resource, is_instance))

    results = {}
    with ThreadPoolExecutor(max_workers=MAX_WORKERS) as pool:
        futures = {
            pool.submit(fetch_cr, target, group, resource, namespaces, timeout): (type_name, group, resource, is_instance)
            for type_name, group, resource, is_instance in sources
        }
        for future, key in futures.items():
            status, items, message = future.result()
            results[key] = (status, items, message)

    workloads, failures = [], []
    for resource in ("statefulsets", "deployments"):
        for ns in sorted(set(namespaces)) or [""]:
            try:
                workloads.extend((resource, row) for row in workload_rows(target, resource, ns, timeout))
            except (ValueError, ApiUnreachable, KeyError, TypeError) as exc:
                failures.append(f"{resource}/{ns or '*'}: {exc}")
    rows, inventory, excluded = merge_inventory(results, workloads, failures)
    return dict(label=target["label"], error="", types=rows, total=len(inventory),
                inventory=inventory, excluded=excluded)


# ==================== 输出 ====================

def _width(text):
    return sum(2 if unicodedata.east_asian_width(ch) in "WF" else 1 for ch in str(text))


def _pad(text, width):
    text = str(text)
    return text + " " * max(0, width - _width(text))


def print_table(title, header, rows):
    widths = [_width(col) for col in header]
    for row in rows:
        for index, cell in enumerate(row):
            widths[index] = max(widths[index], _width(cell))
    line = "-+-".join("-" * width for width in widths)
    print(f"\n{title}")
    print(" | ".join(_pad(col, widths[index]) for index, col in enumerate(header)))
    print(line)
    for row in rows:
        print(" | ".join(_pad(cell, widths[index]) for index, cell in enumerate(row)))


def identify(target, timeout):
    if target.get("discovery_error"):
        return "", target["discovery_error"]
    try:
        if target.get("api"):
            code, body = _api_request(target, "/api/v1/namespaces/kube-system", timeout)
            if code != 200:
                return "", f"kube-system UID 查询失败 HTTP {code}"
            uid = json.loads(body)["metadata"]["uid"]
        else:
            code, out, err = _run_kubectl(target, _base_args(target) + [
                "get", "namespace", "kube-system", "-o", "jsonpath={.metadata.uid}",
                f"--request-timeout={timeout}s"], timeout + 10)
            if code != 0:
                return "", _first_line(err) or "无法读取 kube-system UID"
            uid = out.strip()
        if not isinstance(uid, str) or not re.fullmatch("[a-zA-Z0-9_-]+", uid):
            return "", "无效 kube-system UID"
        return uid, ""
    except (ApiUnreachable, ValueError, KeyError, TypeError, OSError):
        return "", "读取 kube-system UID 失败"


def collect_all(targets, namespaces, timeout):
    groups, audit = {}, []
    with ThreadPoolExecutor(max_workers=4) as pool:
        identities = list(pool.map(lambda t: identify(t, timeout), targets))
    for target, (uid, error) in zip(targets, identities):
        conn = target.get("ssh") or {}
        route = (conn.get("jump") or {}).get("host") or ("直连" if conn else "本地")
        entry = [target["label"], route, uid, "失败" if error else "同集群备用", error]
        audit.append(entry)
        if uid:
            groups.setdefault(uid, []).append((target, entry))
        else:
            print(f"[失败] {target['label']} 无法确认集群身份，未计入：{error}")

    def collect_group(pair):
        uid, members = pair
        best = picked = None
        for target, entry in members:
            print(f"正在统计 {target['label']}", flush=True)
            try:
                result = collect_cluster(target, namespaces, timeout)
            except (ApiUnreachable, OSError, ValueError, TypeError, KeyError):
                entry[3:] = ["失败", "资源查询异常"]
                continue
            if result["error"]:
                entry[3:] = ["失败", result["error"]]
                continue
            errors = sum(row["partial"] for row in result["types"])
            entry[3:] = ["部分数据", f"{errors} 类查询不完整"]
            if best is None or errors < best["errors"]:
                result.update(uid=uid, errors=errors)
                best, picked = result, entry
            if not errors:
                break
        if picked is not None:
            picked[3:] = ["计入（部分）" if best["errors"] else "计入", picked[4] if best["errors"] else ""]
        return best

    with ThreadPoolExecutor(max_workers=3) as pool:
        clusters = [c for c in pool.map(collect_group, groups.items()) if c]
    incomplete = any(not uid for uid, _ in identities) or len(clusters) < len(groups) or any(
        c["errors"] for c in clusters)
    return clusters, audit, incomplete


def csv_report(path, rows):
    def cell(v):
        if isinstance(v, str) and v.lstrip().startswith(("=", "+", "-", "@")):
            return "'" + v
        return v
    with open(path, "w", newline="", encoding="utf-8-sig") as handle:
        csv.writer(handle).writerows([cell(x) for x in row] for row in rows)


def main():
    print("=" * 72)
    print("业务中间件数量统计 v1.3.0（多集群汇总，只读）")
    print(f"统计时间：{datetime.now().strftime('%Y-%m-%d %H:%M:%S')}")
    print("=" * 72)

    global KUBECTL_BIN, SSH_BIN
    KUBECTL_BIN = shutil.which("kubectl") or ""

    ssh_hosts = _param("ssh_hosts", "ssh_host", default="")
    master_file = _param("master_file")
    if not master_file and ssh_hosts.lower().endswith(".csv"):
        master_file = ssh_hosts
    ssh_conns = []
    remote_kubeconfig = ""
    if ssh_hosts or master_file:
        SSH_BIN = shutil.which("ssh") or ""
        if not SSH_BIN:
            print("[错误] 未找到 ssh 命令，无法通过 SSH 远端执行。请在运行脚本的机器上安装 openssh 客户端")
            print("       （CentOS/RHEL: yum install -y openssh-clients；Debian/Ubuntu: apt-get install -y openssh-client），")
            print("       或改用参数 kubeconfig_content 直接粘贴 kubeconfig 内容")
            return 1
        try:
            ssh_port = int(_param("ssh_port", default="22") or 22)
        except ValueError:
            ssh_port = 22
        ssh_password = _param("ssh_password", "ssh_pass", default="")
        ssh_key = _param("ssh_key", "ssh_private_key", default="")
        key_path = _write_ssh_key(ssh_key) if ssh_key.strip() else os.path.expanduser(_param("ssh_key_path", default=""))
        if key_path and not os.path.exists(key_path):
            print(f"[错误] SSH 私钥文件不存在：{key_path}")
            return 1
        try:
            user = _param("ssh_user", default="root")
            hosts = (load_masters(master_file, user, ssh_port) if master_file else
                     _parse_ssh_hosts(ssh_hosts, user, ssh_port))
            ssh_conns = _build_ssh_conns(hosts, ssh_password, key_path)
        except (OSError, ValueError, csv.Error) as exc:
            print(f"[错误] 无法读取 Master 清单：{exc}")
            return 1
        remote_kubeconfig = _param("ssh_kubeconfig", "remote_kubeconfig", default="")
        mode = "通过 SSH 在远端主机执行 kubectl"
    else:
        mode = "kubectl" if KUBECTL_BIN else "kubeconfig 直连 Kubernetes API（未安装 kubectl）"
    print(f"查询方式：{mode}")
    if ssh_conns:
        print(f"Master 入口 {len(ssh_conns)} 个，其中经部署机跳转 {sum(bool(c.get('jump')) for c in ssh_conns)} 个")

    kubeconfigs = _split(_param("kubeconfigs", "kubeconfig", default=""))
    inline = _param("kubeconfig_content", "kubeconfig_inline", default="")
    inline_used = False
    if inline.strip() and not ssh_conns:
        # 参数里直接粘贴 kubeconfig 内容：落到仅本人可读的临时文件，退出时自动删除
        inline_path = _write_inline_kubeconfig(inline)
        kubeconfigs = [inline_path] + [path for path in kubeconfigs if path != inline_path]
        inline_used = True
    namespaces = _split(_param("namespaces", "namespace", default=""))
    output = _param("output", "output_file", default=DEFAULT_OUTPUT) or DEFAULT_OUTPUT
    try:
        timeout = max(5, int(_param("timeout", default=str(DEFAULT_TIMEOUT)) or DEFAULT_TIMEOUT))
    except ValueError:
        timeout = DEFAULT_TIMEOUT

    if ssh_conns:
        print(f"远端 kubeconfig：{remote_kubeconfig or '远端默认 ~/.kube/config（统计其中全部 context）'}")
    elif inline_used:
        print(f"kubeconfig：来自参数 kubeconfig_content 的内联内容{' + ' + str(len(kubeconfigs) - 1) + ' 个路径' if len(kubeconfigs) > 1 else ''}")
    else:
        print(f"kubeconfig：{', '.join(kubeconfigs) if kubeconfigs else '默认 kubeconfig 的全部 context'}")
    print("默认排除系统空间：" + ", ".join(sorted(SYSTEM_NS)))
    print(f"命名空间：{', '.join(namespaces) if namespaces else '全部'}")
    print(f"单次请求超时：{timeout}s")

    targets = build_targets(kubeconfigs, ssh_conns, remote_kubeconfig)
    if not targets:
        print("[错误] 没有可用的集群。请选择以下任一方式：")
        print("       1) 填写 ssh_hosts（如 root@10.0.0.1 或 root@10.0.0.1:22，多个用 , 分隔），在远端主机上执行 kubectl")
        print("       2) 把 kubeconfig 内容直接粘贴到参数 kubeconfig_content 中")
        print("       3) 填写 kubeconfigs（kubeconfig 文件路径，多个用 , 分隔）")
        return 1
    print(f"待核对入口 {len(targets)} 个，按 kube-system UID 去重")
    clusters, audit, incomplete = collect_all(targets, namespaces, timeout)
    print_table("入口核对", ["Master / context", "路径", "UID", "状态", "说明"], audit)
    print(f"成功取得数据的独立集群 {len(clusters)} 个")
    heading = ["集群 / Master"] + [name for name, _ in MIDDLEWARE_TYPES] + ["已部署", "就绪", "未就绪", "未知"]
    states = ["就绪", "未就绪", "未知"]
    inventory = [["集群", "类型", "命名空间", "实例", "状态", "就绪/期望", "依据", "集群 UID"]]
    excluded = [["集群", "命名空间", "类型", "名称", "来源", "排除原因", "集群 UID"]]
    by_type = [[0, 0, 0] for _ in MIDDLEWARE_TYPES]
    matrix = []
    details = [["集群", "中间件类型", "已部署", "来源", "实例清单", "采集状态", "集群 UID"] + states]
    totals = [0] * len(MIDDLEWARE_TYPES)
    for c in clusters:
        counts, cluster_states = [], [0, 0, 0]
        inventory.extend([c["label"], *item, c["uid"]] for item in c["inventory"])
        excluded.extend([c["label"], *item, c["uid"]] for item in c["excluded"])
        for i, row in enumerate(c["types"]):
            totals[i] += row["count"]
            values = [row["states"][k] for k in states]
            for j, v in enumerate(values):
                by_type[i][j] += v
                cluster_states[j] += v
            counts.append(str(row["count"]) + ("*" if row["partial"] else ""))
            details.append([c["label"], row["name"], row["count"], row["sources"], row["instances"],
                            "不完整" if row["partial"] else "完成", c["uid"]] + values)
        matrix.append([c["label"]] + counts + [c["total"]] + cluster_states)
        details.append([c["label"], "合计", c["total"], "", "", "不完整" if c["errors"] else "完成", c["uid"]] + cluster_states)
    if clusters:
        label = "已获取小计" if incomplete else "全部集群"
        overall = [sum(col) for col in zip(*by_type)]
        matrix.append([label] + totals + [sum(totals)] + overall)
        for name, count, values in zip(heading[1:], totals + [sum(totals)], by_type + [overall]):
            details.append([label, name, count, "", "", "不完整" if incomplete else "完成", ""] + values)
        print_table("业务实例（已部署 = 就绪 + 未就绪 + 未知）", heading, matrix)
        print_table("按类型统计", ["中间件", "已部署"] + states,
                    [[name, count] + values for (name, _), count, values in zip(MIDDLEWARE_TYPES, totals, by_type)])
        print("系统及辅助资源排除明细见 middleware_excluded.csv，副本就绪不代表业务连接可用")
    if incomplete:
        print("[警告] 入口或资源查询不完整，* 表示部分数据，不能将缺失值当作真实零值")
    if os.path.basename(output) != output or not output.lower().endswith(".csv") or output in (
            "middleware_summary.csv", "middleware_masters.csv", "middleware_instances.csv", "middleware_excluded.csv"):
        print("[错误] output 请填写独立的 CSV 文件名")
        return 1
    try:
        csv_report(output, details)
        csv_report("middleware_instances.csv", inventory)
        csv_report("middleware_excluded.csv", excluded)
        csv_report("middleware_summary.csv", [heading] + matrix)
        csv_report("middleware_masters.csv", [["Master / context", "路径", "集群 UID", "状态", "说明"]] + audit)
    except OSError as exc:
        print(f"[错误] CSV 写入失败：{exc}")
        return 1
    print(f"已生成 {output}、middleware_summary.csv、middleware_masters.csv、middleware_instances.csv、middleware_excluded.csv")
    return 2 if incomplete else 0


if __name__ == "__main__":
    sys.exit(main())
