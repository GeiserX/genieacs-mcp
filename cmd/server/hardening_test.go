package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/geiserx/genieacs-mcp/client"
	"github.com/geiserx/genieacs-mcp/config"
	"github.com/geiserx/genieacs-mcp/internal/audit"
	"github.com/geiserx/genieacs-mcp/internal/tools"
	"github.com/mark3labs/mcp-go/mcp"
)

// fakeNBI is a GenieACS NBI that answers every request with an empty list and
// counts the requests that would change something.
type fakeNBI struct {
	*httptest.Server
	mu     sync.Mutex
	writes []string
}

func newFakeNBI(t *testing.T) *fakeNBI {
	f := &fakeNBI{}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			f.mu.Lock()
			f.writes = append(f.writes, r.Method+" "+r.URL.Path)
			f.mu.Unlock()
		}
		w.Write([]byte("[]"))
	}))
	t.Cleanup(f.Close)
	return f
}

// argsFor gives each tool arguments that pass its input schema, so a call
// reaches the handler.
func argsFor(name string) map[string]any {
	switch name {
	case "search_devices":
		return map[string]any{"query": `{"_tags":"x"}`}
	case "get_parameter":
		return map[string]any{"device_id": "d", "parameter_path": "Device.DeviceInfo"}
	case "refresh_parameter":
		return map[string]any{"device_id": "d", "parameter": "Device.DeviceInfo.UpTime"}
	case "set_parameter":
		return map[string]any{"device_id": "d", "parameter_values": `[["Device.X","1"]]`}
	case "download_firmware":
		return map[string]any{"device_id": "d", "file_id": "fw.bin"}
	case "tag_device":
		return map[string]any{"device_id": "d", "tag": "t", "action": "add"}
	case "manage_preset":
		return map[string]any{"action": "put", "name": "p", "body": `{"weight":0}`}
	case "manage_provision", "manage_virtual_parameter":
		return map[string]any{"action": "put", "name": "p", "script": "log('x');"}
	case "delete_task", "retry_task":
		return map[string]any{"task_id": "t"}
	case "delete_fault":
		return map[string]any{"fault_id": "d:default"}
	default:
		return map[string]any{"device_id": "d"}
	}
}

// TestReadOnly_NoToolCanWrite is the read-only guarantee end to end: in
// read-only mode tools/list shows only tools with readOnlyHint, a call to any
// other tool is refused, and GenieACS receives no request but GET. Even a tool
// handler called directly, past the registry, sends nothing.
func TestReadOnly_NoToolCanWrite(t *testing.T) {
	nbi := newFakeNBI(t)
	acs := client.NewACS(nbi.URL, "", "")
	acs.SetReadOnly(true)
	s, err := newMCPServer(acs, serverOptions{deviceLimit: 10, tools: config.ToolPolicy{ReadOnly: true}})
	if err != nil {
		t.Fatal(err)
	}

	listed := map[string]bool{}
	resp := s.HandleMessage(context.Background(), json.RawMessage(rpc(1, "tools/list", nil)))
	b, _ := json.Marshal(resp)
	var list struct {
		Result struct {
			Tools []mcp.Tool `json:"tools"`
		} `json:"result"`
	}
	if err := json.Unmarshal(b, &list); err != nil {
		t.Fatal(err)
	}
	for _, tl := range list.Result.Tools {
		listed[tl.Name] = true
		if h := tl.Annotations.ReadOnlyHint; h == nil || !*h {
			t.Errorf("read-only mode lists %s, which is not read-only", tl.Name)
		}
	}
	if len(listed) == 0 {
		t.Fatal("read-only mode lists no tools at all")
	}

	for i, factory := range tools.All() {
		tl, handler := factory(acs)
		msg := rpc(100+i, "tools/call", map[string]any{"name": tl.Name, "arguments": argsFor(tl.Name)})
		out, _ := json.Marshal(s.HandleMessage(context.Background(), json.RawMessage(msg)))
		if !listed[tl.Name] && !bytes.Contains(out, []byte("not found")) {
			t.Errorf("tools/call %s in read-only mode was not refused: %s", tl.Name, out)
		}
		// Past the registry: the handler itself must not reach GenieACS.
		var req mcp.CallToolRequest
		req.Params.Name = tl.Name
		req.Params.Arguments = argsFor(tl.Name)
		res, err := handler(context.Background(), req)
		if !listed[tl.Name] && (err == nil && (res == nil || !res.IsError)) {
			t.Errorf("%s handler succeeded against a read-only client", tl.Name)
		}
	}
	if len(nbi.writes) != 0 {
		t.Errorf("read-only mode sent writes to GenieACS: %v", nbi.writes)
	}
}

