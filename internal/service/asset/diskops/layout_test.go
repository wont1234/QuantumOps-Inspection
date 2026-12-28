package diskops

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func bash(t *testing.T) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		p := filepath.Join(os.Getenv("ProgramFiles"), "Git", "bin", "bash.exe")
		if _, e := os.Stat(p); e == nil {
			return p
		}
	}
	b, e := exec.LookPath("bash")
	if e != nil {
		t.Skip("Bash is not installed")
	}
	return b
}

func TestScriptStages(t *testing.T) {
	slots, _ := layout("主控节点", nil)
	target := Target{Slots: slots}
	if _, e := render(target, "apply", "", false); e == nil {
		t.Fatal("missing stamp")
	}
	for _, stage := range []string{"inspect", "apply"} {
		body, e := render(target, stage, strings.Repeat("1", 64), true)
		if e != nil {
			t.Fatal(e)
		}
		for _, op := range []string{"pvcreate \"", "vgcreate -s", "lvcreate -l", "mkfs.xfs \"", "systemctl stop", "mount -t", "rsync -a"} {
			if strings.Contains(body, op) != (stage == "apply") {
				t.Fatalf("stage %s %s", stage, op)
			}
		}
		cmd := exec.Command(bash(t), "--noprofile", "--norc", "-n")
		cmd.Stdin = strings.NewReader("{\n" + body + "\n} </dev/null\n")
		if b, e := cmd.CombinedOutput(); e != nil {
			t.Fatalf("syntax %s: %v %s", stage, e, b)
		}
	}
}

