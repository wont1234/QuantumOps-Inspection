# 由 Go 注入 mode、expected、migrate、specs。禁止拼接任意路径或外部命令。
set -Eeuo pipefail
export LC_ALL=C
export PATH=/usr/sbin:/usr/bin:/sbin:/bin
umask 022
phase=环境检查
pending=0
tmp=
on_exit(){
 local rc=$?
 if ((rc!=0)); then
   printf 'FAIL|%s失败，停止后续操作。请核对磁盘和 fstab 后再预检\n' "$phase"
   if ((pending)); then echo 'BLOCK|停服或迁移尚未完成，请人工确认挂载、源数据和服务状态'; fi
 fi
 if [[ -n $tmp && -f $tmp ]]; then rm -f -- "$tmp"; fi
}
trap on_exit EXIT
die(){ phase=$1; exit 1; }
blocked=0
block(){ printf 'BLOCK|%s\n' "$*"; blocked=1; action=拦截; detail=$*; }
warn(){ printf 'WARN|%s\n' "$*"; }
step(){ phase=$1; printf 'STEP|%s\n' "$phase"; }
[[ $EUID == 0 ]] || die '需要 root 权限，身份检查'
for c in awk blkid cat cp date df find findmnt flock grep hostname lsblk lvs mkdir mkfs.xfs mktemp mount mv pvcreate pvs readlink realpath rm rmdir sha256sum stat systemctl systemd-escape sync umount vgcreate vgs lvcreate wipefs; do
 command -v "$c" >/dev/null || block "缺少命令 $c"
done
if [[ $mode == apply ]];then
 exec 9>/run/lock/stratos-disk.lock
 flock -n 9 || die '节点已有分盘任务，获取锁'