// TestReadOnly_ControlWritesWhenOff proves the test above can fail: with
// read-only off, the same calls do reach GenieACS as writes.
func TestReadOnly_ControlWritesWhenOff(t *testing.T) {
	nbi := newFakeNBI(t)
	acs := client.NewACS(nbi.URL, "", "")
	s, err := newMCPServer(acs, serverOptions{deviceLimit: 10})
	if err != nil {
		t.Fatal(err)
	}
	for i, factory := range tools.All() {
		tl, _ := factory(acs)
		msg := rpc(100+i, "tools/call", map[string]any{"name": tl.Name, "arguments": argsFor(tl.Name)})
		s.HandleMessage(context.Background(), json.RawMessage(msg))
	}
	if len(nbi.writes) < 10 {
		t.Errorf("with read-only off only %d writes reached GenieACS: %v", len(nbi.writes), nbi.writes)
	}
}

func TestAudit_LogsWritesThroughTheServer(t *testing.T) {
	nbi := newFakeNBI(t)
	acs := client.NewACS(nbi.URL, "", "")
	var buf bytes.Buffer
	s, err := newMCPServer(acs, serverOptions{deviceLimit: 10, audit: audit.New(&buf, false)})
	if err != nil {
		t.Fatal(err)
	}
	for i, name := range []string{"search_devices", "set_parameter", "reboot_device"} {
		args := argsFor(name)
		if name == "set_parameter" {
			args["parameter_values"] = `[["Device.WiFi.AccessPoint.1.Security.KeyPassphrase","hunter2"]]`
		}
		s.HandleMessage(context.Background(), json.RawMessage(rpc(i+1, "tools/call", map[string]any{"name": name, "arguments": args})))
	}
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf("audit lines = %d, want 2 (writes only):\n%s", len(lines), buf.String())
	}
	if strings.Contains(buf.String(), "hunter2") {
		t.Errorf("audit log leaked a Wi-Fi key:\n%s", buf.String())
	}
	var ev audit.Event
	if err := json.Unmarshal([]byte(lines[1]), &ev); err != nil {
		t.Fatal(err)
	}
	if ev.Tool != "reboot_device" || ev.DeviceID != "d" || ev.Outcome != "ok" || ev.Access != "write" {
		t.Errorf("reboot event: %+v", ev)
	}
}

func TestAudit_HTTPCarriesRemoteAddr(t *testing.T) {
	nbi := newFakeNBI(t)
	acs := client.NewACS(nbi.URL, "", "")
	var buf safeBuffer
	s, err := newMCPServer(acs, serverOptions{deviceLimit: 10, audit: audit.New(&buf, false)})
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(newStreamableHandler(s))
	defer ts.Close()
	body := rpc(1, "tools/call", map[string]any{"name": "reboot_device", "arguments": argsFor("reboot_device"), "_meta": modernMeta()})
	code, reply := postMCP(t, ts.URL, body, map[string]string{"MCP-Protocol-Version": modernVersion, "Mcp-Method": "tools/call", "Mcp-Name": "reboot_device"})
	if code != http.StatusOK {
		t.Fatalf("tools/call over HTTP: %d %v", code, reply)
	}
	var ev audit.Event
	if err := json.Unmarshal(bytes.TrimSpace(buf.Bytes()), &ev); err != nil {
		t.Fatalf("audit line %q: %v", buf.String(), err)
	}
	if ev.Transport != "http" || !strings.HasPrefix(ev.Remote, "127.0.0.1:") {
		t.Errorf("event: %+v", ev)
	}
}

type safeBuffer struct {
	mu sync.Mutex
	bytes.Buffer
}

