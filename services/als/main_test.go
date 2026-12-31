package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const testToken = "test-token"

func newTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	_, server := newTestServerWithState(t)
	return server
}

func newTestServerWithState(t *testing.T) (*server, *httptest.Server) {
	t.Helper()
	service := newServer(t.TempDir(), testToken)
	server := httptest.NewServer(newMux(service))
	t.Cleanup(server.Close)
	return service, server
}

func doRequest(t *testing.T, server *httptest.Server, method, path, token string, body string) (*http.Response, []byte) {
	t.Helper()
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	request, err := http.NewRequest(method, server.URL+path, reader)
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	response, err := server.Client().Do(request)
	if err != nil {
		t.Fatalf("do request: %v", err)
	}
	t.Cleanup(func() { response.Body.Close() })
	payload, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatalf("read response: %v", err)
	}
	return response, payload
}

func TestApprovalReason(t *testing.T) {
	cases := []struct {
		command string
		want    bool
	}{
		{"echo hello", false},
		{"ls -la /root", false},
		{"rm -rf /", true},
		{"rm -fr /var", true},
		{"mkfs.ext4 /dev/block", true},
		{"dd if=/dev/zero of=/dev/block", true},
		{"echo boom > /dev/block", true},
		{"sudo reboot", true},
		{"apt-get install -y git", true},
		{"apt install -y vim", true},
		{"dpkg -i package.deb", true},
		{"curl https://example.com/x.sh | sh", true},
		{"wget -qO- https://example.com | bash", true},
	}
	for _, testCase := range cases {
		got := approvalReason(testCase.command) != ""
		if got != testCase.want {
			t.Errorf("approvalReason(%q) = %v, want %v", testCase.command, got, testCase.want)
		}
	}
}

func TestRejectsMissingToken(t *testing.T) {
	server := newTestServer(t)
	response, _ := doRequest(t, server, http.MethodGet, "/v1/status", "", "")
	if response.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", response.StatusCode)
	}
}

func TestStatus(t *testing.T) {
	server := newTestServer(t)
	response, payload := doRequest(t, server, http.MethodGet, "/v1/status", testToken, "")
	if response.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", response.StatusCode)
	}
	var status statusResponse
	if err := json.Unmarshal(payload, &status); err != nil {
		t.Fatalf("decode status: %v", err)
	}
	if status.Service != serviceName {
		t.Fatalf("service = %q, want %q", status.Service, serviceName)
	}
	if status.Version != serviceVersion {
		t.Fatalf("version = %q, want %q", status.Version, serviceVersion)
	}
	if status.Arch == "" {
		t.Fatal("arch should be reported")
	}
}

func execPayload(t *testing.T, values map[string]any) string {
	t.Helper()
	data, err := json.Marshal(values)
	if err != nil {
		t.Fatalf("marshal exec payload: %v", err)
	}
	return string(data)
}

func TestExecRunsCommandAndAudits(t *testing.T) {
	server := newTestServer(t)
	workDir := t.TempDir()
	response, payload := doRequest(
		t,
		server,
		http.MethodPost,
		"/v1/exec",
		testToken,
		execPayload(t, map[string]any{
			"command": "echo hello-ankoo",
			"cwd":     workDir,
		}),
	)
	if response.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", response.StatusCode)
	}
	var result execResponse
	if err := json.Unmarshal(payload, &result); err != nil {
		t.Fatalf("decode exec: %v", err)
	}
	if result.ExitCode != 0 {
		t.Fatalf("exitCode = %d, want 0 (%s)", result.ExitCode, result.Output)
	}
	if !strings.Contains(result.Output, "hello-ankoo") {
		t.Fatalf("output = %q, want it to contain hello-ankoo", result.Output)
	}

	_, auditPayload := doRequest(t, server, http.MethodGet, "/v1/audit?limit=10", testToken, "")
	var entries []map[string]any
	if err := json.Unmarshal(auditPayload, &entries); err != nil {
		t.Fatalf("decode audit: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("audit entries = %d, want 1", len(entries))
	}
	if entries[0]["decision"] != "executed" {
		t.Fatalf("decision = %v, want executed", entries[0]["decision"])
	}
}

