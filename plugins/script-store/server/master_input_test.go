package server

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/ydcloud-dy/opshub/plugins/script-store/model"
	scripts "github.com/ydcloud-dy/opshub/scripts/script-store"
	"golang.org/x/crypto/nacl/box"
)

func inventoryFixture() model.PythonScript {
	return model.PythonScript{ID: 7, Content: scripts.MiddlewareCount, Parameters: `[{"name":"master_file","type":"file","required":true}]`}
}

func masterEnvelope(t *testing.T, plain []byte) string {
	t.Helper()
	id, err := issueMasterKey(9, 7)
	if err != nil {
		t.Fatal(err)
	}
	public, _ := base64.StdEncoding.DecodeString(id)
	peer, priv, err := box.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	var nonce [24]byte
	if _, err = rand.Read(nonce[:]); err != nil {
		t.Fatal(err)
	}
	sealed := box.Seal(nil, plain, &nonce, (*[32]byte)(public), priv)
	enc := base64.StdEncoding.EncodeToString
	return strings.Join([]string{"mw1", id, enc(peer[:]), enc(nonce[:]), enc(sealed)}, ":")
}

func TestMasterInputOnce(t *testing.T) {
	s := inventoryFixture()
	raw := masterEnvelope(t, []byte("test-secret"))
	params := map[string]string{"master_file": raw}
	if _, err := openMaster(&s, params, 6); err == nil {
		t.Fatal("wrong owner")
	}
	s.ID++
	if _, err := openMaster(&s, params, 9); err == nil {
		t.Fatal("wrong script")
	}
	s = inventoryFixture()
	s.Content += "\nprint(1)"
	if _, err := openMaster(&s, params, 9); err == nil {
		t.Fatal("modified script")
	}
	s = inventoryFixture()
	data, err := openMaster(&s, params, 9)
	if err != nil || string(data) != "test-secret" || params["master_file"] != "/proc/self/fd/3" {
		t.Fatal(err)
	}
	body := injectParams(s.Content, params)
	if strings.Contains(body, "test-secret") || strings.Contains(body, raw) {
		t.Fatal("leaked into script")
	}
	params["master_file"] = raw
	if _, err := openMaster(&s, params, 9); err == nil {
		t.Fatal("replay")
	}
	for _, bad := range []string{"/tmp/old.csv", "mw1:bad", masterEnvelope(t, []byte("hello")) + "ABCD", masterEnvelope(t, make([]byte, maxCSV+1))} {
		params["master_file"] = bad
		if _, err := openMaster(&s, params, 9); err == nil {
			t.Fatal("accepted invalid input")
		}
	}
}

func TestMasterBrowserBox(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("Node not installed")
	}
	s := inventoryFixture()
	id, err := issueMasterKey(9, s.ID)
	if err != nil {
		t.Fatal(err)
	}
	js := `const nacl=require("tweetnacl"),id=process.argv[1], client=nacl.box.keyPair(), nonce=nacl.randomBytes(24)
 const bytes=Buffer.from("集群,Master,密码\nA,host,fixture","utf8")
 const cipher=nacl.box(bytes,nonce,Buffer.from(id,'base64'),client.secretKey)
 process.stdout.write(["mw1",id,...[client.publicKey,nonce,cipher].map(b=>Buffer.from(b).toString("base64"))].join(":"))`
	cmd := exec.Command("node", "-e", js, id)
	cmd.Dir = filepath.Join("..", "..", "..", "web")
	if err := exec.Command("node", "-e", "require.resolve('tweetnacl',{paths: ['../../../web']})").Run(); err != nil {
		t.Skip("install web dependencies")
	}
	raw, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	out, err := openMaster(&s, map[string]string{"master_file": string(raw)}, 9)
	if err != nil || string(out) != "集群,Master,密码\nA,host,fixture" {
		t.Fatal(err)
	}
}

func TestMasterPipe(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux procfs required")
	}
	payload := bytes.Repeat([]byte("x"), maxCSV)
	cmd := exec.Command("python3", "-c", `import os
with open('/proc/self/fd/3','rb') as f:
 assert os.fstat(f.fileno()).st_mode & 0o077 == 0
 assert f.read()==b'x'*524288`)
	release, err := attachMaster(cmd, payload)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%s: %v", out, err)
	}
}
