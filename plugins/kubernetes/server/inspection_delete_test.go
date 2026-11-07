package server

import (
	"reflect"
	"testing"
)

func TestNormalizeBatchDeleteInspectionIDs(t *testing.T) {
	ids, reason := normalizeBatchDeleteInspectionIDs([]uint64{3, 1, 3, 2, 1})
	if reason != "" || !reflect.DeepEqual(ids, []uint64{3, 1, 2}) {
		t.Fatalf("去重结果=%v, reason=%q", ids, reason)
	}

	for name, input := range map[string][]uint64{
		"空选择": nil,
		"零ID": {1, 0, 2},
		"超限":  make([]uint64, maxBatchDeleteInspectionIDs+1),
	} {
		t.Run(name, func(t *testing.T) {
			if _, reason := normalizeBatchDeleteInspectionIDs(input); reason == "" {
				t.Fatal("非法批量删除参数应被拒绝")
			}
		})
	}
}
