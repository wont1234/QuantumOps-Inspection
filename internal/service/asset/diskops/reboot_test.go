package diskops

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func verifiedWorker(boot string) Result {
	return Result{Hostname: "worker", boot: boot, stamp: strings.Repeat("a", 64), Check: "通过", Changes: []Change{{Action: "保留"}}}
}

func TestBatchSkip(t *testing.T) {
	for _, fail := range []bool{false, true} {
		m := New(nil)
		req := executeRequest{Reboot: true, Confirm: phrase(2, true, false)}
		for _, boot := range []string{"a", "b", "c", "d"} {
			r := verifiedWorker(boot)
			if boot == "b" || boot == "d" {
				r.Check = "待配置"
				r.Changes[0].Action = "新建"
			}
			req.Tokens = append(req.Tokens, m.save(ticket{owner: 7, plan: &plan{snapshot: r}}))
		}
		if _, _, err := m.reserve(7, executeRequest{Tokens: req.Tokens[:1], Confirm: phrase(0, false, false)}); err == nil {
			t.Fatal("accepted all-ready job")
		}
		j, b, err := m.reserve(7, req)
		if err != nil {
			t.Fatal(err)
		}
		var calls string
		m.run(7, j, b, func(p plan, _ context.Context, reboot bool, _ func(string)) error {
			if !reboot {
				t.Fatal("lost reboot option")
			}
			calls += p.snapshot.boot
			if fail {
				return errors.New("failed")
			}
			return nil
		})
		if j.Running || j.Results[0].Stage != "已跳过" || j.Results[2].Stage != "已跳过" {
			t.Fatal(j)
		}
		if fail {
			if calls != "b" || j.Results[1].Stage != "已中止" || j.Results[3].Stage != "未执行" {
				t.Fatal(calls, j)
			}
		} else if calls != "bd" || j.Results[3].Stage != "重启复检通过" {
			t.Fatal(calls, j)
		}
	}
}

func TestRebootVerifyOnce(t *testing.T) {
	before := verifiedWorker("old")
	after := verifiedWorker("new")
	blocked := after
	blocked.Blocks = []string{"挂载不符"}
	other := after
	other.Hostname = "wrong"
	for _, tc := range []struct {
		name    string
		results []Result
		want    string
	}{
		{"lost reply", []Result{{Error: "ssh"}, before, {boot: "new", Error: "not ready"}, after}, ""},
		{"rejected", nil, "命令返回"},
		{"blocked", []Result{blocked}, "复检未通过"},
		{"other host", []Result{other}, "主机"},
		{"unchanged", []Result{before}, "中断"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			sends, reads := 0, 0
			err := rebootAndVerify(ctx, before, func(_ context.Context, _ string, line func(string)) error {
				sends++
				if tc.results == nil {
					line("REJECTED|1")
				}
				return errors.New("EOF")
			}, func(context.Context) Result {
				if reads >= len(tc.results) {
					t.Fatal("unexpected probe")
				}
				r := tc.results[reads]
				reads++
				if tc.name == "unchanged" {
					cancel()
				}
				return r
			}, time.Millisecond, func(string) {})
			if sends != 1 || reads != len(tc.results) || (tc.want == "" && err != nil) || (tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want))) {
				t.Fatalf("send=%d reads=%d error=%v", sends, reads, err)
			}
		})
	}
}
