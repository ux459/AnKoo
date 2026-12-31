// Command alsd is the AnKooOS Agent Local Service.
//
// It listens on loopback with a per-install bearer token and exposes the small
// set of endpoints a local agent needs to inspect and drive the runtime.
package main

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

const (
	serviceName       = "ankoo-als"
	serviceVersion    = "0.3.0"
	maxOutputBytes    = 256 * 1024
	defaultTimeout    = 30 * time.Second
	maxExecTimeout    = 5 * time.Minute
	auditFileMode     = 0o600
	stateDirMode      = 0o700
	endpointFileName  = "endpoint.json"
	tokenFileName     = "token"
	auditFileName     = "audit.jsonl"
	shellPath         = "/bin/bash"
	approvalTTL       = 10 * time.Minute
	approvalStatusNew = "pending"
)

// defaultWorkingDir is a variable so tests can simulate a runtime without it.
var defaultWorkingDir = "/root"

var packageCommand = regexp.MustCompile(`\b(apt|apt-get)\s+(install|remove|purge|upgrade|dist-upgrade)\b`)
var dpkgCommand = regexp.MustCompile(`\bdpkg\s+(-i|--install|-r|--remove)\b`)
var pipeToShell = regexp.MustCompile(`\b(curl|wget)\b[^|]*\|\s*(sudo\s+)?(ba|z)?sh\b`)

var (
	errApprovalNotFound = errors.New("approval request not found")
	errApprovalDecided  = errors.New("approval request was already decided")
	errApprovalExpired  = errors.New("approval request expired")
)

type endpoint struct {
	Port  int    `json:"port"`
	Token string `json:"token"`
	PID   int    `json:"pid"`
}

type server struct {
	started    time.Time
	token      string
	stateDir   string
	recipesDir string
	auditMu    sync.Mutex

	approvalMu sync.Mutex
	approvals  map[string]*approvalRequest
}

type statusResponse struct {
	Service          string `json:"service"`
	Version          string `json:"version"`
	OS               string `json:"os"`
	Rootfs           string `json:"rootfs"`
	Arch             string `json:"arch"`
	UptimeSeconds    int64  `json:"uptimeSeconds"`
	AllocBytes       uint64 `json:"allocBytes"`
	SysBytes         uint64 `json:"sysBytes"`
	Goroutines       int    `json:"goroutines"`
	PendingApprovals int    `json:"pendingApprovals"`
}

type execRequest struct {
	Command        string `json:"command"`
	Cwd            string `json:"cwd"`
	TimeoutSeconds int    `json:"timeoutSeconds"`
}

type execResponse struct {
	ExitCode         int    `json:"exitCode"`
	Output           string `json:"output"`
	Truncated        bool   `json:"truncated"`
	TimedOut         bool   `json:"timedOut"`
	RequiresApproval bool   `json:"requiresApproval"`
	ApprovalID       string `json:"approvalId,omitempty"`
	Reason           string `json:"reason,omitempty"`
	DurationMs       int64  `json:"durationMs"`
}

type approvalRequest struct {
	ID        string `json:"id"`
	Command   string `json:"command"`
	Cwd       string `json:"cwd,omitempty"`
	Reason    string `json:"reason"`
	Status    string `json:"status"`
	CreatedAt string `json:"createdAt"`

	// kind distinguishes a shell command from a recipe application; recipePath
	// points at the document that is applied once a person approves.
	kind       string
	recipePath string
}

type approvalDecision struct {
	Approve bool `json:"approve"`
}

type approvalDecisionResponse struct {
	Status string        `json:"status"`
	Result *execResponse `json:"result,omitempty"`
}

type auditEntry struct {
	Time       string `json:"time"`
	Action     string `json:"action"`
	Command    string `json:"command,omitempty"`
	Decision   string `json:"decision"`
	ApprovalID string `json:"approvalId,omitempty"`
	ExitCode   *int   `json:"exitCode,omitempty"`
	DurationMs int64  `json:"durationMs,omitempty"`
	OutputSize int    `json:"outputBytes,omitempty"`
}

