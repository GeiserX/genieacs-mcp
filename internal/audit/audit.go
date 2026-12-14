// Package audit writes one JSON line for every tool call: which tool, on which
// device or item, with which arguments (secrets redacted), how it ended and how
// long it took. Operators ship the lines to their log system to see what an
// assistant did on their ACS.
package audit

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// Event is one audit line.
type Event struct {
	Time       string         `json:"time"`
	Event      string         `json:"event"`
	Tool       string         `json:"tool"`
	Access     string         `json:"access"`
	DeviceID   string         `json:"device_id,omitempty"`
	TaskID     string         `json:"task_id,omitempty"`
	Args       map[string]any `json:"args,omitempty"`
	Outcome    string         `json:"outcome"`
	Status     string         `json:"status,omitempty"`
	Error      string         `json:"error,omitempty"`
	DurationMS int64          `json:"duration_ms"`
	Transport  string         `json:"transport"`
	Remote     string         `json:"remote_addr,omitempty"`
}

// Logger writes audit events as JSON lines. It is safe for concurrent use.
type Logger struct {
	mu         sync.Mutex
	w          io.Writer
	reads      bool
	now        func() time.Time
	onWriteErr func(error)
	writeErrs  atomic.Int64
}

// New returns a Logger writing to w. With reads false, tools that only read
// are not logged.
func New(w io.Writer, reads bool) *Logger {
	return &Logger{
		w:     w,
		reads: reads,
		now:   time.Now,
		onWriteErr: func(err error) {
			log.Printf("genieacs-mcp: audit log write failed: %v", err)
		},
	}
}

// WriteErrors returns the number of audit log write failures observed since
// the logger was created.
func (l *Logger) WriteErrors() int64 {
	if l == nil {
		return 0
	}
	return l.writeErrs.Load()
}

// remoteKey carries the HTTP client address through the request context.
type remoteKey struct{}

// WithRemote returns ctx carrying the address of the HTTP client that made the call.
func WithRemote(ctx context.Context, addr string) context.Context {
	return context.WithValue(ctx, remoteKey{}, addr)
}

// Wrap returns h logging each call of tool. A nil Logger returns h unchanged.
func (l *Logger) Wrap(tool mcp.Tool, h server.ToolHandlerFunc) server.ToolHandlerFunc {
	if l == nil {
		return h
	}
	readOnly := tool.Annotations.ReadOnlyHint != nil && *tool.Annotations.ReadOnlyHint
	if readOnly && !l.reads {
		return h
	}
	access := "write"
	if readOnly {
		access = "read"
	}
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		start := l.now()
		res, err := h(ctx, req)
		args := req.GetArguments()
		ev := Event{
			Time:       start.UTC().Format(time.RFC3339Nano),
			Event:      "tool_call",
			Tool:       tool.Name,
			Access:     access,
			Args:       Redact(args),
			Outcome:    "ok",
			DurationMS: l.now().Sub(start).Milliseconds(),
			Transport:  "stdio",
		}
		if remote, ok := ctx.Value(remoteKey{}).(string); ok {
			ev.Transport, ev.Remote = "http", remote
		}
		ev.DeviceID, _ = args["device_id"].(string)
		ev.TaskID, _ = args["task_id"].(string)
		switch {
		case err != nil:
			ev.Outcome, ev.Error = "error", safeAuditError(args, err.Error())
		case res != nil && res.IsError:
			ev.Outcome, ev.Error = "error", safeAuditError(args, resultText(res))
		case res != nil:
			ev.Status, ev.TaskID = taskFields(res.StructuredContent, ev.TaskID)
		}
		l.write(ev)
		return res, err
	}
}

