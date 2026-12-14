package client

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestNewACS(t *testing.T) {
	acs := NewACS("http://localhost:7557", "admin", "pass")
	if acs.base.String() != "http://localhost:7557" {
		t.Errorf("expected base http://localhost:7557, got %s", acs.base)
	}
	if acs.user != "admin" {
		t.Errorf("expected user admin, got %s", acs.user)
	}
	if acs.pass != "pass" {
		t.Errorf("expected pass pass, got %s", acs.pass)
	}
	if acs.hc == nil {
		t.Error("expected non-nil http client")
	}
}

func TestBuildURL(t *testing.T) {
	acs := NewACS("http://localhost:7557", "", "")

	tests := []struct {
		name     string
		path     string
		query    map[string]string
		expected string
	}{
		{
			name:     "simple path",
			path:     "/devices/",
			query:    nil,
			expected: "http://localhost:7557/devices/",
		},
		{
			name:     "path with query",
			path:     "/devices/",
			query:    map[string]string{"query": `{"_id":"test"}`},
			expected: "http://localhost:7557/devices/?query=%7B%22_id%22%3A%22test%22%7D",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			q := make(map[string][]string)
			for k, v := range tt.query {
				q[k] = []string{v}
			}
			result := acs.buildURL(tt.path, q)
			if result != tt.expected {
				t.Errorf("expected %s, got %s", tt.expected, result)
			}
		})
	}
}

func TestGetDevice(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			t.Errorf("expected GET, got %s", r.Method)
		}
		if r.URL.Path != "/devices/" {
			t.Errorf("expected /devices/, got %s", r.URL.Path)
		}
		query := r.URL.Query().Get("query")
		if query != `{"_id":"device-001"}` {
			t.Errorf("unexpected query: %s", query)
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode([]map[string]string{{"_id": "device-001"}})
	}))
	defer server.Close()

	acs := NewACS(server.URL, "", "")
	body, err := acs.GetDevice(ctx(), "device-001")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(body) == 0 {
		t.Error("expected non-empty response body")
	}
}

func TestGetDevice_WithAuth(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pass, ok := r.BasicAuth()
		if !ok || user != "admin" || pass != "secret" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`[{"_id":"device-001"}]`))
	}))
	defer server.Close()

	acs := NewACS(server.URL, "admin", "secret")
	body, err := acs.GetDevice(ctx(), "device-001")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(body) == 0 {
		t.Error("expected non-empty response body")
	}
}

func TestGetDevice_NoAuth(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Verify no auth header when user is empty
		_, _, ok := r.BasicAuth()
		if ok {
			t.Error("did not expect basic auth to be set")
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`[]`))
	}))
	defer server.Close()

	acs := NewACS(server.URL, "", "")
	_, err := acs.GetDevice(ctx(), "test")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestGetDevice_ServerError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte("internal error"))
	}))
	defer server.Close()

	acs := NewACS(server.URL, "", "")
	_, err := acs.GetDevice(ctx(), "device-001")
	if err == nil {
		t.Fatal("expected error for 500 status")
	}
	if err.Error() != "ACS error 500: GenieACS failed to handle the request; try again, and check the GenieACS logs if it persists. GenieACS said: internal error" {
		t.Errorf("unexpected error message: %s", err.Error())
	}
}

func TestGetFileByName(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/files" {
			t.Errorf("expected /files, got %s", r.URL.Path)
		}
		query := r.URL.Query().Get("query")
		if query != `{"filename":"firmware.bin"}` {
			t.Errorf("unexpected query: %s", query)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`[{"filename":"firmware.bin","_id":"abc123"}]`))
	}))
	defer server.Close()

	acs := NewACS(server.URL, "", "")
	body, err := acs.GetFileByName(ctx(), "firmware.bin")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(body) == 0 {
		t.Error("expected non-empty response body")
	}
}

func TestGetTasksForDevice(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/tasks" {
			t.Errorf("expected /tasks, got %s", r.URL.Path)
		}
		query := r.URL.Query().Get("query")
		if query != `{"device":"dev-001"}` {
			t.Errorf("unexpected query: %s", query)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`[]`))
	}))
	defer server.Close()

	acs := NewACS(server.URL, "", "")
	body, err := acs.GetTasksForDevice(ctx(), "dev-001")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if string(body) != "[]" {
		t.Errorf("expected [], got %s", string(body))
	}
}

