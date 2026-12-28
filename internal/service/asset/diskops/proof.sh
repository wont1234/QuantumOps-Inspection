set -Eeuo pipefail
export PATH=/usr/sbin:/usr/bin:/sbin:/bin
export LC_ALL=C
umask 077
created=()
phase='获取分盘锁'
cleanup(){
 local rc=$? dir
 if ((rc != 0));then
   printf 'FAIL|%s失败\n' "$phase"
   if [[ $prepare == true ]];then
     for dir in "${created[@]}";do
       (cd -P -- "$dir" && [[ $PWD == "$dir" && -f $file && ! -L $file ]] && rm -- "$file") || :
     done
   fi
 fi
}
trap cleanup EXIT
exec 9>/run/lock/stratos-disk.lock
flock -n 9
# 在挂载点内操作相对文件名，避免卸载时误写根盘。文件名来自服务端随机值。
enter(){
 cd -P -- "$path"
 [[ $PWD == "$path" ]]
 src=$(findmnt -rn -M "$path" -o SOURCE)
 [[ -b $dev && $src -ef $dev ]]
}
verify(){
 [[ -f $file && ! -L $file && $(stat -c %s -- "$file") == "${#payload}" ]]
 sum=$(sha256sum -- "$file")
 [[ ${sum%% *} == "$expected" ]]
}
for row in "${proofs[@]}";do
 IFS='|' read -r path dev expected <<< "$row"
 phase="$path 挂载设备复核"
 enter
 payload="$file $path"
 if [[ $prepare == true ]];then
   phase="$path 写入并同步校验文件"
   [[ ! -e $file && ! -L $file ]]
   (set -C; printf '%s' "$payload" > "$file")
   created+=("$path")
   sync -- "$file" .
 fi
 phase="$path 测试文件 SHA-256 校验"
 verify
 printf 'STEP|%s 测试文件 SHA-256 通过 %.12s\n' "$path" "$expected"
done
if [[ $prepare == false ]];then
 # 所有文件都验证成功后才清理，异常时保留证据。
 for row in "${proofs[@]}";do
   IFS='|' read -r path dev expected <<< "$row"
   phase="$path 校验文件清理"
   enter
   payload="$file $path"
   verify
   rm -- "$file"
   sync -- .
 done
 echo 'STEP|本次校验文件已清理'
fi
echo 'PROOF|ok'