func main() {
	listen := flag.String("listen", "127.0.0.1:0", "address to listen on")
	stateDir := flag.String("state-dir", "/root/.als", "directory for the token, endpoint, and audit log")
	flag.Parse()

	if err := os.MkdirAll(*stateDir, stateDirMode); err != nil {
		log.Fatalf("alsd: cannot create state directory: %v", err)
	}
	token, err := loadOrCreateToken(filepath.Join(*stateDir, tokenFileName))
	if err != nil {
		log.Fatalf("alsd: cannot prepare token: %v", err)
	}

	listener, err := net.Listen("tcp", *listen)
	if err != nil {
		log.Fatalf("alsd: cannot listen: %v", err)
	}

	info := endpoint{
		Port:  listener.Addr().(*net.TCPAddr).Port,
		Token: token,
		PID:   os.Getpid(),
	}
	if err := writeEndpoint(filepath.Join(*stateDir, endpointFileName), info); err != nil {
		log.Fatalf("alsd: cannot write endpoint: %v", err)
	}
	defer os.Remove(filepath.Join(*stateDir, endpointFileName))

	srv := newServer(*stateDir, token)
	httpServer := &http.Server{
		Handler:           newMux(srv),
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		if err := httpServer.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("alsd: server stopped: %v", err)
		}
	}()
	log.Printf("alsd %s listening on %s", serviceVersion, listener.Addr())

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	<-ctx.Done()

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_ = httpServer.Shutdown(shutdownCtx)
}

func newServer(stateDir, token string) *server {
	return &server{
		started:    time.Now(),
		token:      token,
		stateDir:   stateDir,
		recipesDir: defaultRecipesDir,
		approvals:  make(map[string]*approvalRequest),
	}
}

func newMux(s *server) *http.ServeMux {
	mux := http.NewServeMux()
	mux.Handle("/v1/status", s.authorized(http.HandlerFunc(s.handleStatus)))
	mux.Handle("/v1/exec", s.authorized(http.HandlerFunc(s.handleExec)))
	mux.Handle("/v1/audit", s.authorized(http.HandlerFunc(s.handleAudit)))
	mux.Handle("/v1/approvals", s.authorized(http.HandlerFunc(s.handleApprovals)))
	mux.Handle("/v1/approvals/", s.authorized(http.HandlerFunc(s.handleApprovalDecision)))
	mux.Handle("/v1/recipes", s.authorized(http.HandlerFunc(s.handleRecipes)))
	mux.Handle("/v1/recipes/", s.authorized(http.HandlerFunc(s.handleRecipe)))
	return mux
}

func (s *server) authorized(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		const prefix = "Bearer "
		header := r.Header.Get("Authorization")
		given := ""
		if strings.HasPrefix(header, prefix) {
			given = strings.TrimPrefix(header, prefix)
		}
		if subtle.ConstantTimeCompare([]byte(given), []byte(s.token)) != 1 {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *server) handleStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	var stats runtime.MemStats
	runtime.ReadMemStats(&stats)
	writeJSON(w, http.StatusOK, statusResponse{
		Service:          serviceName,
		Version:          serviceVersion,
		OS:               readOSName(),
		Rootfs:           readRootfsVersion(),
		Arch:             runtime.GOARCH,
		UptimeSeconds:    int64(time.Since(s.started).Seconds()),
		AllocBytes:       stats.Alloc,
		SysBytes:         stats.Sys,
		Goroutines:       runtime.NumGoroutine(),
		PendingApprovals: s.countPending(),
	})
}