func TestListDeviceSummaries(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/devices" {
			t.Errorf("expected /devices, got %s", r.URL.Path)
		}
		limit := r.URL.Query().Get("limit")
		if limit != "100" {
			t.Errorf("expected limit 100, got %s", limit)
		}
		proj := r.URL.Query().Get("projection")
		if !strings.Contains(proj, "_lastInform") || strings.Contains(proj, "summary.") {
			t.Errorf("unexpected projection: %s", proj)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`[{"_id":"dev-001"}]`))
	}))
	defer server.Close()

	acs := NewACS(server.URL, "", "")
	body, err := acs.ListDeviceSummaries(ctx(), 100)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(body) == 0 {
		t.Error("expected non-empty response body")
	}
}

func TestListDeviceSummaries_NoLimit(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		limit := r.URL.Query().Get("limit")
		if limit != "" {
			t.Errorf("expected no limit param, got %s", limit)
		}
		w.Write([]byte(`[]`))
	}))
	defer server.Close()

	acs := NewACS(server.URL, "", "")
	_, err := acs.ListDeviceSummaries(ctx(), 0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestRebootDevice(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			t.Errorf("expected POST, got %s", r.Method)
		}
		// Verify the body contains reboot task
		var body map[string]any
		json.NewDecoder(r.Body).Decode(&body)
		if body["name"] != "reboot" {
			t.Errorf("expected reboot task, got %v", body["name"])
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"_id":"task-001"}`))
	}))
	defer server.Close()

	acs := NewACS(server.URL, "", "")
	body, err := acs.RebootDevice(ctx(), "dev-001")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(body.Body) == 0 {
		t.Error("expected non-empty response body")
	}
}

func TestDownloadFirmware(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			t.Errorf("expected POST, got %s", r.Method)
		}
		var body map[string]any
		json.NewDecoder(r.Body).Decode(&body)
		if body["name"] != "download" {
			t.Errorf("expected download task, got %v", body["name"])
		}
		if body["file"] != "file-001" {
			t.Errorf("expected file file-001, got %v", body["file"])
		}
		if body["targetFileName"] != "firmware.bin" {
			t.Errorf("expected targetFileName firmware.bin, got %v", body["targetFileName"])
		}
		w.Write([]byte(`{"_id":"task-002"}`))
	}))
	defer server.Close()

	acs := NewACS(server.URL, "", "")
	body, err := acs.DownloadFirmware(ctx(), "dev-001", "file-001", "firmware.bin")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(body.Body) == 0 {
		t.Error("expected non-empty response body")
	}
}

func TestDownloadFirmware_NoFilename(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		json.NewDecoder(r.Body).Decode(&body)
		if _, ok := body["targetFileName"]; ok {
			t.Error("did not expect targetFileName key when empty")
		}
		w.Write([]byte(`{"_id":"task-003"}`))
	}))
	defer server.Close()

	acs := NewACS(server.URL, "", "")
	_, err := acs.DownloadFirmware(ctx(), "dev-001", "file-001", "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestRefreshParameter(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			t.Errorf("expected POST, got %s", r.Method)
		}
		var body map[string]any
		json.NewDecoder(r.Body).Decode(&body)
		if body["name"] != "getParameterValues" {
			t.Errorf("expected getParameterValues task, got %v", body["name"])
		}
		params, ok := body["parameterNames"].([]any)
		if !ok || len(params) != 1 || params[0] != "Device.DeviceInfo.SerialNumber" {
			t.Errorf("unexpected parameterNames: %v", body["parameterNames"])
		}
		w.Write([]byte(`{"_id":"task-004"}`))
	}))
	defer server.Close()

	acs := NewACS(server.URL, "", "")
	body, err := acs.RefreshParameter(ctx(), "dev-001", "Device.DeviceInfo.SerialNumber")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(body.Body) == 0 {
		t.Error("expected non-empty response body")
	}
}

func TestSetParameterValues(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			t.Errorf("expected POST, got %s", r.Method)
		}
		var body map[string]any
		json.NewDecoder(r.Body).Decode(&body)
		if body["name"] != "setParameterValues" {
			t.Errorf("expected setParameterValues task, got %v", body["name"])
		}
		pv, ok := body["parameterValues"].([]any)
		if !ok || len(pv) != 1 {
			t.Errorf("unexpected parameterValues: %v", body["parameterValues"])
		}
		w.Write([]byte(`{"_id":"task-005"}`))
	}))
	defer server.Close()

	acs := NewACS(server.URL, "", "")
	pv := json.RawMessage(`[["Device.WiFi.SSID","TestSSID","xsd:string"]]`)
	body, err := acs.SetParameterValues(ctx(), "dev-001", pv)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(body.Body) == 0 {
		t.Error("expected non-empty response body")
	}
}

func TestGetDeviceParameters(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			t.Errorf("expected GET, got %s", r.Method)
		}
		if r.URL.Path != "/devices/" {
			t.Errorf("expected /devices/, got %s", r.URL.Path)
		}
		proj := r.URL.Query().Get("projection")
		if proj != "Device.DeviceInfo.SoftwareVersion" {
			t.Errorf("unexpected projection: %s", proj)
		}
		w.Write([]byte(`[{"_id":"dev-001","Device.DeviceInfo.SoftwareVersion":{"_value":"1.0"}}]`))
	}))
	defer server.Close()

	acs := NewACS(server.URL, "", "")
	body, err := acs.GetDeviceParameters(ctx(), "dev-001", "Device.DeviceInfo.SoftwareVersion")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(body) == 0 {
		t.Error("expected non-empty response body")
	}
}

func TestListPresets(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/presets" {
			t.Errorf("expected /presets, got %s", r.URL.Path)
		}
		w.Write([]byte(`[{"_id":"preset-1","weight":0}]`))
	}))
	defer server.Close()

	acs := NewACS(server.URL, "", "")
	body, err := acs.ListPresets(ctx())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(body) == 0 {
		t.Error("expected non-empty response body")
	}
}

func TestPutPreset(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "PUT" {
			t.Errorf("expected PUT, got %s", r.Method)
		}
		if r.URL.Path != "/presets/test-preset" {
			t.Errorf("expected /presets/test-preset, got %s", r.URL.Path)
		}
		if r.Header.Get("Content-Type") != "application/json" {
			t.Errorf("expected application/json content type, got %s", r.Header.Get("Content-Type"))
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	acs := NewACS(server.URL, "", "")
	_, err := acs.PutPreset(ctx(), "test-preset", []byte(`{"weight":0}`))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestDeletePreset(t *testing.T) {
	server := httptest.NewServer(existing(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "DELETE" {
			t.Errorf("expected DELETE, got %s", r.Method)
		}
		if r.URL.Path != "/presets/test-preset" {
			t.Errorf("expected /presets/test-preset, got %s", r.URL.Path)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	acs := NewACS(server.URL, "", "")
	_, err := acs.DeletePreset(ctx(), "test-preset")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestListProvisions(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/provisions" {
			t.Errorf("expected /provisions, got %s", r.URL.Path)
		}
		w.Write([]byte(`[{"_id":"prov-1","script":"log('hi');"}]`))
	}))
	defer server.Close()

	acs := NewACS(server.URL, "", "")
	body, err := acs.ListProvisions(ctx())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(body) == 0 {
		t.Error("expected non-empty response body")
	}
}

func TestPutProvision(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "PUT" {
			t.Errorf("expected PUT, got %s", r.Method)
		}
		if r.URL.Path != "/provisions/my-prov" {
			t.Errorf("expected /provisions/my-prov, got %s", r.URL.Path)
		}
		if r.Header.Get("Content-Type") != "application/javascript" {
			t.Errorf("expected application/javascript, got %s", r.Header.Get("Content-Type"))
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	acs := NewACS(server.URL, "", "")
	_, err := acs.PutProvision(ctx(), "my-prov", "log('hello');")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestDeleteProvision(t *testing.T) {
	server := httptest.NewServer(existing(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "DELETE" {
			t.Errorf("expected DELETE, got %s", r.Method)
		}
		if r.URL.Path != "/provisions/my-prov" {
			t.Errorf("expected /provisions/my-prov, got %s", r.URL.Path)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	acs := NewACS(server.URL, "", "")
	_, err := acs.DeleteProvision(ctx(), "my-prov")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestGetFaultsForDevice(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/faults" {
			t.Errorf("expected /faults, got %s", r.URL.Path)
		}
		query := r.URL.Query().Get("query")
		if query != `{"_id":{"$regex":"^dev-001:"}}` {
			t.Errorf("unexpected query: %s", query)
		}
		w.Write([]byte(`[]`))
	}))
	defer server.Close()

	acs := NewACS(server.URL, "", "")
	body, err := acs.GetFaultsForDevice(ctx(), "dev-001")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if string(body) != "[]" {
		t.Errorf("expected [], got %s", string(body))
	}
}

func TestSearchDevices(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/devices" {
			t.Errorf("expected /devices, got %s", r.URL.Path)
		}
		query := r.URL.Query().Get("query")
		if query != `{"_tags":"office"}` {
			t.Errorf("unexpected query: %s", query)
		}
		limit := r.URL.Query().Get("limit")
		if limit != "10" {
			t.Errorf("expected limit 10, got %s", limit)
		}
		w.Write([]byte(`[{"_id":"dev-001"}]`))
	}))
	defer server.Close()

	acs := NewACS(server.URL, "", "")
	body, err := acs.SearchDevices(ctx(), `{"_tags":"office"}`, SearchOptions{Limit: 10})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(body) == 0 {
		t.Error("expected non-empty response body")
	}
}

func TestAddTag(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			t.Errorf("expected POST, got %s", r.Method)
		}
		if r.URL.Path != "/devices/dev-001/tags/office" {
			t.Errorf("expected /devices/dev-001/tags/office, got %s", r.URL.Path)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	acs := NewACS(server.URL, "", "")
	_, err := acs.AddTag(ctx(), "dev-001", "office")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestRemoveTag(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "DELETE" {
			t.Errorf("expected DELETE, got %s", r.Method)
		}
		if r.URL.Path != "/devices/dev-001/tags/office" {
			t.Errorf("expected /devices/dev-001/tags/office, got %s", r.URL.Path)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	acs := NewACS(server.URL, "", "")
	_, err := acs.RemoveTag(ctx(), "dev-001", "office")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestConnectionRequest(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			t.Errorf("expected POST, got %s", r.Method)
		}
		if r.URL.Query().Get("connection_request") == "" && !r.URL.Query().Has("connection_request") {
			t.Error("expected connection_request query param")
		}
		if r.ContentLength > 0 {
			t.Error("expected empty body for connection request")
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	acs := NewACS(server.URL, "", "")
	_, err := acs.ConnectionRequest(ctx(), "dev-001")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestDeleteTask(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "DELETE" {
			t.Errorf("expected DELETE, got %s", r.Method)
		}
		if r.URL.Path != "/tasks/task-001" {
			t.Errorf("expected /tasks/task-001, got %s", r.URL.Path)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	acs := NewACS(server.URL, "", "")
	_, err := acs.DeleteTask(ctx(), "task-001")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestRetryTask(t *testing.T) {
	server := httptest.NewServer(existing(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			t.Errorf("expected POST, got %s", r.Method)
		}
		if r.URL.Path != "/tasks/task-001/retry" {
			t.Errorf("expected /tasks/task-001/retry, got %s", r.URL.Path)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	acs := NewACS(server.URL, "", "")
	_, err := acs.RetryTask(ctx(), "task-001")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestDeleteTask_DeviceInSession(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
		w.Write([]byte("device in session"))
	}))
	defer server.Close()

	acs := NewACS(server.URL, "", "")
	_, err := acs.DeleteTask(ctx(), "task-001")
	if err == nil {
		t.Fatal("expected error for 503 status")
	}
	if err.Error() != "ACS error 503: GenieACS is busy, often because the device is in a session right now; try again in a few seconds. GenieACS said: device in session" {
		t.Errorf("unexpected error: %s", err.Error())
	}
}

func TestGetDevice_NetworkError(t *testing.T) {
	// Use a closed server to trigger a network-level error (connection refused)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	serverURL := server.URL
	server.Close() // close immediately so connections are refused

	acs := NewACS(serverURL, "", "")
	_, err := acs.GetDevice(ctx(), "dev-001")
	if err == nil {
		t.Fatal("expected network error when server is closed")
	}
}

func TestNewACS_PanicsOnInvalidURL(t *testing.T) {
	defer func() {
		r := recover()
		if r == nil {
			t.Skip("url.Parse did not reject the URL; Go's parser is very permissive")
		}
	}()
	// Go's url.Parse is extremely permissive; a control character URL is
	// one of the few inputs that causes it to return an error.
	NewACS("http://host\x00invalid", "", "")
}

func TestGetDeviceParameters_EmptyProjection(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		proj := r.URL.Query().Get("projection")
		if proj != "" {
			t.Errorf("expected empty projection, got %s", proj)
		}
		w.Write([]byte(`[{"_id":"dev-001"}]`))
	}))
	defer server.Close()

	acs := NewACS(server.URL, "", "")
	body, err := acs.GetDeviceParameters(ctx(), "dev-001", "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(body) == 0 {
		t.Error("expected non-empty body")
	}
}

func TestJsonQueryVal_EscapesSpecialCharacters(t *testing.T) {
	result := jsonQueryVal("key", `value"with\special`)
	if result != `{"key":"value\"with\\special"}` {
		t.Errorf("unexpected result: %s", result)
	}
}

