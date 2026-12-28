package diskops

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestProofFiles(t *testing.T) {
	p, err := newProof("块存节点")
	if err != nil || strings.Contains(p.body(true), "caas-lvm") || strings.Count(p.body(true), "|/dev/") != 2 {
		t.Fatal(err)
	}
	master, _ := newProof("主控节点")
	if strings.Count(master.body(true), "|/dev/") != 4 {
		t.Fatal("control plane coverage")
	}
	// 在隔离的临时目录验证真实 Bash、文件及 SHA-256，替换系统挂载和节点锁。
	dir := t.TempDir()
	p.slots = []Slot{{Path: "one"}, {Path: "two"}}
	for _, s := range p.slots {
		if err := os.Mkdir(filepath.Join(dir, s.Path), 0700); err != nil {
			t.Fatal(err)
		}
	}
	failCleanup := false
	run := func(prepare, ok bool) {
		t.Helper()
		script := p.body(prepare)
		script = strings.NewReplacer("exec 9>/run/lock/stratos-disk.lock", "base=$PWD", "flock -n 9", "true", "cd -P -- \"$path\"", "cd -P -- \"$base/$path\"", "$PWD == \"$path\"", "$PWD == \"$base/$path\"", "src=$(findmnt -rn -M \"$path\" -o SOURCE)", "true", "[[ -b $dev && $src -ef $dev ]]", "true", "sync --", "true --").Replace(script)
		if failCleanup {
			script = "rm(){ return 1; }\n" + script
		}
		if strings.Contains(script, "/run/lock") || strings.Contains(script, "$(findmnt") {
			t.Fatal("unsafe fixture")
		}
		c := exec.Command(bash(t), "--noprofile", "--norc", "-s")
		c.Dir = dir
		c.Stdin = strings.NewReader("{\n" + script + "\n} </dev/null\n")
		out, e := c.CombinedOutput()
		if (e == nil) != ok || strings.Contains(string(out), "PROOF|ok") != ok || (!ok && !strings.Contains(string(out), "FAIL|")) {
			t.Fatalf("prepare %t err %v output %s", prepare, e, out)
		}
	}
	run(true, true)
	run(true, false)
	failCleanup = true
	run(false, false)
	failCleanup = false
	run(false, true)
	first := filepath.Join(dir, "one", p.name)
	if _, e := os.Stat(first); !os.IsNotExist(e) {
		t.Fatal("not cleaned")
	}
	run(true, true)
	second := filepath.Join(dir, "two", p.name)
	b, e := os.ReadFile(second)
	if e != nil {
		t.Fatal(e)
	}
	b[0] ^= 1
	if e = os.WriteFile(second, b, 0600); e != nil {
		t.Fatal(e)
	}
	run(false, false)
	if _, e := os.Stat(first); e != nil {
		t.Fatal("lost evidence")
	}
	if e = os.Remove(second); e != nil {
		t.Fatal(e)
	}
	run(false, false)
}