// Hooks returns server hooks that log the tool calls the server refuses
// before any handler runs: a call to a tool that is not registered (for
// example a write tool in read-only mode) and a call whose arguments fail the
// tool's input schema. access maps every tool name the binary knows to "read"
// or "write"; other names log as "unknown". A nil Logger returns nil.
func (l *Logger) Hooks(access map[string]string) *server.Hooks {
	if l == nil {
		return nil
	}
	h := &server.Hooks{}
	h.AddOnError(func(ctx context.Context, _ any, method mcp.MCPMethod, message any, err error) {
		if req, ok := message.(*mcp.CallToolRequest); ok && method == mcp.MethodToolsCall && err != nil {
			l.refused(ctx, req, access, err.Error())
		}
	})
	h.AddAfterCallTool(func(ctx context.Context, _ any, req *mcp.CallToolRequest, result any) {
		res, ok := result.(*mcp.CallToolResult)
		if !ok || res == nil || !res.IsError {
			return
		}
		// mcp-go answers a schema failure as a tool error without calling the
		// handler, so the wrapped handler never saw it.
		if text := resultText(res); strings.HasPrefix(text, "input schema validation failed") {
			l.refused(ctx, req, access, text)
		}
	})
	return h
}

// refused logs a tool call the server turned away before its handler ran.
func (l *Logger) refused(ctx context.Context, req *mcp.CallToolRequest, access map[string]string, reason string) {
	acc := access[req.Params.Name]
	if acc == "" {
		acc = "unknown"
	}
	if acc == "read" && !l.reads {
		return
	}
	args := req.GetArguments()
	ev := Event{
		Time:      l.now().UTC().Format(time.RFC3339Nano),
		Event:     "tool_call",
		Tool:      req.Params.Name,
		Access:    acc,
		Args:      Redact(args),
		Outcome:   "refused",
		Error:     safeAuditError(args, reason),
		Transport: "stdio",
	}
	if remote, ok := ctx.Value(remoteKey{}).(string); ok {
		ev.Transport, ev.Remote = "http", remote
	}
	ev.DeviceID, _ = args["device_id"].(string)
	ev.TaskID, _ = args["task_id"].(string)
	l.write(ev)
}

func (l *Logger) write(ev Event) {
	b, err := json.Marshal(ev)
	if err != nil {
		b = []byte(fmt.Sprintf(`{"event":"tool_call","tool":%q,"error":"audit event not encodable"}`, ev.Tool))
	}
	line := append(b, '\n')
	l.mu.Lock()
	n, werr := l.w.Write(line)
	l.mu.Unlock()
	if werr == nil && n != len(line) {
		werr = io.ErrShortWrite
	}
	if werr != nil {
		l.writeErrs.Add(1)
		if l.onWriteErr != nil {
			l.onWriteErr(werr)
		}
	}
}

// resultText joins the text content of a tool result, cut to 512 bytes.
func resultText(res *mcp.CallToolResult) string {
	var s string
	for _, c := range res.Content {
		if t, ok := c.(mcp.TextContent); ok {
			s += t.Text
		}
	}
	if len(s) > 512 {
		s = s[:512] + "…"
	}
	return s
}

// taskFields reads status and task_id from a task tool's structured result.
func taskFields(structured any, taskID string) (string, string) {
	if structured == nil {
		return "", taskID
	}
	b, err := json.Marshal(structured)
	if err != nil {
		return "", taskID
	}
	var out struct {
		Status string `json:"status"`
		TaskID string `json:"task_id"`
	}
	if json.Unmarshal(b, &out) != nil {
		return "", taskID
	}
	if out.TaskID != "" {
		taskID = out.TaskID
	}
	return out.Status, taskID
}

// sensitive matches parameter paths and argument names whose values are
// secrets: Wi-Fi keys, passwords, PSKs, tokens.
var sensitive = regexp.MustCompile(`(?i)(pass|secret|key|psk|token|credential|auth)`)

// scriptArgs are arguments that carry a whole document or script. Scripts and
// presets can embed credentials, so only their size and SHA-256 are logged:
// enough to match a change to the version in a repo, without the content.
var scriptArgs = map[string]bool{"script": true, "body": true}

// Redact returns a copy of a tool's arguments that is safe to log: values of
// sensitive TR-069 parameters and arguments are replaced by "[REDACTED]", and
// scripts and preset bodies by their size and digest.
func Redact(args map[string]any) map[string]any {
	if len(args) == 0 {
		return nil
	}
	out := make(map[string]any, len(args))
	for k, v := range args {
		switch {
		case scriptArgs[k]:
			out[k] = digest(v)
		case k == "parameter_values":
			out[k] = redactTuples(v)
		case k == "query":
			out[k] = redactQuery(v)
		case sensitive.MatchString(k):
			out[k] = "[REDACTED]"
		default:
			out[k] = v
		}
	}
	return out
}