func (s *server) handleExec(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	var request execRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&request); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON body"})
		return
	}
	command := strings.TrimSpace(request.Command)
	if command == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "command is required"})
		return
	}
	if len(command) > 8192 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "command is too long"})
		return
	}

	started := time.Now()
	if reason := approvalReason(command); reason != "" {
		approval := s.addApproval(command, request.Cwd, reason, "exec", "")
		s.record(auditEntry{
			Time:       time.Now().UTC().Format(time.RFC3339Nano),
			Action:     "exec",
			Command:    command,
			Decision:   "requires_approval",
			ApprovalID: approval.ID,
			DurationMs: time.Since(started).Milliseconds(),
		})
		writeJSON(w, http.StatusOK, execResponse{
			RequiresApproval: true,
			ApprovalID:       approval.ID,
			Reason:           reason,
			ExitCode:         -1,
			DurationMs:       time.Since(started).Milliseconds(),
		})
		return
	}

	response := runCommand(command, request.Cwd, timeoutFor(request.TimeoutSeconds))
	if response.ExitCode == 0 {
		s.record(auditEntry{
			Time:       time.Now().UTC().Format(time.RFC3339Nano),
			Action:     "exec",
			Command:    command,
			Decision:   "executed",
			ExitCode:   &response.ExitCode,
			DurationMs: response.DurationMs,
			OutputSize: len(response.Output),
		})
	} else {
		s.record(auditEntry{
			Time:       time.Now().UTC().Format(time.RFC3339Nano),
			Action:     "exec",
			Command:    command,
			Decision:   "failed",
			ExitCode:   &response.ExitCode,
			DurationMs: response.DurationMs,
			OutputSize: len(response.Output),
		})
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *server) handleApprovals(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	writeJSON(w, http.StatusOK, s.pendingApprovals())
}

func (s *server) handleApprovalDecision(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	id := strings.TrimPrefix(r.URL.Path, "/v1/approvals/")
	if id == "" || strings.Contains(id, "/") {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "approval id is required"})
		return
	}
	var decision approvalDecision
	if err := json.NewDecoder(io.LimitReader(r.Body, 8*1024)).Decode(&decision); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON body"})
		return
	}

	started := time.Now()
	result, status, command, err := s.decideApproval(id, decision.Approve)
	switch {
	case errors.Is(err, errApprovalNotFound):
		writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		return
	case errors.Is(err, errApprovalExpired):
		writeJSON(w, http.StatusGone, map[string]string{"error": err.Error()})
		return
	case errors.Is(err, errApprovalDecided):
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	case err != nil:
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	entry := auditEntry{
		Time:       time.Now().UTC().Format(time.RFC3339Nano),
		Action:     "approval",
		Command:    command,
		ApprovalID: id,
		Decision:   status,
		DurationMs: time.Since(started).Milliseconds(),
	}
	if status == "executed" {
		entry.ExitCode = &result.ExitCode
		entry.OutputSize = len(result.Output)
	}
	s.record(entry)

	response := approvalDecisionResponse{Status: status}
	if status == "executed" {
		response.Result = &result
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *server) handleAudit(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	limit := 20
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil {
			limit = parsed
		}
	}
	if limit <= 0 || limit > 200 {
		limit = 20
	}
	entries, err := tailLines(filepath.Join(s.stateDir, auditFileName), limit)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, entries)
}

func (s *server) addApproval(command, cwd, reason, kind, recipePath string) approvalRequest {
	s.approvalMu.Lock()
	defer s.approvalMu.Unlock()
	approval := &approvalRequest{
		ID:         newID(),
		Command:    command,
		Cwd:        cwd,
		Reason:     reason,
		Status:     approvalStatusNew,
		CreatedAt:  time.Now().UTC().Format(time.RFC3339),
		kind:       kind,
		recipePath: recipePath,
	}
	s.approvals[approval.ID] = approval
	return *approval
}

