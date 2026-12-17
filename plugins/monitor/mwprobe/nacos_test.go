package mwprobe

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestNacosVersions(t *testing.T) {
	for _, v3 := range []bool{false, true} {
		t.Run(fmt.Sprint(v3), func(t *testing.T) {
			login, query := "/edge/v1/auth/login", "/edge/v2/ns/instance/list"
			version := "v2"
			if v3 {
				login, query, version = "/edge/v3/auth/user/login", "/edge/v3/client/ns/instance/list", "v3"
			}
			srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case login:
					if r.Method != "POST" || r.PostFormValue("password") != "private&pass" || r.PostFormValue("username") != "test" {
						t.Error("bad login request")
					}
					fmt.Fprint(w, `{"accessToken":"temporary-token"}`)
				case query:
					q := r.URL.Query()
					if r.Method != "GET" || q.Get("groupName") != "a & b" || q.Get("namespaceId") != "ns" || q.Get("serviceName") != "svc" {
						t.Error("bad query")
					}
					if v3 {
						if r.Header.Get("accessToken") != "temporary-token" || q.Has("accessToken") {
							t.Error("bad v3 auth")
						}
						fmt.Fprint(w, `{"code":0,"data":[{"healthy":true,"enabled":true}]}`)
					} else {
						if q.Get("accessToken") != "temporary-token" {
							t.Error("bad v2 auth")
						}
						fmt.Fprint(w, `{"code":0,"data":{"hosts":[{"healthy":true}]}}`)
					}
				default:
					t.Error("unexpected path")
					w.WriteHeader(404)
				}
			}))
			defer srv.Close()
			report := Run(context.Background(), Target{Type: "nacos", Addrs: []string{srv.Listener.Addr().String()}, TLS: true, TLSInsecure: true, Username: "test", Password: "private&pass", Params: map[string]string{"pathPrefix": "/edge/", "serviceName": "svc", "groupName": "a & b", "namespaceId": "ns", "apiVersion": version}})
			raw, _ := json.Marshal(report)
			if !report.Success || !strings.Contains(string(raw), "1 / 1") || strings.Contains(string(raw), "temporary-token") || strings.Contains(string(raw), "private") {
				t.Fatal("bad result or secret exposed")
			}
		})
	}
}
func TestNacosRead(t *testing.T) {
	for _, tt := range []struct {
		body   string
		status int
		want   string
		warn   bool
	}{
		{`{"code":0,"data":{"count":3,"services":["one"]}}`, 200, RootOK, false},
		{`{"code":0,"data":{"count":0,"services":[]}}`, 200, RootOK, true},
		{`{"code":0,"data":{}}`, 200, RootReadFailed, false},
		{`<html>login</html>`, 200, RootReadFailed, false},
		{`{"code":403}`, 200, RootAuthFailed, false},
		{"denied", 403, RootAuthFailed, false},
		{"", 302, RootReadFailed, false},
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/nacos/v2/ns/service/list" || r.URL.Query().Get("groupName") != "DEFAULT_GROUP" {
				t.Error("unexpected request")
			}
			w.Header().Set("Location", "/other")
			w.WriteHeader(tt.status)
			fmt.Fprint(w, tt.body)
		}))
		r := Run(context.Background(), Target{Type: "nacos", Addrs: []string{srv.Listener.Addr().String()}})
		srv.Close()
		if r.RootCode != tt.want || (r.Stages[len(r.Stages)-1].Status == StatusWarn) != tt.warn {
			t.Errorf("%+v", r)
		}
	}
}
func TestNacosParams(t *testing.T) {
	for _, params := range []map[string]string{{"apiVersion": "v3"}, {"apiVersion": "bad"}, {"grpcPort": "65536"}} {
		target := Target{Type: "nacos", Addrs: []string{"localhost"}, Params: params}
		if NormalizeTarget(&target) == "" {
			t.Error("invalid target accepted")
		}
	}
	for _, body := range []string{`[]`, `[{"healthy":false}]`, `[{"healthy":true,"enabled":false}]`} {
		if _, warn, err := nacosSummary(json.RawMessage(body), true, true); !warn || err != nil {
			t.Error(body)
		}
	}
}