func digest(v any) map[string]any {
	var b []byte
	switch x := v.(type) {
	case nil:
		return nil
	case string:
		b = []byte(x)
	default:
		b, _ = json.Marshal(x)
	}
	sum := sha256.Sum256(b)
	return map[string]any{"bytes": len(b), "sha256": hex.EncodeToString(sum[:])}
}

// redactTuples redacts the value of each [path, value, type] tuple whose path
// names a secret. Input it cannot read is logged only as a digest.
func redactTuples(v any) any {
	var tuples [][]any
	switch x := v.(type) {
	case string:
		if json.Unmarshal([]byte(x), &tuples) != nil {
			return digest(x)
		}
	default:
		b, err := json.Marshal(x)
		if err != nil || json.Unmarshal(b, &tuples) != nil {
			return digest(x)
		}
	}
	for _, t := range tuples {
		if len(t) < 2 {
			continue
		}
		if path, ok := t[0].(string); ok && sensitive.MatchString(path) {
			t[1] = "[REDACTED]"
		}
	}
	return tuples
}

// acsStatusPrefix matches the leading "ACS error NNN" diagnostic prefix so
// audit logs keep the HTTP status code without echoing script contents or
// query values returned by GenieACS.
var acsStatusPrefix = regexp.MustCompile(`^ACS error \d+`)

// hasSecretBearingArgs reports whether args contain a script, preset body,
// parameter tuple list, search query, or sensitive key whose values might be
// echoed back inside GenieACS or schema validation error text.
func hasSecretBearingArgs(args map[string]any) bool {
	for k := range args {
		if scriptArgs[k] || k == "parameter_values" || k == "query" || sensitive.MatchString(k) {
			return true
		}
	}
	return false
}

// safeAuditError strips potentially sensitive server diagnostics (such as
// GenieACS script syntax errors echoing secret literals) when the tool call
// carried secret-bearing arguments. Full errors still go to the MCP caller.
func safeAuditError(args map[string]any, msg string) string {
	if !hasSecretBearingArgs(args) {
		return msg
	}
	if prefix := acsStatusPrefix.FindString(msg); prefix != "" {
		return prefix + " (details redacted for secret-bearing arguments)"
	}
	if strings.HasPrefix(msg, "input schema validation failed") {
		return "input schema validation failed (details redacted for secret-bearing arguments)"
	}
	return "error (details redacted for secret-bearing arguments)"
}

// redactQuery parses a MongoDB/GenieACS JSON search filter and redacts any
// predicate value whose field path matches sensitive, including nested
// operators (such as {"$regex": "..."}). Unparseable input is logged only as
// a digest.
func redactQuery(v any) any {
	var parsed any
	asString := false
	switch x := v.(type) {
	case nil:
		return nil
	case string:
		asString = true
		if json.Unmarshal([]byte(x), &parsed) != nil {
			return digest(x)
		}
	default:
		b, err := json.Marshal(x)
		if err != nil || json.Unmarshal(b, &parsed) != nil {
			return digest(x)
		}
	}
	redacted, changed := redactQueryNode(parsed, false)
	if !changed {
		return v
	}
	if asString {
		b, err := json.Marshal(redacted)
		if err != nil {
			return digest(v)
		}
		return string(b)
	}
	return redacted
}

func redactQueryNode(node any, hide bool) (any, bool) {
	switch x := node.(type) {
	case map[string]any:
		out := make(map[string]any, len(x))
		changed := false
		for k, val := range x {
			childHide := hide || (!strings.HasPrefix(k, "$") && sensitive.MatchString(k))
			if childHide {
				nv, _ := redactQueryNode(val, true)
				out[k] = nv
				changed = true
				continue
			}
			nv, c := redactQueryNode(val, false)
			out[k] = nv
			if c {
				changed = true
			}
		}
		return out, changed
	case []any:
		out := make([]any, len(x))
		changed := false
		for i, item := range x {
			nv, c := redactQueryNode(item, hide)
			out[i] = nv
			if c {
				changed = true
			}
		}
		return out, changed
	default:
		if hide {
			return "[REDACTED]", true
		}
		return node, false
	}
}