func TestSearchDevices_NoLimit(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		limit := r.URL.Query().Get("limit")
		if limit != "" {
			t.Errorf("expected no limit param, got %s", limit)
		}
		w.Write([]byte(`[]`))
	}))
	defer server.Close()

	acs := NewACS(server.URL, "", "")
	_, err := acs.SearchDevices(ctx(), `{"_id":"x"}`, SearchOptions{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func ctx() context.Context { return context.Background() }

// GenieACS escapes every non-alphanumeric character of a device id, so real
// ids carry "%XX" sequences. Each path segment must reach the NBI escaped
// exactly once, or the NBI answers "No such device" (or stores a tag under a
// mangled name).
func TestPathSegmentsAreEscapedOnce(t *testing.T) {
	ids := []string{"00259E-HG8245H%2D5-SN0001", "dev with space", "a/b", "plain-001"}
	for _, id := range ids {
		t.Run(id, func(t *testing.T) {
			var gotPath, gotEscaped string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotPath, gotEscaped = r.URL.Path, r.URL.EscapedPath()
				w.Write([]byte(`{}`))
			}))
			defer server.Close()
			acs := NewACS(server.URL, "", "")

			if _, err := acs.RebootDevice(ctx(), id); err != nil {
				t.Fatal(err)
			}
			if want := "/devices/" + id + "/tasks"; gotPath != want {
				t.Errorf("NBI decoded path %q, want %q", gotPath, want)
			}
			if want := "/devices/" + url.PathEscape(id) + "/tasks"; gotEscaped != want {
				t.Errorf("NBI received %q, want %q", gotEscaped, want)
			}

			if _, err := acs.AddTag(ctx(), id, "floor 2"); err != nil {
				t.Fatal(err)
			}
			if want := "/devices/" + id + "/tags/floor 2"; gotPath != want {
				t.Errorf("tag path decoded to %q, want %q", gotPath, want)
			}
		})
	}
}

