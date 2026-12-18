#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
pkg=$PWD
sha256sum --quiet -c package.sha256
from=old
to=new
case ${1:-} in
  rollback) from=new; to=old ;;
  check|'') ;;
  *) exit 2 ;;
esac
roots=()
for root in /usr/share/nginx/html /usr/local/nginx/html; do
  cmp -s "$root/index.html" "$from/index.html" || continue
  if [[ -s retained.sha256 ]]; then
    (cd "$root" && sha256sum --quiet -c "$pkg/retained.sha256")
  fi
  if [[ $to == new ]]; then
    for file in new/assets/*; do
      [[ -f $file ]] || continue
      dest="$root/assets/${file##*/}"
      if [[ -e $dest ]] && ! cmp -s "$file" "$dest"; then
        echo "存在同名不同内容的文件 $dest，已停止" >&2
        exit 1
      fi
    done
  fi
  roots+=("$root")
done
if [[ ${#roots[@]} == 0 ]]; then
  echo '未找到与补丁基线匹配的 Nginx 首页，未更新。' >&2
  exit 1
fi
echo "已核对静态目录 ${roots[*]}"
[[ ${1:-} != check ]] || exit 0
for root in "${roots[@]}"; do
  if [[ $to == new && -s added.sha256 ]]; then
    for file in new/assets/*; do
      dest="$root/assets/${file##*/}"
      [[ -f $dest ]] && continue
      tmp=$(mktemp "$root/assets/.asset.XXXXXXXX")
      install -m 644 "$file" "$tmp"
      mv -f "$tmp" "$dest"
    done
    (cd "$root" && sha256sum --quiet -c "$pkg/added.sha256")
  fi
  # 旧资源保留，已打开的页面仍可懒加载。回退时仅切换入口。
  cmp "$root/index.html" "$from/index.html"
  tmp=$(mktemp "$root/.index.XXXXXXXX")
  install -m 644 "$to/index.html" "$tmp"
  mv -f "$tmp" "$root/index.html"
  echo "已切换 $root/index.html，请强制刷新浏览器"
done
