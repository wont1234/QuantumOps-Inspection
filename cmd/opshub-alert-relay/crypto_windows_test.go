package main

import (
	"bytes"
	"testing"
)

func TestDPAPI(t *testing.T) {
	data := []byte("dummy local config")
	sealed, err := protect(data, true)
	if err != nil || bytes.Contains(sealed, data) {
		t.Fatalf("protect failed: %v", err)
	}
	plain, err := protect(sealed, false)
	if err != nil || !bytes.Equal(plain, data) {
		t.Fatalf("round trip failed: %v", err)
	}
}