func TestBaseURLPathPrefixIsKept(t *testing.T) {
	var got string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.URL.Path
		w.Write([]byte(`[]`))
	}))
	defer server.Close()

	acs := NewACS(server.URL+"/nbi/", "", "")
	if _, err := acs.DeleteTask(ctx(), "t1"); err != nil {
		t.Fatal(err)
	}
	if got != "/nbi/tasks/t1" {
		t.Errorf("path = %q, want /nbi/tasks/t1", got)
	}
}

func TestGetFaultsForDevice_QuotesRegexMetacharacters(t *testing.T) {
	var got string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.URL.Query().Get("query")
		w.Write([]byte(`[]`))
	}))
	defer server.Close()

	acs := NewACS(server.URL, "", "")
	if _, err := acs.GetFaultsForDevice(ctx(), ".*"); err != nil {
		t.Fatal(err)
	}
	if want := `{"_id":{"$regex":"^\\.\\*:"}}`; got != want {
		t.Errorf("faults query = %s, want %s", got, want)
	}
}

func TestResponseSizeIsCapped(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(strings.Repeat("x", 11)))
	}))
	defer server.Close()

	acs := NewACS(server.URL, "", "")
	acs.SetMaxResponseBytes(10)
	if _, err := acs.ListPresets(ctx()); !errors.Is(err, ErrResponseTooLarge) {
		t.Errorf("11-byte body with a 10-byte cap: err = %v, want ErrResponseTooLarge", err)
	}
	acs.SetMaxResponseBytes(11)
	if body, err := acs.ListPresets(ctx()); err != nil || len(body) != 11 {
		t.Errorf("11-byte body with an 11-byte cap: len %d, err %v", len(body), err)
	}
}

