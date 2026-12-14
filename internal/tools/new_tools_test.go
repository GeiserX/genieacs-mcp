package tools

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

type recorded struct{ method, path, body, ctype string }

func recorder(status int, reply string, got *[]recorded) http.HandlerFunc {
	return existing(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		*got = append(*got, recorded{r.Method, r.URL.EscapedPath(), string(b), r.Header.Get("Content-Type")})
		w.WriteHeader(status)
		w.Write([]byte(reply))
	})
}

func TestFactoryReset_queues_the_task(t *testing.T) {
	var got []recorded
	acs, cleanup := newTestACS(t, recorder(http.StatusAccepted, `{"_id":"task-5","name":"factoryReset"}`, &got))
	defer cleanup()
	_, handler := NewFactoryReset(acs)
	result := callTool(t, handler, map[string]any{"device_id": "202BC1-BM632w-000001"})
	if result.IsError {
		t.Fatalf("error: %s", resultText(t, result))
	}
	out := structured[TaskOutput](t, result)
	if out.Status != "queued" || out.TaskID != "task-5" {
		t.Errorf("got %+v", out)
	}
	if len(got) != 1 || got[0].method != "POST" || got[0].path != "/devices/202BC1-BM632w-000001/tasks" || got[0].body != `{"name":"factoryReset"}` {
		t.Errorf("NBI calls: %+v", got)
	}
}

func TestFactoryReset_errors(t *testing.T) {
	acs, cleanup := newTestACS(t, errHandler(http.StatusNotFound, "No such device"))
	defer cleanup()
	_, handler := NewFactoryReset(acs)
	if r := callTool(t, handler, map[string]any{}); !r.IsError {
		t.Error("missing device_id accepted")
	}
	r := callTool(t, handler, map[string]any{"device_id": "nope"})
	if !r.IsError || !strings.Contains(resultText(t, r), "ACS error 404") {
		t.Errorf("404: %+v", r)
	}
}

func TestDeleteFault(t *testing.T) {
	var got []recorded
	acs, cleanup := newTestACS(t, recorder(http.StatusOK, "", &got))
	defer cleanup()
	_, handler := NewDeleteFault(acs)

	r := callTool(t, handler, map[string]any{"fault_id": "202BC1-BM632w-000001:default"})
	if r.IsError || !strings.Contains(resultText(t, r), "cleared") {
		t.Fatalf("got %+v", r)
	}
	if len(got) != 1 || got[0].method != "DELETE" || got[0].path != "/faults/202BC1-BM632w-000001:default" {
		t.Errorf("NBI calls: %+v", got)
	}
	for _, bad := range []string{"no-channel", ":default", "dev:"} {
		if r := callTool(t, handler, map[string]any{"fault_id": bad}); !r.IsError {
			t.Errorf("fault_id %q accepted", bad)
		}
	}
	if r := callTool(t, handler, map[string]any{}); !r.IsError {
		t.Error("missing fault_id accepted")
	}
	if len(got) != 1 {
		t.Errorf("bad ids reached GenieACS: %+v", got)
	}

	// GenieACS answers 200 to deleting a fault that does not exist; the tool
	// must not claim it cleared one.
	acs2, cleanup2 := newTestACS(t, okHandler("[]"))
	defer cleanup2()
	_, handler2 := NewDeleteFault(acs2)
	if r := callTool(t, handler2, map[string]any{"fault_id": "d:default"}); !r.IsError || !strings.Contains(resultText(t, r), `GenieACS has no fault with id "d:default"`) {
		t.Errorf("missing fault: %+v", r)
	}
}

func TestManageVirtualParameter(t *testing.T) {
	var got []recorded
	acs, cleanup := newTestACS(t, recorder(http.StatusOK, "", &got))
	defer cleanup()
	_, handler := NewManageVirtualParameter(acs)

	script := "return {writable:false, value:['1.2.3.4','xsd:string']};"
	r := callTool(t, handler, map[string]any{"action": "put", "name": "wanIp", "script": script})
	if r.IsError || resultText(t, r) != `Virtual parameter "wanIp" saved. ACS response: ` {
		t.Fatalf("put: %+v", r)
	}
	r = callTool(t, handler, map[string]any{"action": "delete", "name": "wanIp"})
	if r.IsError || !strings.Contains(resultText(t, r), `Virtual parameter "wanIp" deleted`) {
		t.Fatalf("delete: %+v", r)
	}
	want := []recorded{
		{"PUT", "/virtual_parameters/wanIp", script, "application/javascript"},
		{"DELETE", "/virtual_parameters/wanIp", "", ""},
	}
	if len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("NBI calls: %+v", got)
	}
	for _, args := range []map[string]any{
		{"action": "put", "name": "wanIp"},
		{"action": "rename", "name": "wanIp"},
		{"name": "wanIp"},
		{"action": "delete"},
	} {
		if r := callTool(t, handler, args); !r.IsError {
			t.Errorf("%v accepted", args)
		}
	}
}
