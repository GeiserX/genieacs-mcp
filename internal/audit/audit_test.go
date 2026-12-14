package audit

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/mark3labs/mcp-go/mcp"
)

func call(name string, args map[string]any) mcp.CallToolRequest {
	var req mcp.CallToolRequest
	req.Params.Name = name
	req.Params.Arguments = args
	return req
}

func tool(name string, readOnly bool) mcp.Tool {
	return mcp.NewTool(name, mcp.WithReadOnlyHintAnnotation(readOnly))
}

func events(t *testing.T, buf *bytes.Buffer) []Event {
	t.Helper()
	var out []Event
	for _, line := range strings.Split(strings.TrimSpace(buf.String()), "\n") {
		if line == "" {
			continue
		}
		var ev Event
		if err := json.Unmarshal([]byte(line), &ev); err != nil {
			t.Fatalf("not a JSON line: %q: %v", line, err)
		}
		out = append(out, ev)
	}
	return out
}

func fixedClock() func() time.Time {
	t0 := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	n := 0
	return func() time.Time {
		n++
		return t0.Add(time.Duration(n-1) * 15 * time.Millisecond)
	}
}

type taskOut struct {
	DeviceID string `json:"device_id"`
	TaskID   string `json:"task_id"`
	Status   string `json:"status"`
}

func TestWriteToolIsLoggedWithOutcomeAndTask(t *testing.T) {
	var buf bytes.Buffer
	l := New(&buf, false)
	l.now = fixedClock()
	h := l.Wrap(tool("reboot_device", false), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return mcp.NewToolResultStructured(taskOut{"dev-1", "task-9", "queued"}, "queued"), nil
	})
	if _, err := h(context.Background(), call("reboot_device", map[string]any{"device_id": "dev-1"})); err != nil {
		t.Fatal(err)
	}
	evs := events(t, &buf)
	if len(evs) != 1 {
		t.Fatalf("got %d events, want 1", len(evs))
	}
	ev := evs[0]
	want := Event{
		Time: "2026-12-14T10:00:00Z", Event: "tool_call", Tool: "reboot_device", Access: "write",
		DeviceID: "dev-1", TaskID: "task-9", Outcome: "ok", Status: "queued", DurationMS: 15, Transport: "stdio",
	}
	if ev.Args["device_id"] != "dev-1" {
		t.Errorf("args: %+v", ev.Args)
	}
	ev.Args = nil
	if !reflect.DeepEqual(ev, want) {
		t.Errorf("got  %+v\nwant %+v", ev, want)
	}
}

func TestErrorsAreLogged(t *testing.T) {
	var buf bytes.Buffer
	l := New(&buf, false)
	toolErr := l.Wrap(tool("delete_task", false), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return mcp.NewToolResultError("ACS error 404: no such task"), nil
	})
	goErr := l.Wrap(tool("tag_device", false), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return nil, errors.New("boom")
	})
	_, _ = toolErr(context.Background(), call("delete_task", map[string]any{"task_id": "t1"}))
	if _, err := goErr(context.Background(), call("tag_device", nil)); err == nil || err.Error() != "boom" {
		t.Fatalf("the wrapped handler's error was not passed on: %v", err)
	}
	evs := events(t, &buf)
	if len(evs) != 2 {
		t.Fatalf("got %d events", len(evs))
	}
	if evs[0].Outcome != "error" || evs[0].Error != "ACS error 404: no such task" || evs[0].TaskID != "t1" {
		t.Errorf("tool error event: %+v", evs[0])
	}
	if evs[1].Outcome != "error" || evs[1].Error != "boom" {
		t.Errorf("Go error event: %+v", evs[1])
	}
}