func TestErrorBodyIsTrimmed(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte(strings.Repeat("e", 10000)))
	}))
	defer server.Close()

	_, err := NewACS(server.URL, "", "").ListPresets(ctx())
	// The status hint is at most about 200 bytes; the body is capped.
	if err == nil || len(err.Error()) > maxErrorBody+256 {
		t.Errorf("error is %d bytes long, want at most %d", len(err.Error()), maxErrorBody+256)
	}
}

func TestTransportErrorNamesNoAddress(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	addr := strings.TrimPrefix(server.URL, "http://")
	server.Close()

	_, err := NewACS(server.URL, "", "").GetDevice(ctx(), "dev-001")
	if err == nil {
		t.Fatal("expected an error from a closed server")
	}
	if strings.Contains(err.Error(), addr) || strings.Contains(err.Error(), "127.0.0.1") {
		t.Errorf("error %q leaks the NBI address", err)
	}
}

func TestTaskResultReportsWhetherTheDeviceRanIt(t *testing.T) {
	for _, tc := range []struct {
		status int
		done   bool
	}{{http.StatusOK, true}, {http.StatusAccepted, false}} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(tc.status)
			w.Write([]byte(`{"_id":"task-9"}`))
		}))
		res, err := NewACS(server.URL, "", "").RebootDevice(ctx(), "dev-001")
		server.Close()
		if err != nil {
			t.Fatal(err)
		}
		if res.Done() != tc.done || res.Status != tc.status {
			t.Errorf("status %d: Done() = %v, want %v", tc.status, res.Done(), tc.done)
		}
	}
}