// Execute only the read-only section with fake block inventory and a local fstab.
// Never use actual block devices, root privileges or a cluster for these cases.
func TestInventoryChecks(t *testing.T) {
	const mock = `
hostname(){ echo unit; }
readlink(){ echo "$2"; }
realpath(){ echo "$2"; }
findmnt(){
 case "$*" in
 "-nro SOURCE -T /") echo /dev/vda1;;
 "-rn -o TARGET") echo /; if [[ $scenario == child ]];then echo /var/lib/containerd/mount;fi;;
 "-rn -M "*)
  [[ $scenario == ready ]] || return 1
  if [[ $* == *OPTIONS ]];then echo "${mock_opts:-rw},relatime";return;fi
  if [[ $* == *containerd* ]];then echo /dev/containerd-vg/containerd-lv;else echo /dev/kubelet-vg/kubelet-lv;fi;;
 "--verify"*) return 0;;
 *) return 1;;
 esac
}
lsblk(){
 case "$*" in
 "-snro KNAME /dev/vda1") printf 'vda1\nvda\n';;
 "-dbnro KNAME,SIZE,TYPE,RO") printf 'vda 2000000000 disk 0\nvdb 2000000000 disk 0\nvdc 2000000000 disk 0\n';;
 "-dbnro TYPE,"*) echo "disk 0 2000000000 8:32 $scenario id";;
 "-dbnro SIZE "*) echo 2000000000;;
 "-dnro "*) :;;
 "-nro KNAME "*) echo "${3##*/}";;
 *) return 9;;
 esac
}
df(){ printf 'header\n/dev/vda1 1000 200 800 20%% /\n'; }
pvs(){
 if [[ $scenario == other ]];then echo /dev/vdb:in-use:uuid;fi
 if [[ $scenario == legacy ]];then echo /dev/vde:third:uuid;fi
 if [[ $scenario == ready ]];then printf '/dev/vdb:containerd-vg:pv-b\n/dev/vdc:kubelet-vg:pv-c\n';fi
}
lvs(){ if [[ $scenario == ready ]];then printf 'containerd-vg:containerd-lv:lv-b\nkubelet-vg:kubelet-lv:lv-c\n';fi; }
vgs(){ :; }
blkid(){
 if [[ $scenario == blkid-error ]];then return 8;fi
 if [[ $scenario == blkid-signature ]];then return 0;fi
 if [[ $scenario != ready ]];then return 2;fi
 if [[ $* == *TYPE* ]];then echo xfs;elif [[ $* == *containerd* ]];then echo b;else echo c;fi
}
du(){ echo 1024; }
rsync(){ exit 92; }
find(){ echo file; }
wipefs(){
 if [[ $1 == --help ]];then
   if [[ $scenario != legacy-tool ]];then echo '-O, --output list';fi
   return 0
 fi
 if [[ $scenario == legacy-tool ]];then
   [[ $1 == --no-act && $# == 2 ]] || return 1
 else
   [[ $1 == --no-act && $2 == --noheadings && $3 == --output && $4 == TYPE && $# == 5 ]] || return 1
 fi
 if [[ $scenario == tool-error ]];then return 1;fi
 if [[ $scenario == signature && $* == *vdb ]];then echo xfs;fi
}
systemd-escape(){ echo test.mount; }
systemctl(){ [[ $* == 'is-active --quiet test.mount' && $state != down ]]; }
state=up
for cmd in pvcreate vgcreate lvcreate mkfs.xfs mount umount flock;do
 eval "$cmd(){ exit 91; }"
done
`
	for _, tc := range []struct{ scenario, want, tab string }{
		{"blank", "CHECK|待配置", ""},
		{"ro", "文件系统只读", "UUID=b /var/lib/containerd xfs defaults 0 0\nUUID=c /var/lib/kubelet xfs defaults 0 0\n"},
		{"inactive", "挂载单元未激活", "UUID=b /var/lib/containerd xfs defaults 0 0\nUUID=c /var/lib/kubelet xfs defaults 0 0\n"},
		{"ready", "CHECK|通过", "UUID=b /var/lib/containerd xfs defaults 0 0\nUUID=c /var/lib/kubelet xfs defaults 0 0\n"},
		{"data", "非空，禁止覆盖", ""},
		{"move", "PLAN|迁移", ""},
		{"running", "仍有 containerd-shim", ""},
		{"legacy", "指向 LVM 物理卷", "/dev/vde /third auto defaults 0 0\n"},
		{"signature", "wipefs 检出磁盘签名", ""},
		{"tool-error", "wipefs 无法读取签名", ""},
		{"legacy-tool", "CHECK|待配置", ""},
		{"blkid-error", "blkid 探测异常", ""},
		{"blkid-signature", "blkid 检出设备签名", ""},
		{"other", "禁止接管", ""},
		{"root", "是系统盘", ""},
		{"child", "存在子挂载", ""},
		{"conflict", "已被 fstab 引用", "/dev/vdb /data xfs defaults 0 0\n"},
		{"duplicate", "重复 UUID", "UUID=a /x xfs defaults 0 0\nUUID=a /y xfs defaults 0 0\n"},
		{"cloud", "备份后移除", "/dev/disk/by-id/virtio-UCLOUD_DISK_VDB /data auto defaults,comment=cloudconfig 0 0\n"},
	} {
		t.Run(tc.scenario, func(t *testing.T) {
			slots, _ := layout("工作节点", nil)
			if tc.scenario == "root" {
				slots[0].Disk = "vda"
			}
			target := Target{Slots: slots}
			body, err := render(target, "inspect", "", tc.scenario == "move" || tc.scenario == "running")
			if err != nil || strings.Contains(body, "pvcreate \"") {
				t.Fatal("not an inspection")
			}
			body = strings.NewReplacer(
				"[[ $EUID == 0 ]]", "true",
				"[[ -b $rootdev ]]", "true",
				"[[ -b $disk && ! -L $disk ]]", "true",
				"/etc/fstab", "fstab",
				"cat /proc/swaps", "echo header",
				"cat /proc/sys/kernel/random/boot_id", "echo boot",
				"/sys/class/block/", "./mock-sys/",
				"[[ -d $path ]]", "[[ $scenario == data || $scenario == move || $scenario == running ]]",
				"/proc/[0-9]*/comm", "fake-process",
				"[[ -d /mnt && ! -L /mnt ]]", "true",
				"[[ -b $1 && -b $2 && $1 -ef $2 ]]", "[[ $1 == \"$2\" ]]",
				"&& -b $dev ]]", "&& -n $dev ]]",
				"/etc/kubernetes/", "./mock-k8s/",
			).Replace(body)
			cmd := exec.Command(bash(t), "--noprofile", "--norc", "-s")
			cmd.Dir = t.TempDir()
			if tc.scenario == "running" {
				if err := os.WriteFile(filepath.Join(cmd.Dir, "fake-process"), []byte("containerd-shim\n"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			tab := filepath.Join(cmd.Dir, "fstab")
			if e := os.WriteFile(tab, []byte(tc.tab), 0600); e != nil {
				t.Fatal(e)
			}
			if tc.scenario == "ro" {
				body = "scenario=ready; mock_opts=ro\n" + body
			}
			if tc.scenario == "inactive" {
				body = "scenario=ready; state=down\n" + body
			}
			cmd.Stdin = strings.NewReader("{\nscenario=" + tc.scenario + "\n" + mock + body + "\n} </dev/null\n")
			b, e := cmd.CombinedOutput()
			if e != nil || !bytes.Contains(b, []byte(tc.want)) {
				t.Fatalf("want %s: %v %s", tc.want, e, b)
			}
			var r Result
			for _, v := range strings.Split(string(b), "\n") {
				r.read(target, v)
			}
			if (tc.scenario == "blank" || tc.scenario == "cloud" || tc.scenario == "move" || tc.scenario == "legacy-tool") != r.actionable() {
				t.Fatalf("unexpected plan: %s", b)
			}
			if (tc.scenario == "ready") != r.done() {
				t.Fatalf("wrong final check: %s", b)
			}
			after, e := os.ReadFile(tab)
			if e != nil || string(after) != tc.tab {
				t.Fatal("fstab changed")
			}
		})
	}
}