func TestReadsAreSkippedUnlessAsked(t *testing.T) {
	read := func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return mcp.NewToolResultText("ok"), nil
	}
	var buf bytes.Buffer
	_, _ = New(&buf, false).Wrap(tool("search_devices", true), read)(context.Background(), call("search_devices", nil))
	if buf.Len() != 0 {
		t.Errorf("read logged without GENIEACS_AUDIT_READS: %s", buf.String())
	}
	_, _ = New(&buf, true).Wrap(tool("search_devices", true), read)(context.Background(), call("search_devices", map[string]any{"query": "{}"}))
	evs := events(t, &buf)
	if len(evs) != 1 || evs[0].Access != "read" {
		t.Errorf("read with reads on: %+v", evs)
	}
	// A tool without a readOnlyHint counts as one that acts.
	buf.Reset()
	_, _ = New(&buf, false).Wrap(mcp.NewTool("x"), read)(context.Background(), call("x", nil))
	if evs := events(t, &buf); len(evs) != 1 || evs[0].Access != "write" {
		t.Errorf("unannotated tool: %+v", evs)
	}
}

func TestNilLoggerLeavesHandler(t *testing.T) {
	var l *Logger
	h := l.Wrap(tool("x", false), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return mcp.NewToolResultText("ok"), nil
	})
	if res, err := h(context.Background(), call("x", nil)); err != nil || res == nil {
		t.Fatalf("nil logger broke the handler: %v %v", res, err)
	}
}

func TestRemoteMarksHTTP(t *testing.T) {
	var buf bytes.Buffer
	h := New(&buf, false).Wrap(tool("x", false), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return mcp.NewToolResultText("ok"), nil
	})
	_, _ = h(WithRemote(context.Background(), "10.0.0.5:51234"), call("x", nil))
	if ev := events(t, &buf)[0]; ev.Transport != "http" || ev.Remote != "10.0.0.5:51234" {
		t.Errorf("got %+v", ev)
	}
}

func TestRedact(t *testing.T) {
	script := "const p = 'hunter2'; declare('X', null, {value: p});"
	got := Redact(map[string]any{
		"device_id": "dev-1",
		"parameter_values": `[["Device.WiFi.AccessPoint.1.Security.KeyPassphrase","hunter2","xsd:string"],` +
			`["Device.WiFi.SSID.1.SSID","Lab",  "xsd:string"],["InternetGatewayDevice.ManagementServer.ConnectionRequestPassword","s3"]]`,
		"script":       script,
		"body":         map[string]any{"weight": 0, "configurations": []any{}},
		"api_token":    "abc",
		"query":        `{"_tags":"pilot"}`,
		"unparseable":  nil,
		"auth_header":  "Bearer x",
		"x_secret_val": 1,
	})
	b, _ := json.Marshal(got)
	s := string(b)
	for _, leak := range []string{"hunter2", `"s3"`, "abc", "Bearer x"} {
		if strings.Contains(s, leak) {
			t.Errorf("redacted args still contain %q: %s", leak, s)
		}
	}
	for _, keep := range []string{`"Lab"`, `"dev-1"`, `{\"_tags\":\"pilot\"}`, "KeyPassphrase", `"sha256"`} {
		if !strings.Contains(s, keep) {
			t.Errorf("redacted args lost %s: %s", keep, s)
		}
	}
	if d := got["script"].(map[string]any); d["bytes"] != len(script) {
		t.Errorf("script digest: %+v", d)
	}
	if Redact(nil) != nil {
		t.Error("Redact(nil) is not nil")
	}
	// parameter_values that are not tuples are kept only as a digest.
	if d, ok := Redact(map[string]any{"parameter_values": "not json"})["parameter_values"].(map[string]any); !ok || d["sha256"] == nil {
		t.Errorf("unreadable parameter_values: %+v", d)
	}
	// parameter_values given as a JSON array rather than a string.
	arr := []any{[]any{"Device.X.Password", "pw"}, []any{"short"}}
	if b, _ := json.Marshal(Redact(map[string]any{"parameter_values": arr})); strings.Contains(string(b), `"pw"`) {
		t.Errorf("array parameter_values leaked: %s", b)
	}
	if d, ok := Redact(map[string]any{"parameter_values": map[string]any{"a": 1}})["parameter_values"].(map[string]any); !ok || d["sha256"] == nil {
		t.Errorf("object parameter_values: %+v", d)
	}
}

