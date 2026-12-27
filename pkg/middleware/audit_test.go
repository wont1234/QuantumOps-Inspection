package middleware

import (
	"encoding/json"
	"io"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestGetRequestParamsRedactsNestedArraysCaseInsensitively(t *testing.T) {
	body := `[{"name":"collector","Password":"plain-password","targets":[{"access_token":"plain-token","config":{"ClientSecret":"plain-secret","region":"cn"}}]}]`
	context, _ := gin.CreateTestContext(httptest.NewRecorder())
	context.Request = httptest.NewRequest("POST", "/api/v1/plugins/logcenter/policies", strings.NewReader(body))

	filtered := getRequestParams(context, []byte(body))
	for _, secret := range []string{"plain-password", "plain-token", "plain-secret"} {
		if strings.Contains(filtered, secret) {
			t.Fatalf("sensitive value %q leaked into audit params: %s", secret, filtered)
		}
	}
	var decoded []map[string]interface{}
	if err := json.Unmarshal([]byte(filtered), &decoded); err != nil {
		t.Fatalf("filtered params are invalid JSON: %v", err)
	}
	if decoded[0]["Password"] != "******" {
		t.Fatalf("Password was not redacted: %#v", decoded[0])
	}
}

func TestRedactDiskDeploymentParams(t *testing.T) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("POST", "/api/v1/hosts/disk-deploy/inspect", nil)
	got := getRequestParams(c, []byte(`{"Input":{"IP":"192.0.2.1","JumpPassword":"private1","Ticket":"private2"},"Tokens":["private3"]}`))
	if !strings.Contains(got, "192.0.2.1") || strings.Contains(got, "private") {
		t.Fatal("sensitive data in disk audit")
	}
}

func TestAuditSamplePreservesLargeRequestBody(t *testing.T) {
	payload := `{"data":"` + strings.Repeat("a", maxAuditBody) + `"}`
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("POST", "/test", strings.NewReader(payload))
	c.Request.Header.Set("Content-Type", "application/json")
	sample := sampleAuditBody(c.Request)
	body, err := io.ReadAll(c.Request.Body)
	if err != nil || string(body) != payload {
		t.Fatal("audit sampling modified the request body")
	}
	if sample.Len() != maxAuditBody+1 || getRequestParams(c, sample.Bytes()) != "" {
		t.Fatal("oversize request body must be omitted from the audit record")
	}
}

func TestInvalidQueryAndMalformedBodyDoNotExposeCredentials(t *testing.T) {
	query := filterSensitiveQuery("keyword=error&token=credential&broken=%")
	if strings.Contains(query, "credential") || !strings.Contains(query, "keyword=error") {
		t.Fatalf("unexpected sanitized query: %s", query)
	}
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("POST", "/test", nil)
	if params := getRequestParams(c, []byte(`{"password":"credential"`)); params != "" {
		t.Fatalf("invalid JSON in audit record: %s", params)
	}
}

func TestGetRequestParamsRedactsSensitiveQueryValues(t *testing.T) {
	context, _ := gin.CreateTestContext(httptest.NewRecorder())
	context.Request = httptest.NewRequest("GET", "/api/v1/logs?keyword=error&ApiToken=plain-token", nil)

	filtered := getRequestParams(context, nil)
	if strings.Contains(filtered, "plain-token") || !strings.Contains(filtered, "ApiToken=%2A%2A%2A%2A%2A%2A") {
		t.Fatalf("query credentials were not redacted: %s", filtered)
	}
	if !strings.Contains(filtered, "keyword=error") {
		t.Fatalf("non-sensitive query value was lost: %s", filtered)
	}
}