func (s *server) pendingApprovals() []approvalRequest {
	s.approvalMu.Lock()
	defer s.approvalMu.Unlock()
	pending := make([]approvalRequest, 0, len(s.approvals))
	for _, approval := range s.approvals {
		if approval.Status == approvalStatusNew {
			pending = append(pending, *approval)
		}
	}
	sort.Slice(pending, func(left, right int) bool {
		return pending[left].CreatedAt < pending[right].CreatedAt
	})
	return pending
}

func (s *server) countPending() int {
	s.approvalMu.Lock()
	defer s.approvalMu.Unlock()
	count := 0
	for _, approval := range s.approvals {
		if approval.Status == approvalStatusNew {
			count++
		}
	}
	return count
}

func (s *server) decideApproval(id string, approve bool) (execResponse, string, string, error) {
	s.approvalMu.Lock()
	approval, ok := s.approvals[id]
	if !ok {
		s.approvalMu.Unlock()
		return execResponse{}, "", "", errApprovalNotFound
	}
	if approval.Status != approvalStatusNew {
		status := approval.Status
		command := approval.Command
		s.approvalMu.Unlock()
		return execResponse{}, status, command, errApprovalDecided
	}
	created, err := time.Parse(time.RFC3339, approval.CreatedAt)
	if err == nil && time.Since(created) > approvalTTL {
		approval.Status = "expired"
		command := approval.Command
		s.approvalMu.Unlock()
		return execResponse{}, "expired", command, errApprovalExpired
	}
	command := approval.Command
	cwd := approval.Cwd
	kind := approval.kind
	recipePath := approval.recipePath
	if !approve {
		approval.Status = "denied"
		s.approvalMu.Unlock()
		return execResponse{}, "denied", command, nil
	}
	approval.Status = "approved"
	s.approvalMu.Unlock()

	var result execResponse
	if kind == "recipe" {
		result = s.applyRecipe(recipePath)
	} else {
		result = runCommand(command, cwd, defaultTimeout)
	}

	s.approvalMu.Lock()
	approval.Status = "executed"
	s.approvalMu.Unlock()
	return result, "executed", command, nil
}

func (s *server) record(entry auditEntry) {
	s.auditMu.Lock()
	defer s.auditMu.Unlock()

	file, err := os.OpenFile(
		filepath.Join(s.stateDir, auditFileName),
		os.O_CREATE|os.O_WRONLY|os.O_APPEND,
		auditFileMode,
	)
	if err != nil {
		log.Printf("alsd: cannot open audit log: %v", err)
		return
	}
	defer file.Close()
	if err := json.NewEncoder(file).Encode(entry); err != nil {
		log.Printf("alsd: cannot append audit entry: %v", err)
	}
}

func runCommand(command, cwd string, timeout time.Duration) execResponse {
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	if timeout > maxExecTimeout {
		timeout = maxExecTimeout
	}
	return runCommandWithin(command, cwd, timeout)
}

func runCommandWithin(command, cwd string, timeout time.Duration) execResponse {
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	started := time.Now()
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, shellPath, "-lc", command)
	cmd.Dir = workingDirectory(cwd)
	cmd.Env = []string{
		"HOME=/root",
		"PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin",
		"LANG=C.UTF-8",
		"TERM=dumb",
		"ANKOO_QUIET=1",
	}
	output, runErr := cmd.CombinedOutput()

	exitCode := 0
	if runErr != nil {
		var exitErr *exec.ExitError
		if errors.As(runErr, &exitErr) {
			exitCode = exitErr.ExitCode()
		} else {
			exitCode = -1
		}
	}
	truncated := len(output) > maxOutputBytes
	if truncated {
		output = output[len(output)-maxOutputBytes:]
	}
	return execResponse{
		ExitCode:   exitCode,
		Output:     strings.ToValidUTF8(string(output), ""),
		Truncated:  truncated,
		TimedOut:   errors.Is(ctx.Err(), context.DeadlineExceeded),
		DurationMs: time.Since(started).Milliseconds(),
	}
}