func TestLongErrorIsCut(t *testing.T) {
	var buf bytes.Buffer
	h := New(&buf, false).Wrap(tool("x", false), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return mcp.NewToolResultError(strings.Repeat("e", 2000)), nil
	})
	_, _ = h(context.Background(), call("x", nil))
	if ev := events(t, &buf)[0]; len(ev.Error) > 520 {
		t.Errorf("error is %d bytes", len(ev.Error))
	}
}

func TestHooksLogRefusedCalls(t *testing.T) {
	var buf bytes.Buffer
	l := New(&buf, false)
	h := l.Hooks(map[string]string{"reboot_device": "write", "search_devices": "read"})
	ctx := context.Background()

	unknown := call("reboot_device", map[string]any{"device_id": "dev-1"})
	for _, hook := range h.OnError {
		hook(ctx, 1, mcp.MethodToolsCall, &unknown, errors.New("tool 'reboot_device' not found: tool not found"))
		// Other methods and messages are not tool calls.
		hook(ctx, 2, mcp.MethodResourcesRead, &unknown, errors.New("x"))
		hook(ctx, 3, mcp.MethodToolsCall, "not a request", errors.New("x"))
	}
	bad := call("mystery", map[string]any{"x": 1})
	readBad := call("search_devices", map[string]any{})
	for _, hook := range h.OnAfterCallTool {
		hook(ctx, 4, &bad, mcp.NewToolResultError("input schema validation failed: <root>: missing property 'device_id'"))
		hook(ctx, 5, &readBad, mcp.NewToolResultError("input schema validation failed: <root>: missing property 'query'"))
		hook(ctx, 6, &bad, mcp.NewToolResultError("ACS error 404")) // the handler ran and logged it
		hook(ctx, 7, &bad, mcp.NewToolResultText("ok"))             // success
		hook(ctx, 8, &bad, &mcp.CallToolResult{IsError: false})     // success
		hook(ctx, 9, &bad, "not a result")                          // unknown shape
	}
	evs := events(t, &buf)
	if len(evs) != 2 {
		t.Fatalf("got %d events, want 2: %s", len(evs), buf.String())
	}
	if ev := evs[0]; ev.Tool != "reboot_device" || ev.Access != "write" || ev.Outcome != "refused" || ev.DeviceID != "dev-1" || !strings.Contains(ev.Error, "not found") {
		t.Errorf("unregistered tool: %+v", ev)
	}
	if ev := evs[1]; ev.Tool != "mystery" || ev.Access != "unknown" || ev.Outcome != "refused" {
		t.Errorf("schema failure: %+v", ev)
	}

	// With reads on, a refused read is logged too, and HTTP marks the remote.
	buf.Reset()
	h = New(&buf, true).Hooks(map[string]string{"search_devices": "read"})
	for _, hook := range h.OnAfterCallTool {
		hook(WithRemote(ctx, "10.0.0.9:1"), 5, &readBad, mcp.NewToolResultError("input schema validation failed: x"))
	}
	if evs := events(t, &buf); len(evs) != 1 || evs[0].Access != "read" || evs[0].Remote != "10.0.0.9:1" {
		t.Errorf("refused read with reads on: %+v", evs)
	}

	var nilLogger *Logger
	if nilLogger.Hooks(nil) != nil {
		t.Error("a nil Logger returned hooks")
	}
	if nilLogger.WriteErrors() != 0 {
		t.Error("nil logger WriteErrors != 0")
	}
}

