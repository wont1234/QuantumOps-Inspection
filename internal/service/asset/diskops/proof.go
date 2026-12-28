package diskops

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"errors"
	"fmt"
	"strings"
)

//go:embed proof.sh
var proofScript string

// 每台主机使用独立文件名，摘要绑定路径。只允许角色表中的固定挂载点。
type proof struct {
	name  string
	slots []Slot
}

func newProof(role string) (proof, error) {
	slots, err := layout(role, nil)
	if err != nil {
		return proof{}, err
	}
	return proof{name: ".stratos-check-" + id(), slots: slots}, nil
}

func (p proof) body(prepare bool) string {
	var b strings.Builder
	fmt.Fprintf(&b, "prepare=%t\nfile='%s'\nproofs=(\n", prepare, p.name)
	for _, s := range p.slots {
		if s.Path == "" {
			continue
		}
		payload := p.name + " " + s.Path
		fmt.Fprintf(&b, "'%s|/dev/%s/%s|%x'\n", s.Path, s.VG, s.LV, sha256.Sum256([]byte(payload)))
	}
	return b.String() + ")\n" + strings.ReplaceAll(proofScript, "\r\n", "\n")
}

func (p proof) run(ctx context.Context, r *remote, prepare bool, log func(string)) error {
	var reason string
	complete := false
	err := r.run(ctx, p.body(prepare), func(line string) {
		switch {
		case line == "PROOF|ok":
			complete = true
		case strings.HasPrefix(line, "FAIL|"):
			reason = strings.TrimPrefix(line, "FAIL|")
		case strings.HasPrefix(line, "STEP|"):
			log(line)
		}
	})
	if err != nil || !complete || reason != "" {
		if reason == "" {
			reason = "未收到完整的校验结果"
		}
		return errors.New(reason + "，请核查目标挂载点的 " + p.name)
	}
	return nil
}