func (b *safeBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.Buffer.Write(p)
}

func TestOpenAudit(t *testing.T) {
	var stderr bytes.Buffer
	if l, c, err := openAudit(config.AuditConfig{}, &stderr); l != nil || c != nil || err != nil {
		t.Errorf("off: %v %v %v", l, c, err)
	}
	if l, c, err := openAudit(config.AuditConfig{Sink: "stderr"}, &stderr); l == nil || c != nil || err != nil {
		t.Errorf("stderr: %v %v %v", l, c, err)
	}
	path := filepath.Join(t.TempDir(), "audit.jsonl")
	l, c, err := openAudit(config.AuditConfig{Sink: path}, &stderr)
	if err != nil || l == nil || c == nil {
		t.Fatalf("file: %v %v %v", l, c, err)
	}
	c.Close()
	if fi, err := os.Stat(path); err != nil || (runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600) {
		t.Errorf("audit file: %v, mode %v", err, fi.Mode())
	}
	if _, _, err := openAudit(config.AuditConfig{Sink: filepath.Join(t.TempDir(), "no", "such", "dir", "a.log")}, &stderr); err == nil || !strings.Contains(err.Error(), "GENIEACS_AUDIT_LOG") {
		t.Errorf("unwritable path: %v", err)
	}
}

func TestSetup(t *testing.T) {
	nbi := newFakeNBI(t)
	t.Setenv("ACS_URL", nbi.URL)
	t.Setenv("GENIEACS_READ_ONLY", "true")
	t.Setenv("GENIEACS_AUDIT_LOG", filepath.Join(t.TempDir(), "audit.jsonl"))
	s, acs, closer, err := setup()
	if err != nil || s == nil || acs == nil || closer == nil {
		t.Fatalf("setup: %v %v %v %v", s, acs, closer, err)
	}
	closer.Close()
	if !acs.ReadOnly() {
		t.Error("GENIEACS_READ_ONLY=true left the client able to write")
	}
	if _, err := acs.RebootDevice(context.Background(), "d"); !errors.Is(err, client.ErrReadOnly) {
		t.Errorf("reboot through the read-only client: %v", err)
	}

	for env, want := range map[[2]string]string{
		{"ACS_URL", "localhost:7557"}:                "ACS_URL",
		{"ACS_CA_FILE", "/nonexistent"}:              "ACS_CA_FILE",
		{"GENIEACS_TOOLS", "nope"}:                   "GENIEACS_TOOLS",
		{"GENIEACS_AUDIT_LOG", "/no/such/dir/a.log"}: "GENIEACS_AUDIT_LOG",
	} {
		t.Run(env[0], func(t *testing.T) {
			t.Setenv("ACS_URL", nbi.URL)
			t.Setenv("GENIEACS_AUDIT_LOG", "off")
			t.Setenv(env[0], env[1])
			_, _, closer, err := setup()
			if closer != nil {
				closer.Close()
			}
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("%s=%s: err = %v, want it to name %s", env[0], env[1], err, want)
			}
		})
	}
}

func TestProbes(t *testing.T) {
	var calls atomic.Int32
	var fail atomic.Bool
	ready := func(context.Context) error {
		calls.Add(1)
		if fail.Load() {
			return errors.New("dial tcp 10.0.0.1:7557: connection refused")
		}
		return nil
	}
	_, srv, err := newHTTPServer(http.NotFoundHandler(), httpEnv{addr: "127.0.0.1:8080", authToken: "tok"}, ready)
	if err != nil {
		t.Fatal(err)
	}
	get := func(path, host string) (int, string) {
		req := httptest.NewRequest(http.MethodGet, "http://"+host+path, nil)
		rec := httptest.NewRecorder()
		srv.Handler.ServeHTTP(rec, req)
		return rec.Code, rec.Body.String()
	}
	// Probes need no token and accept any Host, as a kubelet sends the pod IP.
	if code, body := get("/healthz", "10.1.2.3:8080"); code != 200 || body != "ok\n" {
		t.Errorf("/healthz: %d %q", code, body)
	}
	if code, body := get("/readyz", "10.1.2.3:8080"); code != 200 || body != "ok\n" {
		t.Errorf("/readyz: %d %q", code, body)
	}
	// The answer is cached, so a burst of probes is one NBI query.
	for range 5 {
		get("/readyz", "127.0.0.1:8080")
	}
	if n := calls.Load(); n != 1 {
		t.Errorf("readiness checks = %d, want 1 (cached)", n)
	}
	// /mcp still needs the token.
	if code, _ := get("/mcp", "127.0.0.1:8080"); code != http.StatusUnauthorized {
		t.Errorf("/mcp without a token: %d", code)
	}
}