func TestAuditErrorRedactsSecretBearingCalls(t *testing.T) {
	var buf bytes.Buffer
	l := New(&buf, false)
	h := l.Wrap(tool("manage_provision", false), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return mcp.NewToolResultError("ACS error 400: SyntaxError: Unexpected identifier 'SUPERSECRET'"), nil
	})
	res, err := h(context.Background(), call("manage_provision", map[string]any{
		"name":   "wifi",
		"script": "const password = unquoted SUPERSECRET;",
	}))
	if err != nil || res == nil || !res.IsError {
		t.Fatalf("unexpected handler result: res=%v err=%v", res, err)
	}
	// Detailed error is preserved for the MCP caller.
	if got := resultText(res); !strings.Contains(got, "SUPERSECRET") {
		t.Errorf("tool response lost detailed error: %q", got)
	}
	// Audit log must not contain the leaked script content.
	if strings.Contains(buf.String(), "SUPERSECRET") {
		t.Fatalf("audit line leaked script error text: %s", buf.String())
	}
	evs := events(t, &buf)
	if len(evs) != 1 || evs[0].Outcome != "error" || !strings.HasPrefix(evs[0].Error, "ACS error 400") {
		t.Errorf("audit event = %+v", evs)
	}

	// Refused schema failure on a secret-bearing call is also redacted.
	buf.Reset()
	hooks := l.Hooks(map[string]string{"manage_provision": "write"})
	badReq := call("manage_provision", map[string]any{"script": "const k = 'TOPSECRET';"})
	for _, hook := range hooks.OnAfterCallTool {
		hook(context.Background(), 1, &badReq, mcp.NewToolResultError("input schema validation failed: 'TOPSECRET'"))
	}
	if strings.Contains(buf.String(), "TOPSECRET") {
		t.Fatalf("refused audit line leaked secret: %s", buf.String())
	}
}

func TestRedactQueryFiltersSecrets(t *testing.T) {
	cases := []struct {
		name  string
		query any
		leak  string
		keep  string
	}{
		{
			name:  "direct sensitive field",
			query: `{"Device.WiFi.AccessPoint.1.Security.KeyPassphrase._value":"myWifiPass99","_tags":"pilot"}`,
			leak:  "myWifiPass99",
			keep:  "pilot",
		},
		{
			name:  "nested operator under sensitive field",
			query: `{"$and":[{"Device.WiFi.AccessPoint.1.Security.KeyPassphrase._value":{"$regex":"nestedSecret"}},{"_tags":"lab"}]}`,
			leak:  "nestedSecret",
			keep:  "lab",
		},
		{
			name:  "map query",
			query: map[string]any{"Device.X.Password._value": map[string]any{"$in": []any{"pw1", "pw2"}}},
			leak:  "pw1",
			keep:  "[REDACTED]",
		},
		{
			name:  "unparseable query digested",
			query: "not json secretPass123",
			leak:  "secretPass123",
			keep:  "sha256",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := Redact(map[string]any{"query": tc.query})
			b, _ := json.Marshal(got)
			s := string(b)
			if strings.Contains(s, tc.leak) {
				t.Errorf("redacted query leaked %q: %s", tc.leak, s)
			}
			if !strings.Contains(s, tc.keep) {
				t.Errorf("redacted query lost %q: %s", tc.keep, s)
			}
		})
	}
}

type failWriter struct{ err error }

func (f failWriter) Write([]byte) (int, error) { return 0, f.err }

type shortWriter struct{}

func (shortWriter) Write(p []byte) (int, error) { return len(p) - 1, nil }

func TestWriteFailuresAreReportedWithoutBreakingTool(t *testing.T) {
	var reported []error
	l := New(failWriter{err: errors.New("disk full")}, false)
	l.onWriteErr = func(err error) { reported = append(reported, err) }

	h := l.Wrap(tool("reboot_device", false), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return mcp.NewToolResultText("rebooted"), nil
	})
	res, err := h(context.Background(), call("reboot_device", map[string]any{"device_id": "dev-1"}))
	if err != nil || res == nil || res.IsError {
		t.Fatalf("audit write failure broke completed action: res=%v err=%v", res, err)
	}
	if l.WriteErrors() != 1 || len(reported) != 1 || !strings.Contains(reported[0].Error(), "disk full") {
		t.Errorf("write error not reported: count=%d reported=%v", l.WriteErrors(), reported)
	}

	l2 := New(shortWriter{}, false)
	var shortErr error
	l2.onWriteErr = func(err error) { shortErr = err }
	l2.write(Event{Tool: "x"})
	if l2.WriteErrors() != 1 || shortErr == nil {
		t.Errorf("short write not reported: count=%d err=%v", l2.WriteErrors(), shortErr)
	}
}