fi
[[ -f /etc/fstab && ! -L /etc/fstab ]] || die 'fstab 文件检查'
boot=$(cat /proc/sys/kernel/random/boot_id)
printf 'HOST|%s|%s\n' "$(hostname)" "$boot"
rootdev=$(findmnt -nro SOURCE -T /)
rootdev=${rootdev%%\[*}
[[ -b $rootdev ]] || block '根设备无法解析，不能确认系统盘'
roots=$(lsblk -snro KNAME "$rootdev") || die '系统盘识别'
inventory=$(lsblk -dbnro KNAME,SIZE,TYPE,RO)
while read -r d size kind ro;do
 [[ $kind == disk ]] || continue
 label=待核验
 if grep -Fxq "$d" <<< "$roots";then label=系统盘
 elif [[ $ro != 0 ]];then label=只读
 elif [[ $(lsblk -nro KNAME "/dev/$d") != "$d" ]];then label=有子设备
 elif [[ -n $(lsblk -dnro FSTYPE,MOUNTPOINT "/dev/$d" | awk 'NF') ]];then label=已有签名或挂载
 fi
 serial=$(lsblk -dnro SERIAL "/dev/$d" 2>/dev/null || :)
 printf 'DISK|%s|%s|%s|%s\n' "$d" "$size" "$label" "$serial"
done <<< "$inventory"
phase=LVM清单读取
pvlist=$(pvs --noheadings --separator : -o pv_name,vg_name,pv_uuid | awk '{$1=$1;print}')
vglist=$(vgs --noheadings -o vg_name | awk '{print $1}')
lvlist=$(lvs --noheadings --separator : -o vg_name,lv_name,lv_uuid | awk '{$1=$1;print}')
mounts=$(findmnt -rn -o TARGET)
tabsha=$(sha256sum /etc/fstab)
evidence="$(hostname) $boot $rootdev $roots $tabsha"
swaps=$(cat /proc/swaps)
[[ -n $swaps ]] || die '交换设备检查'
root_used=$(df -P / | awk 'NR==2{gsub(/%/,"",$5);print $5}')
if [[ ! $root_used =~ ^[0-9]+$ ]] || ((root_used>=90));then block "系统盘使用率异常 ($root_used%)，请先核实"
elif ((root_used>=75));then warn "系统盘已用 $root_used%";fi
actions=()
declare -A identities=()
identity(){
 local attr sys
 attr=$(lsblk -dbnro TYPE,RO,SIZE,MAJ:MIN,SERIAL,WWN "$1") || return 1
 sys=$(readlink -f "/sys/class/block/${1##*/}") || return 1
 printf '%s:%s' "$attr" "$sys"
}
haschildren(){ awk -v p="$1/" 'index($0,p)==1{m=1}END{exit !m}' <<< "$2"; }
has_shims(){
 local f comm
 for f in /proc/[0-9]*/comm;do
   IFS= read -r comm 2>/dev/null < "$f" || continue
   if [[ $comm == containerd-shim* ]];then return 0;fi
 done
 return 1
}
clean=()
changed=0
migrating=0
# 不用 mount -a，避免挂载无关卷。
mounted(){ findmnt -rn -M "$1" -o SOURCE; }
same(){ [[ -b $1 && -b $2 && $1 -ef $2 ]]; }
nonempty(){ local first; first=$(find "$1" -mindepth 1 -maxdepth 1 -print -quit) || die '读取源目录'; [[ -n $first ]]; }
uuidof(){ blkid -c /dev/null -s UUID -o value "$1"; }
specok(){
 local src=$1 dev=$2 uuid=$3
 [[ $src == "UUID=$uuid" ]] || same "$src" "$dev"
}
# 只有完全空白的整盘才允许初始化，不能根据 /dev 名称猜测用途。
blank(){
 local disk=$1 out rc
 reason='lsblk 读取子设备失败'
 out=$(lsblk -nro KNAME "$disk") || return 1
 [[ $out == "${disk##*/}" ]] || { reason='存在分区或其他子设备';return 1; }
 # wipefs 的 -o 是偏移量。使用完整选项名，旧版本仅做只读列表检查。
 reason='wipefs 无法读取签名，请核对 util-linux 版本和设备权限'
 if wipefs --help | grep -F -- '--output' >/dev/null;then
   out=$(wipefs --no-act --noheadings --output TYPE "$disk") || return 1
 else
   out=$(wipefs --no-act "$disk") || return 1
 fi
 [[ -z $out ]] || { reason='wipefs 检出磁盘签名，请核实磁盘用途';return 1; }
 if blkid -p -c /dev/null "$disk" >/dev/null 2>&1;then reason='blkid 检出设备签名';return 1;else rc=$?;fi
 [[ $rc == 2 ]] || { reason="blkid 探测异常（退出码 $rc）";return 1; }
 reason='lsblk 读取挂载点失败'
 out=$(lsblk -dnro MOUNTPOINT "$disk") || return 1
 [[ -z $out ]] || { reason='磁盘已挂载';return 1; }
 if compgen -G "/sys/class/block/${disk##*/}/holders/*" >/dev/null;then reason='磁盘正被其他块设备占用';return 1;fi
 reason='磁盘正在用作交换空间'
 ! grep -Fq "$disk " <<< "$swaps"
}
check_slot(){
 local disk="/dev/$d" dev="/dev/$vg/$lv" src uuid fs used existing fline opt type mp rest cloud
 local opts unit attr members pv current lvs_in size bytes
 action=保留; detail=配置一致
 [[ -b $disk && ! -L $disk ]] || { block "$disk 不存在或不是物理设备"; return; }
 attr=$(identity "$disk")
 identities[$d]=$attr
 evidence+=";$disk:$attr"
 [[ $attr == "disk 0 "* ]] || { block "$disk 不是可写整盘"; return; }
 if grep -Fxq "$d" <<< "$roots"; then block "$disk 是系统盘";return;fi
 pv=$(awk -F: -v x="$disk" '$1==x{print}' <<< "$pvlist")
 members=$(awk -F: -v g="$vg" '$2==g{print $1}' <<< "$pvlist")
 current=$(awk -F: '{print $2}' <<< "$pv")
 lvs_in=$(awk -F: -v g="$vg" '$1==g{print}' <<< "$lvlist")
 evidence+=";$pv:$members:$lvs_in"
 if [[ -n $pv && $current != "$vg" ]];then block "$disk 已是其他或未归属的 PV，禁止接管";return;fi
 if [[ -z $pv ]];then
   if grep -Fxq "$vg" <<< "$vglist";then block "$vg 已存在于其他设备";return;fi
   blank "$disk" || { block "$disk $reason";return; }
   if [[ -n $lv ]];then
     size=$(lsblk -dbnro SIZE "$disk")
     if [[ ! $size =~ ^[0-9]+$ ]] || ((size<536870912));then block "$disk 不足 512 MiB，不能创建 XFS";return;fi
   fi
   action=新建; detail='初始化 PV、VG'
 elif [[ $members != "$disk" ]];then block "$vg 不是指定单盘卷组";return
 fi
 cloud="/dev/disk/by-id/virtio-UCLOUD_DISK_${d^^}"
 while read -r src mp type opt rest;do
   [[ -n $src && $src != '#'* ]] || continue
   if [[ $src == "$cloud" && $type == auto && ,$opt, == *,comment=cloudconfig,* ]];then
     if [[ -e $src ]] && ! same "$src" "$disk";then block "$src 指向其他磁盘";return;fi
     clean+=("$src");warn "备份后移除 $src 的 cloudconfig 自动挂载项";changed=1
     evidence+=";cloud:$src"
   elif [[ $src == "$disk" ]] || same "$src" "$disk";then block "$disk 已被 fstab 引用";return
   fi
 done < /etc/fstab
 if [[ -z $lv ]];then detail='仅卷组，不创建 LV 或文件系统';return;fi
 [[ $(realpath -m "$path") == "$path" && ( ! -e $path || -d $path ) ]] || { block "$path 路径重定向或不是目录";return; }
 fline=$(awk -v p="$path" '$1!~/^#/ && $2==p{print $1":"$3}' /etc/fstab)
 if awk -v p="$path" '$1!~/^#/ && $2==p && index(","$4",",",noauto,"){m=1}END{exit !m}' /etc/fstab;then block "$path 设置了 noauto，请先核实启动挂载";return;fi
 if [[ $action == 保留 ]];then
   [[ $lvs_in == "$vg:$lv:"* && $lvs_in != *$'\n'* && -b $dev ]] || { block "$vg 存在但 LV 缺失或布局不同，需人工核对";return; }
   fs=$(blkid -c /dev/null -s TYPE -o value "$dev") || { block "$dev 无有效文件系统，禁止自动重格式化";return; }
   [[ $fs == xfs ]] || { block "$dev 文件系统不是 XFS";return; }
   uuid=$(uuidof "$dev") || { block "$dev 无 UUID";return; }
   evidence+=";$uuid"
   while read -r src mp rest;do
     [[ -n $src && $src != '#'* && $mp != "$path" ]] || continue
     if specok "$src" "$dev" "$uuid";then block "$dev 已被其他 fstab 挂载点引用";return;fi
   done < /etc/fstab
   if awk -v p="$path" '$1!~/^#/ && $2==p && index(","$4",",",ro,"){m=1}END{exit !m}' /etc/fstab;then block "$path 的 fstab 指定只读 ro";return;fi
   if [[ -n $fline ]];then
     [[ $fline != *$'\n'* && ${fline##*:} == xfs ]] && specok "${fline%:*}" "$dev" "$uuid" || { block "$path 的 fstab 与目标 LV 不一致";return; }
   else action=补挂载;detail='补充 UUID 持久挂载';fi
   if src=$(mounted "$path");then
     same "$src" "$dev" || { block "$path 由其他设备占用";return; }
     opts=$(findmnt -rn -M "$path" -o OPTIONS) || { block "$path 无法读取挂载选项";return; }
     [[ ,$opts, == *,rw,* && ,$opts, != *,ro,* && $opts != *$'\n'* ]] || { block "$path 文件系统只读或挂载选项异常";return; }
     unit=$(systemd-escape --path --suffix=mount "$path") || { block "$path 挂载单元解析失败";return; }
     systemctl is-active --quiet "$unit" || { block "$unit 挂载单元未激活";return; }
     detail='挂载 active · XFS 读写 rw'
     used=$(df -P "$path" | awk 'NR==2{gsub(/%/,"",$5);print $5}')
     if [[ $used =~ ^[0-9]+$ ]] && ((used>=90)); then block "$path 已用 $used%，请先处理容量风险"; elif [[ $used =~ ^[0-9]+$ ]] && ((used>=75));then warn "$path 已用 $used%";fi
     evidence+=";mounted";return
   fi
   if findmnt -rn -S "$dev" >/dev/null;then block "$dev 在其他位置使用";return;fi
   action=补挂载;detail='挂载既有 XFS，保留数据'
 else
   detail='PV → VG → LV 全部剩余空间 → XFS → UUID 挂载'
   if [[ -n $fline ]] || mounted "$path" >/dev/null;then block "$path 已有挂载或 fstab 项";return;fi
 fi
 if haschildren "$path" "$mounts";then block "$path 下存在子挂载，请先排空业务";return;fi
 if [[ -d $path ]] && nonempty "$path";then
   if [[ $action != 新建 || $migrate != true ]];then block "$path 非空，禁止覆盖或合并";return;fi
   command -v rsync >/dev/null || { block '缺少 rsync';return; }
   [[ -d /mnt && ! -L /mnt ]] || { block '缺少安全的 /mnt 临时挂载目录';return; }
   if [[ $vg == etcd-vg || $vg == apiserver-vg ]];then block "$path 已有控制面数据，请离线迁移后再操作";return;fi
   command -v du >/dev/null || { block '缺少 du';return; }
   bytes=$(du -sx -B1 "$path" | awk '{print $1}')
   if [[ ! $bytes =~ ^[0-9]+$ ]] || ((bytes>size*9/10));then block "$path 数据量超出目标盘的 90% 或无法估算";return;fi
   action=迁移;detail='停服后 rsync 到新卷，保留源目录';migrating=1
 fi
}
for row in "${specs[@]}";do
 IFS='|' read -r d vg lv path <<< "$row"
 phase="校验 $d"
 check_slot
 actions+=("$action")
 if [[ $action != 保留 ]];then changed=1;fi
 evidence+=";$row:$action"
 printf 'PLAN|%s|%s\n' "$action" "$detail"
done
# 检查非目标盘的危险项，不自动改动与本次计划无关的任何挂载。
while read -r src mp rest;do
 [[ $src == /dev/* || $src == UUID=* ]] || continue
 for x in "${clean[@]}";do if [[ $src == "$x" ]];then continue 2;fi;done
 while IFS=: read -r pv vg pv_id;do
   [[ -n $pv ]] || continue
   if [[ $src == "$pv" || ( -n $pv_id && $src == "UUID=$pv_id" ) ]] || same "$src" "$pv";then
     block "fstab 的 $mp 指向 LVM 物理卷 $pv，需人工核实"
   fi
 done <<< "$pvlist"
done < /etc/fstab
if ! awk '$1!~/^#/ && $1~/^UUID=/{if (++n[$1]>1) bad=1}END{exit bad}' /etc/fstab;then block 'fstab 中存在重复 UUID';fi
if ((migrating)) && [[ -f /etc/kubernetes/manifests/etcd.yaml || -f /etc/kubernetes/manifests/kube-apiserver.yaml ]];then block '控制面已部署，禁止在线迁移';fi
if ((migrating)) && has_shims;then block '仍有 containerd-shim 进程，请排空业务并确认容器停止后重试';fi
if ((blocked));then echo 'CHECK|已拦截';exit 0;fi
if ((changed));then echo 'CHECK|待配置'
else
 findmnt --verify --tab-file /etc/fstab >/dev/null || die 'fstab 复核'
 echo 'CHECK|通过'
fi
stamp=$(printf '%s' "$evidence" | sha256sum | awk '{print $1}')
echo "STAMP|$stamp"
[[ $mode == apply ]] || exit 0
[[ $expected == "$stamp" ]] || die '预检后设备、挂载、启动标识或 fstab 变化，校验'
((changed)) || exit 0

step '备份并验证 fstab'
backup="/etc/fstab.stratos.$(date +%Y%m%d%H%M%S).$$"
cp -a -- /etc/fstab "$backup"
echo "BACKUP|$backup"
tmp=$(mktemp /etc/.fstab.stratos.XXXXXXXX)
cp -a -- "$backup" "$tmp"
for src in "${clean[@]}";do
 awk -v x="$src" '!($1==x && $3=="auto" && index(","$4",",",comment=cloudconfig,"))' "$tmp" > "$tmp.filtered"
 cat "$tmp.filtered" > "$tmp"; rm -f -- "$tmp.filtered"
done
findmnt --verify --tab-file "$tmp" >/dev/null
# 先清除所选整盘遗留的 cloudconfig 条目，避免中途中断后重启触发自动初始化。
if ((${#clean[@]}));then
 [[ $(sha256sum /etc/fstab) == "$tabsha" ]] || die 'fstab 并发修改检查'
 mv -f -- "$tmp" /etc/fstab
 tmp=$(mktemp /etc/.fstab.stratos.XXXXXXXX)
 cp -a -- /etc/fstab "$tmp"
 tabsha=$(sha256sum /etc/fstab)
fi
restart=()
if ((migrating));then
 step '迁移前停止 kubelet 和 containerd'
 pending=1
 for svc in kubelet containerd;do
  state=$(systemctl show -p ActiveState --value "$svc")
  case $state in
   active) systemctl stop "$svc";restart=("$svc" "${restart[@]}");;
   inactive) ;;
   *) die "$svc 服务状态检查";;
  esac
 done
 if has_shims;then die '仍有容器运行，停服后复核';fi
fi
for i in "${!specs[@]}";do
 IFS='|' read -r d vg lv path <<< "${specs[i]}"
 disk="/dev/$d"
 action="${actions[i]}"
 if [[ $action == 保留 ]];then step "保留 $vg";continue;fi
 if [[ $action == 新建 || $action == 迁移 ]];then
  step "$disk → $vg"
  [[ $(identity "$disk") == "${identities[$d]}" ]] || die "$disk 写入前身份复核"
  blank "$disk" || die "$disk $reason，写入前空盘复核"
  pvcreate "$disk"
  vgcreate -s 4M "$vg" "$disk"
  [[ -n $lv ]] || continue
  step "创建 $lv 与 XFS"
  lvcreate -l 100%FREE -n "$lv" "$vg"
  mkfs.xfs "/dev/$vg/$lv"
 fi
 dev="/dev/$vg/$lv"
 uuid=$(uuidof "$dev")
 [[ $uuid =~ ^[0-9A-Fa-f-]+$ ]] || die "$dev UUID 检查"
 step "校验挂载 $path"
 [[ $(realpath -m "$path") == "$path" ]] || die "$path 路径复核"
 mkdir -p "$path"
 if ! mounted "$path" >/dev/null;then
  mounts=$(findmnt -rn -o TARGET)
  if haschildren "$path" "$mounts";then die "$path 子挂载复核";fi
  if [[ $action == 迁移 ]];then
   step "迁移 $path，保留原始数据"
   stage=$(mktemp -d /mnt/.stratos.XXXXXXXX)
   echo "STEP|临时目录 $stage"
   mount -t xfs "$dev" "$stage"
   same "$(mounted "$stage")" "$dev" || die '临时挂载校验'
   if nonempty "$stage";then die '目标卷非空，迁移前检查';fi
   rsync -aHAXx --numeric-ids "$path/" "$stage/"
   changes=$(rsync -aHAXxic --dry-run --delete --numeric-ids "$path/" "$stage/")
   [[ -z $changes ]] || die '迁移过程中源数据变化，复核'
   umount "$stage"
   rmdir "$stage"
  elif nonempty "$path";then die "$path 非空，挂载前检查";fi
  mount -t xfs "$dev" "$path"
 fi
 same "$(mounted "$path")" "$dev" || die "$path 设备校验"
 if ! awk -v p="$path" '$1!~/^#/&&$2==p{x=1}END{exit !x}' "$tmp";then
   printf '\nUUID=%s %s xfs defaults 0 0\n' "$uuid" "$path" >> "$tmp"
 fi
done
step '校验并提交 UUID 挂载表'
findmnt --verify --tab-file "$tmp" >/dev/null
[[ $(sha256sum /etc/fstab) == "$tabsha" ]] || die 'fstab 并发修改检查'
mv -f -- "$tmp" /etc/fstab
tmp=
systemctl daemon-reload
for svc in "${restart[@]}";do step "恢复 $svc";systemctl start "$svc";systemctl is-active --quiet "$svc";done
pending=0
echo 'STEP|配置完成，准备独立复检'
echo 'APPLIED|ok'