func TestReadyHandler_ReportsFailureWithoutDetail(t *testing.T) {
	h := readyHandler(func(context.Context) error { return fmt.Errorf("dial tcp 10.0.0.1:7557: refused") })
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if rec.Code != http.StatusServiceUnavailable || strings.Contains(rec.Body.String(), "10.0.0.1") {
		t.Errorf("got %d %q", rec.Code, rec.Body.String())
	}
}

func TestAudit_LogsRefusedWritesInReadOnlyMode(t *testing.T) {
	nbi := newFakeNBI(t)
	acs := client.NewACS(nbi.URL, "", "")
	acs.SetReadOnly(true)
	var buf bytes.Buffer
	s, err := newMCPServer(acs, serverOptions{deviceLimit: 10, tools: config.ToolPolicy{ReadOnly: true}, audit: audit.New(&buf, false)})
	if err != nil {
		t.Fatal(err)
	}
	s.HandleMessage(context.Background(), json.RawMessage(rpc(1, "tools/call", map[string]any{"name": "factory_reset", "arguments": argsFor("factory_reset")})))
	s.HandleMessage(context.Background(), json.RawMessage(rpc(2, "tools/call", map[string]any{"name": "search_devices", "arguments": map[string]any{}})))
	var ev audit.Event
	if err := json.Unmarshal(bytes.TrimSpace(buf.Bytes()), &ev); err != nil {
		t.Fatalf("want exactly one audit line, got %q: %v", buf.String(), err)
	}
	if ev.Tool != "factory_reset" || ev.Access != "write" || ev.Outcome != "refused" {
		t.Errorf("refused write: %+v", ev)
	}
}

func TestAudit_LogsSchemaRefusals(t *testing.T) {
	nbi := newFakeNBI(t)
	var buf bytes.Buffer
	s, err := newMCPServer(client.NewACS(nbi.URL, "", ""), serverOptions{deviceLimit: 10, audit: audit.New(&buf, false)})
	if err != nil {
		t.Fatal(err)
	}
	s.HandleMessage(context.Background(), json.RawMessage(rpc(1, "tools/call", map[string]any{"name": "reboot_device", "arguments": map[string]any{}})))
	var ev audit.Event
	if err := json.Unmarshal(bytes.TrimSpace(buf.Bytes()), &ev); err != nil {
		t.Fatalf("want one audit line, got %q: %v", buf.String(), err)
	}
	if ev.Outcome != "refused" || !strings.HasPrefix(ev.Error, "input schema validation failed") {
		t.Errorf("schema refusal: %+v", ev)
	}
}

func TestDNSRebindGuard_SaysWhichSettingToChange(t *testing.T) {
	h, err := buildHTTPHandler(http.NotFoundHandler(), "0.0.0.0:8080", "tok", "", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ host, origin, want string }{
		{"127.0.0.1:28080", "", `untrusted Host header "127.0.0.1:28080"; if it is yours (a remapped port, a proxy name), add it to MCP_ALLOWED_HOSTS`},
		{"127.0.0.1:8080", "https://app.example.com", `untrusted Origin header "https://app.example.com"; if it is yours, add it to MCP_ALLOWED_ORIGINS`},
	} {
		req := httptest.NewRequest(http.MethodPost, "http://"+tc.host+"/mcp", nil)
		req.Host = tc.host
		if tc.origin != "" {
			req.Header.Set("Origin", tc.origin)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), tc.want) {
			t.Errorf("Host %s Origin %s: %d %q", tc.host, tc.origin, rec.Code, rec.Body.String())
		}
	}
}