func TestStatusErrorHints(t *testing.T) {
	for code, want := range map[int]string{
		401: "check ACS_USER and ACS_PASS",
		403: "may not do this",
		404: "has no such item",
		503: "GenieACS is busy",
		504: "did not answer the connection request",
		500: "failed to handle the request",
		418: "ACS error 418. GenieACS said: teapot",
	} {
		err := &StatusError{Code: code, Body: "teapot"}
		if !strings.Contains(err.Error(), want) {
			t.Errorf("%d: %q does not contain %q", code, err.Error(), want)
		}
		if !strings.HasPrefix(err.Error(), fmt.Sprintf("ACS error %d", code)) {
			t.Errorf("%d: %q does not start with the status", code, err.Error())
		}
	}
	if got := (&StatusError{Code: 404}).Error(); strings.Contains(got, "GenieACS said") {
		t.Errorf("empty body still quoted: %q", got)
	}
}

func TestStatusErrorIsTyped(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer server.Close()
	_, err := NewACS(server.URL, "u", "wrong").ListPresets(ctx())
	var se *StatusError
	if !errors.As(err, &se) || se.Code != http.StatusUnauthorized {
		t.Fatalf("err = %v, want a *StatusError with code 401", err)
	}
}

func TestReadOnlyRefusesEveryWriteWithoutTraffic(t *testing.T) {
	var writes, reads int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			reads++
		} else {
			writes++
		}
		w.Write([]byte("[]"))
	}))
	defer server.Close()

	acs := NewACS(server.URL, "", "")
	acs.SetReadOnly(true)
	if !acs.ReadOnly() {
		t.Fatal("ReadOnly() = false after SetReadOnly(true)")
	}
	c := ctx()
	calls := map[string]func() error{
		"RebootDevice":           func() error { _, err := acs.RebootDevice(c, "d"); return err },
		"FactoryReset":           func() error { _, err := acs.FactoryReset(c, "d"); return err },
		"DownloadFirmware":       func() error { _, err := acs.DownloadFirmware(c, "d", "f", ""); return err },
		"RefreshParameter":       func() error { _, err := acs.RefreshParameter(c, "d", "p"); return err },
		"SetParameterValues":     func() error { _, err := acs.SetParameterValues(c, "d", []byte(`[["a","b"]]`)); return err },
		"PutPreset":              func() error { _, err := acs.PutPreset(c, "p", []byte("{}")); return err },
		"DeletePreset":           func() error { _, err := acs.DeletePreset(c, "p"); return err },
		"PutProvision":           func() error { _, err := acs.PutProvision(c, "p", "x"); return err },
		"DeleteProvision":        func() error { _, err := acs.DeleteProvision(c, "p"); return err },
		"PutVirtualParameter":    func() error { _, err := acs.PutVirtualParameter(c, "v", "x"); return err },
		"DeleteVirtualParameter": func() error { _, err := acs.DeleteVirtualParameter(c, "v"); return err },
		"AddTag":                 func() error { _, err := acs.AddTag(c, "d", "t"); return err },
		"RemoveTag":              func() error { _, err := acs.RemoveTag(c, "d", "t"); return err },
		"ConnectionRequest":      func() error { _, err := acs.ConnectionRequest(c, "d"); return err },
		"DeleteTask":             func() error { _, err := acs.DeleteTask(c, "t"); return err },
		"RetryTask":              func() error { _, err := acs.RetryTask(c, "t"); return err },
		"DeleteFault":            func() error { _, err := acs.DeleteFault(c, "d:default"); return err },
	}
	for name, call := range calls {
		if err := call(); !errors.Is(err, ErrReadOnly) {
			t.Errorf("%s: err = %v, want ErrReadOnly", name, err)
		}
	}
	if writes != 0 {
		t.Errorf("%d write requests reached GenieACS in read-only mode", writes)
	}
	// Reads still work.
	for _, read := range []func() error{
		func() error { _, err := acs.ListPresets(c); return err },
		func() error { _, err := acs.ListFiles(c); return err },
		func() error { _, err := acs.ListVirtualParameters(c); return err },
		func() error { return acs.Ping(c) },
	} {
		if err := read(); err != nil {
			t.Errorf("read in read-only mode: %v", err)
		}
	}
	if reads != 4 {
		t.Errorf("reads = %d, want 4", reads)
	}
}