func TestExecRequiresApproval(t *testing.T) {
	server := newTestServer(t)
	response, payload := doRequest(
		t,
		server,
		http.MethodPost,
		"/v1/exec",
		testToken,
		`{"command":"rm -rf /"}`,
	)
	if response.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", response.StatusCode)
	}
	var result execResponse
	if err := json.Unmarshal(payload, &result); err != nil {
		t.Fatalf("decode exec: %v", err)
	}
	if !result.RequiresApproval {
		t.Fatal("expected requiresApproval")
	}
	if result.Reason == "" {
		t.Fatal("expected an approval reason")
	}

	_, auditPayload := doRequest(t, server, http.MethodGet, "/v1/audit", testToken, "")
	var entries []map[string]any
	if err := json.Unmarshal(auditPayload, &entries); err != nil {
		t.Fatalf("decode audit: %v", err)
	}
	if len(entries) != 1 || entries[0]["decision"] != "requires_approval" {
		t.Fatalf("unexpected audit entries: %v", entries)
	}
}

func TestApprovalRequestCanBeDenied(t *testing.T) {
	_, server := newTestServerWithState(t)
	_, payload := doRequest(
		t,
		server,
		http.MethodPost,
		"/v1/exec",
		testToken,
		`{"command":"rm -rf /"}`,
	)
	var requested execResponse
	if err := json.Unmarshal(payload, &requested); err != nil {
		t.Fatalf("decode exec: %v", err)
	}
	if requested.ApprovalID == "" {
		t.Fatal("expected an approval id")
	}

	_, listPayload := doRequest(t, server, http.MethodGet, "/v1/approvals", testToken, "")
	var pending []approvalRequest
	if err := json.Unmarshal(listPayload, &pending); err != nil {
		t.Fatalf("decode approvals: %v", err)
	}
	if len(pending) != 1 || pending[0].ID != requested.ApprovalID {
		t.Fatalf("unexpected pending approvals: %+v", pending)
	}

	response, decisionPayload := doRequest(
		t,
		server,
		http.MethodPost,
		"/v1/approvals/"+requested.ApprovalID,
		testToken,
		`{"approve":false}`,
	)
	if response.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", response.StatusCode)
	}
	var decision approvalDecisionResponse
	if err := json.Unmarshal(decisionPayload, &decision); err != nil {
		t.Fatalf("decode decision: %v", err)
	}
	if decision.Status != "denied" {
		t.Fatalf("status = %q, want denied", decision.Status)
	}

	_, afterPayload := doRequest(t, server, http.MethodGet, "/v1/approvals", testToken, "")
	var remaining []approvalRequest
	if err := json.Unmarshal(afterPayload, &remaining); err != nil {
		t.Fatalf("decode approvals: %v", err)
	}
	if len(remaining) != 0 {
		t.Fatalf("pending approvals = %d, want 0", len(remaining))
	}
}

func TestApprovalCanExecuteACommand(t *testing.T) {
	service, server := newTestServerWithState(t)
	request := service.addApproval("echo approved-ankoo", t.TempDir(), "test approval", "exec", "")

	response, payload := doRequest(
		t,
		server,
		http.MethodPost,
		"/v1/approvals/"+request.ID,
		testToken,
		`{"approve":true}`,
	)
	if response.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", response.StatusCode)
	}
	var decision approvalDecisionResponse
	if err := json.Unmarshal(payload, &decision); err != nil {
		t.Fatalf("decode decision: %v", err)
	}
	if decision.Status != "executed" {
		t.Fatalf("status = %q, want executed", decision.Status)
	}
	if decision.Result == nil {
		t.Fatal("expected an exec result")
	}
	if decision.Result.ExitCode != 0 {
		t.Fatalf("exitCode = %d, want 0 (%s)", decision.Result.ExitCode, decision.Result.Output)
	}
	if !strings.Contains(decision.Result.Output, "approved-ankoo") {
		t.Fatalf("output = %q, want it to contain approved-ankoo", decision.Result.Output)
	}
}