func timeoutFor(seconds int) time.Duration {
	if seconds <= 0 {
		return defaultTimeout
	}
	timeout := time.Duration(seconds) * time.Second
	if timeout > maxExecTimeout {
		return maxExecTimeout
	}
	return timeout
}

func approvalReason(command string) string {
	lower := strings.ToLower(command)
	switch {
	case strings.Contains(lower, "rm -rf /") || strings.Contains(lower, "rm -fr /"):
		return "recursive delete of the root filesystem"
	case strings.Contains(lower, "mkfs"):
		return "filesystem formatting"
	case strings.Contains(lower, "dd if="):
		return "raw disk write"
	case strings.Contains(lower, "> /dev/"):
		return "writing to a device node"
	case strings.Contains(lower, "shutdown"), strings.Contains(lower, "reboot"):
		return "power state change"
	case packageCommand.MatchString(lower):
		return "package installation or removal"
	case dpkgCommand.MatchString(lower):
		return "package installation or removal"
	case pipeToShell.MatchString(lower):
		return "piping a download into a shell"
	}
	return ""
}

func workingDirectory(requested string) string {
	candidates := make([]string, 0, 2)
	if requested != "" && filepath.IsAbs(requested) {
		candidates = append(candidates, requested)
	}
	candidates = append(candidates, defaultWorkingDir)
	for _, directory := range candidates {
		if accessibleDirectory(directory) {
			return directory
		}
	}
	// Fall back to the process working directory; `exec` with an empty Dir
	// inherits it, which keeps the service usable outside AnKooOS.
	return ""
}

func accessibleDirectory(path string) bool {
	info, err := os.Stat(path)
	if err != nil || !info.IsDir() {
		return false
	}
	handle, err := os.Open(path)
	if err != nil {
		return false
	}
	_ = handle.Close()
	return true
}

func readOSName() string {
	data, err := os.ReadFile("/etc/os-release")
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, "PRETTY_NAME=") {
			return strings.Trim(strings.TrimPrefix(line, "PRETTY_NAME="), `"`)
		}
	}
	return ""
}

func readRootfsVersion() string {
	data, err := os.ReadFile("/etc/ankoo-release")
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, "Rootfs: ") {
			return strings.TrimSpace(strings.TrimPrefix(line, "Rootfs: "))
		}
	}
	return ""
}

func loadOrCreateToken(path string) (string, error) {
	if data, err := os.ReadFile(path); err == nil {
		if token := strings.TrimSpace(string(data)); token != "" {
			return token, nil
		}
	}
	buffer := make([]byte, 32)
	if _, err := rand.Read(buffer); err != nil {
		return "", err
	}
	token := hex.EncodeToString(buffer)
	if err := os.WriteFile(path, []byte(token+"\n"), 0o600); err != nil {
		return "", err
	}
	return token, nil
}

func newID() string {
	buffer := make([]byte, 8)
	if _, err := rand.Read(buffer); err != nil {
		return strconv.FormatInt(time.Now().UnixNano(), 16)
	}
	return hex.EncodeToString(buffer)
}

func writeEndpoint(path string, info endpoint) error {
	data, err := json.Marshal(info)
	if err != nil {
		return err
	}
	temporary := path + ".tmp"
	if err := os.WriteFile(temporary, append(data, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(temporary, path)
}

func tailLines(path string, limit int) ([]json.RawMessage, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []json.RawMessage{}, nil
		}
		return nil, err
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) == 1 && lines[0] == "" {
		return []json.RawMessage{}, nil
	}
	if len(lines) > limit {
		lines = lines[len(lines)-limit:]
	}
	entries := make([]json.RawMessage, 0, len(lines))
	for _, line := range lines {
		if json.Valid([]byte(line)) {
			entries = append(entries, json.RawMessage(line))
		}
	}
	return entries, nil
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		log.Printf("alsd: cannot write response: %v", err)
	}
}
