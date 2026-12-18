package main

import (
	"bytes"
	"math/rand"
	"testing"
)

func TestDeltaRoundTrip(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	old := make([]byte, 300000)
	rng.Read(old)
	moved := append([]byte("header"), old[70000:]...)
	moved = append(moved, old[:70000]...)
	moved[99999]++
	for _, pair := range [][2][]byte{{nil, nil}, {nil, old}, {old, []byte("v2")}, {old, old}, {old, moved}, {moved, old}, {old, bytes.Repeat([]byte{0}, 500000)}} {
		var patch, out bytes.Buffer
		if err := encode(pair[0], bytes.Clone(pair[1]), &patch); err != nil {
			t.Fatal(err)
		}
		if err := decode(pair[0], &patch, &out); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(out.Bytes(), pair[1]) {
			t.Fatal("还原不一致")
		}
	}
}
func TestRejectBrokenPatch(t *testing.T) {
	for _, b := range [][]byte{{0}, {0, 0, 0, 0, 1, 0, 0, 0}, {1, 0, 0, 0, 1, 0, 0, 0, 1}, {0, 0, 0, 0, 0, 0, 0, 0}} {
		if decode(nil, bytes.NewReader(b), new(bytes.Buffer)) == nil {
			t.Fatal("应拒绝损坏的补丁")
		}
	}
}
