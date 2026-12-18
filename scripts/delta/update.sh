#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
pkg="$PWD"
bin=/opt/opshub/bin
if [[ $EUID != 0 || $(uname -m) != aarch64 ]]; then
  echo '请使用 root 在 Linux ARM64 执行' >&2
  exit 1
fi
exec 9>"$bin/.opshub-delta.lock"
flock -n 9 || { echo '已有更新正在运行'; exit 1; }
sha256sum --quiet -c package.sha256
check_base() {
  (cd "$bin" && sha256sum --quiet -c "$pkg/base.sha256") || {
    echo '后端基线不匹配，未更新。请核对原安装包。' >&2
    exit 1
  }
}
restart() {
  systemctl start opshub && sleep 3 && systemctl is-active --quiet opshub
}
rollback() {
  local root
  systemctl stop opshub || return 1
  cp -p "$backup/opshub" "$backup/previous" && mv -f "$backup/previous" "$bin/opshub" || return 1
  while IFS= read -r root; do
    cp -a "$backup/web$root/." "$root/" || return 1
  done < "$backup/roots"
  restart
}
if [[ ${1:-} == rollback ]]; then
  backup=${2:?请指定本次更新打印的备份目录}
  [[ $backup == "$bin"/.delta.* && -f $backup/roots ]]
  (cd "$backup" && sha256sum --quiet -c "$pkg/base.sha256")
  (cd "$bin" && sha256sum --quiet -c "$pkg/target.sha256")
  rollback
  echo '已恢复原版本'
  exit 0
fi
[[ $# == 0 || $1 == check ]] || exit 2
check_base
roots=()
for root in /usr/share/nginx/html /usr/local/nginx/html; do
  [[ -f "$root/index.html" ]] || continue
  if (cd "$root" && sha256sum --quiet -c "$pkg/index.sha256") 2>/dev/null; then
    if [[ -s retained.sha256 ]]; then
      (cd "$root" && sha256sum --quiet -c "$pkg/retained.sha256")
    fi
    roots+=("$root")
  fi
done
if [[ -s changed && ${#roots[@]} == 0 ]]; then
  echo '未找到匹配旧版的前端，未停服。请核对 Nginx 根目录和首页。' >&2
  exit 1
fi
backup=$(mktemp -d "$bin/.delta.XXXXXXXX")
active=0
finish() {
  local rc=$?
  trap - EXIT INT TERM
  if [[ $active == 1 ]]; then
    echo "升级中断，正在恢复 $backup" >&2
    rollback || echo "自动恢复失败，请检查备份 $backup 和服务状态" >&2
  fi
  rm -f "$backup/restore" "$backup/new/opshub"
  if [[ ! -e $backup/opshub ]]; then
    rmdir "$backup/new" "$backup" 2>/dev/null || true
  fi
  exit "$rc"
}
trap finish EXIT
trap 'exit 130' INT TERM
mkdir "$backup/new"
install -m 700 restore "$backup/restore"
"$backup/restore" apply "$bin/opshub" backend.diff "$backup/new/opshub"
(cd "$backup/new" && sha256sum --quiet -c "$pkg/target.sha256")
chmod 755 "$backup/new/opshub"
echo '后端还原及前端基线校验通过'
if [[ ${1:-} == check ]]; then exit 0; fi
systemctl is-active --quiet opshub
ln "$bin/opshub" "$backup/opshub" || cp -p "$bin/opshub" "$backup/opshub"
: > "$backup/roots"
for root in "${roots[@]}"; do
  echo "$root" >> "$backup/roots"
  mkdir -p "$backup/web$root"
  while IFS= read -r file; do
    if [[ -f "$root/$file" ]]; then
      mkdir -p "$backup/web$root/$(dirname "$file")"
      cp -p "$root/$file" "$backup/web$root/$file"
    fi
  done < changed
done
echo "回滚命令 sudo bash '$pkg/update.sh' rollback '$backup'"
active=1
systemctl stop opshub
mv -f "$backup/new/opshub" "$bin/opshub"
for root in "${roots[@]}"; do
  while IFS= read -r file; do
    install -D -m 644 "web/$file" "$root/$file"
    cmp -s "web/$file" "$root/$file"
  done < changed
done
restart
active=0
echo '更新完成，服务已运行。请按 Ctrl + F5 刷新。'