func TestGetRetriesOnceOn503ButWritesDoNot(t *testing.T) {
	old := retryDelay
	retryDelay = time.Millisecond
	defer func() { retryDelay = old }()

	var gets, posts int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			gets++
			if gets == 1 {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			w.Write([]byte("[]"))
			return
		}
		posts++
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer server.Close()

	acs := NewACS(server.URL, "", "")
	if _, err := acs.ListPresets(ctx()); err != nil {
		t.Fatalf("GET after one 503: %v", err)
	}
	if gets != 2 {
		t.Errorf("gets = %d, want 2", gets)
	}
	if _, err := acs.DeleteTask(ctx(), "t"); err == nil {
		t.Fatal("DELETE with 503: no error")
	}
	if posts != 1 {
		t.Errorf("write attempts = %d, want 1 (writes are never retried)", posts)
	}
}

func TestGetDoesNotRetryOn404(t *testing.T) {
	var gets int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gets++
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()
	if _, err := NewACS(server.URL, "", "").ListPresets(ctx()); err == nil {
		t.Fatal("404: no error")
	}
	if gets != 1 {
		t.Errorf("gets = %d, want 1", gets)
	}
}

func TestNewNBIEndpoints(t *testing.T) {
	type call struct{ method, path, body, ctype string }
	var got []call
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got = append(got, call{r.Method, r.URL.EscapedPath() + "?" + r.URL.RawQuery, string(b), r.Header.Get("Content-Type")})
		w.Write([]byte(`[{"_id":"x"}]`))
	}))
	defer server.Close()
	acs := NewACS(server.URL, "", "")
	c := ctx()
	_, _ = acs.FactoryReset(c, "A-B%2DC")
	_, _ = acs.DeleteFault(c, "A-B%2DC:default")
	_, _ = acs.ListFiles(c)
	_, _ = acs.ListVirtualParameters(c)
	_, _ = acs.PutVirtualParameter(c, "wan ip", "return {writable:false, value:[1,'xsd:int']};")
	_, _ = acs.DeleteVirtualParameter(c, "wan ip")
	_ = acs.Ping(c)
	want := []call{
		{"POST", "/devices/A-B%252DC/tasks?connection_request=&timeout=3000", `{"name":"factoryReset"}`, "application/json"},
		{"GET", "/faults?projection=_id&query=%7B%22_id%22%3A%22A-B%252DC%3Adefault%22%7D", "", ""},
		{"DELETE", "/faults/A-B%252DC:default?", "", ""},
		{"GET", "/files?", "", ""},
		{"GET", "/virtual_parameters?", "", ""},
		{"PUT", "/virtual_parameters/wan%20ip?", "return {writable:false, value:[1,'xsd:int']};", "application/javascript"},
		{"GET", "/virtual_parameters?projection=_id&query=%7B%22_id%22%3A%22wan+ip%22%7D", "", ""},
		{"DELETE", "/virtual_parameters/wan%20ip?", "", ""},
		{"GET", "/devices?limit=1&projection=_id", "", ""},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d calls, want %d: %+v", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("call %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestSetTLSConfigTrustsAPrivateCA(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("[]"))
	}))
	defer server.Close()

	acs := NewACS(server.URL, "", "")
	if err := acs.Ping(ctx()); err == nil {
		t.Fatal("self-signed NBI accepted without its CA")
	}
	pool := x509.NewCertPool()
	pool.AddCert(server.Certificate())
	acs.SetTLSConfig(&tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12})
	if err := acs.Ping(ctx()); err != nil {
		t.Fatalf("with the CA: %v", err)
	}
	acs.SetTLSConfig(nil) // keeps the current settings
	if err := acs.Ping(ctx()); err != nil {
		t.Fatalf("after SetTLSConfig(nil): %v", err)
	}
}