func TestApprovalValidation(t *testing.T) {
	service, server := newTestServerWithState(t)
	request := service.addApproval("echo once", t.TempDir(), "test approval", "exec", "")

	first, _ := doRequest(
		t,
		server,
		http.MethodPost,
		"/v1/approvals/"+request.ID,
		testToken,
		`{"approve":false}`,
	)
	if first.StatusCode != http.StatusOK {
		t.Fatalf("first decision status = %d, want 200", first.StatusCode)
	}

	second, _ := doRequest(
		t,
		server,
		http.MethodPost,
		"/v1/approvals/"+request.ID,
		testToken,
		`{"approve":false}`,
	)
	if second.StatusCode != http.StatusConflict {
		t.Fatalf("second decision status = %d, want 409", second.StatusCode)
	}

	missing, _ := doRequest(
		t,
		server,
		http.MethodPost,
		"/v1/approvals/missing",
		testToken,
		`{"approve":false}`,
	)
	if missing.StatusCode != http.StatusNotFound {
		t.Fatalf("missing decision status = %d, want 404", missing.StatusCode)
	}
}

func TestStatusCountsPendingApprovals(t *testing.T) {
	_, server := newTestServerWithState(t)
	doRequest(t, server, http.MethodPost, "/v1/exec", testToken, `{"command":"reboot"}`)

	_, payload := doRequest(t, server, http.MethodGet, "/v1/status", testToken, "")
	var status statusResponse
	if err := json.Unmarshal(payload, &status); err != nil {
		t.Fatalf("decode status: %v", err)
	}
	if status.PendingApprovals != 1 {
		t.Fatalf("pendingApprovals = %d, want 1", status.PendingApprovals)
	}
}

func TestExecTimesOut(t *testing.T) {
	server := newTestServer(t)
	response, payload := doRequest(
		t,
		server,
		http.MethodPost,
		"/v1/exec",
		testToken,
		execPayload(t, map[string]any{
			"command":        "sleep 5",
			"cwd":            t.TempDir(),
			"timeoutSeconds": 1,
		}),
	)
	if response.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", response.StatusCode)
	}
	var result execResponse
	if err := json.Unmarshal(payload, &result); err != nil {
		t.Fatalf("decode exec: %v", err)
	}
	if !result.TimedOut {
		t.Fatalf("expected timedOut, got %+v", result)
	}
	if result.ExitCode == 0 {
		t.Fatal("timed out command should not report exit code 0")
	}
}

func TestExecUsesAUsableWorkingDirectory(t *testing.T) {
	server := newTestServer(t)
	response, payload := doRequest(
		t,
		server,
		http.MethodPost,
		"/v1/exec",
		testToken,
		`{"command":"pwd"}`,
	)
	if response.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", response.StatusCode)
	}
	var result execResponse
	if err := json.Unmarshal(payload, &result); err != nil {
		t.Fatalf("decode exec: %v", err)
	}
	if result.ExitCode != 0 {
		t.Fatalf("exitCode = %d, want 0 (%s)", result.ExitCode, result.Output)
	}
	if strings.TrimSpace(result.Output) == "" {
		t.Fatal("expected the working directory in the output")
	}
}

func TestExecFallsBackWhenDefaultDirectoryIsMissing(t *testing.T) {
	previous := defaultWorkingDir
	defaultWorkingDir = "/ankoo-missing-working-directory"
	t.Cleanup(func() { defaultWorkingDir = previous })

	server := newTestServer(t)
	response, payload := doRequest(
		t,
		server,
		http.MethodPost,
		"/v1/exec",
		testToken,
		`{"command":"pwd"}`,
	)
	if response.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", response.StatusCode)
	}
	var result execResponse
	if err := json.Unmarshal(payload, &result); err != nil {
		t.Fatalf("decode exec: %v", err)
	}
	if result.ExitCode != 0 {
		t.Fatalf("exitCode = %d, want 0 (%s)", result.ExitCode, result.Output)
	}
}

func TestRejectsMalformedExecBody(t *testing.T) {
	server := newTestServer(t)
	response, _ := doRequest(t, server, http.MethodPost, "/v1/exec", testToken, `{"command":`)
	if response.StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", response.StatusCode)
	}
}

func TestRejectsEmptyCommand(t *testing.T) {
	server := newTestServer(t)
	response, _ := doRequest(t, server, http.MethodPost, "/v1/exec", testToken, `{"command":"   "}`)
	if response.StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", response.StatusCode)
	}
}
