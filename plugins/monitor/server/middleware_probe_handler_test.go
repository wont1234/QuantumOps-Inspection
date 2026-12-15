package server

import (
	"testing"

	"github.com/ydcloud-dy/opshub/plugins/monitor/model"
)

func TestSavedProbeWriteConfirmationBindsConnection(t *testing.T) {
	saved := model.MiddlewareTarget{ID: 1, Type: "kafka", Addrs: "broker.internal:9092", AllowWrite: true,
		Params: `{"topic":"healthchecks"}`}
	if (middlewareTestConfirmation{}).permits(saved) {
		t.Fatal("已启用写入的目标不能接受空确认")
	}
	view := saved
	maskMiddlewareTarget(&view)
	confirmation := middlewareTestConfirmation{ConfirmWrite: true, ProbeRevision: view.ProbeRevision}
	if !confirmation.permits(saved) {
		t.Fatal("已确认且配置未变的测试应被允许")
	}
	saved.Params = `{"topic":"other"}`
	if confirmation.permits(saved) {
		t.Fatal("变更了 Topic 的目标不能复用旧确认")
	}
	saved.AllowWrite = false
	if !(middlewareTestConfirmation{}).permits(saved) {
		t.Fatal("只读目标应允许无请求体的旧客户端")
	}
}

func TestLoadSavedProbeRejectsCorruptedMappings(t *testing.T) {
	_, err := mwTargetFromModel(&model.MiddlewareTarget{Type: "kafka", Addrs: "broker.internal:9092", AddrMap: "[{"})
	if err == nil {
		t.Fatal("损坏的地址映射不能静默降级为直连")
	}
}