// existing answers the existence lookup (a GET with a query) with one
// document and passes every other request to h.
func existing(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && r.URL.Query().Get("query") != "" {
			w.Write([]byte(`[{"_id":"x"}]`))
			return
		}
		h(w, r)
	}
}

func TestDeletesOfMissingItemsAre404s(t *testing.T) {
	var writes int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writes++
		}
		w.Write([]byte("[]"))
	}))
	defer server.Close()
	acs := NewACS(server.URL, "", "")
	c := ctx()
	for name, call := range map[string]func() error{
		"DeletePreset":           func() error { _, err := acs.DeletePreset(c, "p"); return err },
		"DeleteProvision":        func() error { _, err := acs.DeleteProvision(c, "p"); return err },
		"DeleteVirtualParameter": func() error { _, err := acs.DeleteVirtualParameter(c, "v"); return err },
		"DeleteFault":            func() error { _, err := acs.DeleteFault(c, "d:default"); return err },
		"RetryTask":              func() error { _, err := acs.RetryTask(c, "6b1fe806db551bc054b30ea8"); return err },
	} {
		var se *StatusError
		if err := call(); !errors.As(err, &se) || se.Code != http.StatusNotFound || !strings.Contains(se.Error(), "GenieACS has no ") || strings.Contains(se.Error(), "GenieACS said") {
			t.Errorf("%s of a missing item: err = %v, want a 404 StatusError", name, err)
		}
	}
	if writes != 0 {
		t.Errorf("%d writes sent for items that do not exist", writes)
	}
}

func TestExistenceLookupErrors(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/presets" {
			w.Write([]byte("not json"))
			return
		}
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()
	acs := NewACS(server.URL, "", "")
	if _, err := acs.DeletePreset(ctx(), "p"); err == nil || !strings.Contains(err.Error(), "something other than a list") {
		t.Errorf("non-list lookup: %v", err)
	}
	if _, err := acs.DeleteProvision(ctx(), "p"); err == nil || !strings.Contains(err.Error(), "ACS error 500") {
		t.Errorf("failed lookup: %v", err)
	}
}
