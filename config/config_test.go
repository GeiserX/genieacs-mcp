package config

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLoadACSConfig_Defaults(t *testing.T) {
	// Clear any existing env vars
	os.Unsetenv("ACS_URL")
	os.Unsetenv("ACS_USER")
	os.Unsetenv("ACS_PASS")

	cfg := LoadACSConfig()

	if cfg.BaseURL != "http://localhost:7557" {
		t.Errorf("expected default BaseURL http://localhost:7557, got %s", cfg.BaseURL)
	}
	if cfg.User != "" {
		t.Errorf("expected empty default User, got %s", cfg.User)
	}
	if cfg.Pass != "" {
		t.Errorf("expected empty default Pass, got %s", cfg.Pass)
	}
}

func TestLoadACSConfig_EnvOverride(t *testing.T) {
	os.Setenv("ACS_URL", "http://acs.example.com:7557")
	os.Setenv("ACS_USER", "myuser")
	os.Setenv("ACS_PASS", "mypass")
	defer func() {
		os.Unsetenv("ACS_URL")
		os.Unsetenv("ACS_USER")
		os.Unsetenv("ACS_PASS")
	}()

	cfg := LoadACSConfig()

	if cfg.BaseURL != "http://acs.example.com:7557" {
		t.Errorf("expected BaseURL http://acs.example.com:7557, got %s", cfg.BaseURL)
	}
	if cfg.User != "myuser" {
		t.Errorf("expected User myuser, got %s", cfg.User)
	}
	if cfg.Pass != "mypass" {
		t.Errorf("expected Pass mypass, got %s", cfg.Pass)
	}
}

func TestLoadACSConfig_DeviceLimit_Default(t *testing.T) {
	os.Unsetenv("DEVICE_LIMIT")
	cfg := LoadACSConfig()
	if cfg.DeviceLimit != 500 {
		t.Errorf("expected default DeviceLimit 500, got %d", cfg.DeviceLimit)
	}
}

func TestLoadACSConfig_DeviceLimit_Valid(t *testing.T) {
	os.Setenv("DEVICE_LIMIT", "1000")
	defer os.Unsetenv("DEVICE_LIMIT")
	cfg := LoadACSConfig()
	if cfg.DeviceLimit != 1000 {
		t.Errorf("expected DeviceLimit 1000, got %d", cfg.DeviceLimit)
	}
}

func TestLoadACSConfig_DeviceLimit_Invalid(t *testing.T) {
	os.Setenv("DEVICE_LIMIT", "notanumber")
	defer os.Unsetenv("DEVICE_LIMIT")
	cfg := LoadACSConfig()
	if cfg.DeviceLimit != 500 {
		t.Errorf("expected fallback DeviceLimit 500 for invalid input, got %d", cfg.DeviceLimit)
	}
}

func TestLoadACSConfig_DeviceLimit_Negative(t *testing.T) {
	os.Setenv("DEVICE_LIMIT", "-5")
	defer os.Unsetenv("DEVICE_LIMIT")
	cfg := LoadACSConfig()
	if cfg.DeviceLimit != 500 {
		t.Errorf("expected fallback DeviceLimit 500 for negative input, got %d", cfg.DeviceLimit)
	}
}

func TestLoadACSConfig_DeviceLimit_Zero(t *testing.T) {
	os.Setenv("DEVICE_LIMIT", "0")
	defer os.Unsetenv("DEVICE_LIMIT")
	cfg := LoadACSConfig()
	if cfg.DeviceLimit != 500 {
		t.Errorf("expected fallback DeviceLimit 500 for zero input, got %d", cfg.DeviceLimit)
	}
}

func TestGetEnv_Default(t *testing.T) {
	os.Unsetenv("TEST_NONEXISTENT_VAR")
	val := getEnv("TEST_NONEXISTENT_VAR", "default_value")
	if val != "default_value" {
		t.Errorf("expected default_value, got %s", val)
	}
}

func TestGetEnv_Override(t *testing.T) {
	os.Setenv("TEST_EXISTING_VAR", "override_value")
	defer os.Unsetenv("TEST_EXISTING_VAR")

	val := getEnv("TEST_EXISTING_VAR", "default_value")
	if val != "override_value" {
		t.Errorf("expected override_value, got %s", val)
	}
}

func TestGetEnv_EmptyString(t *testing.T) {
	// Empty string should fall back to default
	os.Setenv("TEST_EMPTY_VAR", "")
	defer os.Unsetenv("TEST_EMPTY_VAR")

	val := getEnv("TEST_EMPTY_VAR", "default_value")
	if val != "default_value" {
		t.Errorf("expected default_value for empty env, got %s", val)
	}
}

func TestGetenv_UnexpandedPlaceholderReadsAsUnset(t *testing.T) {
	cases := map[string]string{
		"${ACS_PASS}":       "",
		"${MCP_AUTH_TOKEN}": "",
		" ${OTHER_NAME} ":   "",
		"s3cret":            "s3cret",
		"pw${ACS_PASS}":     "pw${ACS_PASS}",
		"${not a name}":     "${not a name}",
		"$ACS_PASS":         "$ACS_PASS",
		"":                  "",
	}
	for in, want := range cases {
		t.Setenv("GENIEACS_MCP_TEST_VAR", in)
		if got := Getenv("GENIEACS_MCP_TEST_VAR"); got != want {
			t.Errorf("Getenv with %q = %q, want %q", in, got, want)
		}
	}
}

func TestLoadACSConfig_PlaceholderValuesAreUnset(t *testing.T) {
	for _, k := range []string{"ACS_URL", "ACS_USER", "ACS_PASS", "DEVICE_LIMIT"} {
		t.Setenv(k, "${"+k+"}")
	}

	cfg := LoadACSConfig()
	if cfg.BaseURL != "http://localhost:7557" {
		t.Errorf("BaseURL = %q, want the default", cfg.BaseURL)
	}
	if cfg.User != "" || cfg.Pass != "" {
		t.Errorf("placeholder leaked into config: %+v", cfg)
	}
	if cfg.DeviceLimit != 500 {
		t.Errorf("DeviceLimit = %d, want the default 500", cfg.DeviceLimit)
	}
}

func TestLoadACSConfig_LimitsAndTimeout(t *testing.T) {
	t.Setenv("ACS_MAX_RESPONSE_BYTES", "1048576")
	t.Setenv("ACS_TIMEOUT", "5")
	cfg := LoadACSConfig()
	if cfg.MaxResponseBytes != 1<<20 || cfg.Timeout.Seconds() != 5 {
		t.Errorf("got max %d, timeout %v; want 1048576 and 5s", cfg.MaxResponseBytes, cfg.Timeout)
	}
	t.Setenv("ACS_MAX_RESPONSE_BYTES", "lots")
	t.Setenv("ACS_TIMEOUT", "-3")
	cfg = LoadACSConfig()
	if cfg.MaxResponseBytes != 0 || cfg.Timeout != 0 {
		t.Errorf("invalid values were not ignored: max %d, timeout %v", cfg.MaxResponseBytes, cfg.Timeout)
	}
}

func TestCleartextToRemote(t *testing.T) {
	for base, want := range map[string]bool{
		"http://localhost:7557":      false,
		"http://127.0.0.1:7557":      false,
		"http://[::1]:7557":          false,
		"https://acs.example.com":    false,
		"http://acs.example.com":     true,
		"http://192.168.1.10:7557":   true,
		"HTTP://genieacs:7557/nbi/x": true,
	} {
		if got := cleartextToRemote(base); got != want {
			t.Errorf("cleartextToRemote(%q) = %v, want %v", base, got, want)
		}
	}
}

func TestLoadToolPolicy(t *testing.T) {
	t.Setenv("GENIEACS_READ_ONLY", "")
	t.Setenv("GENIEACS_TOOLS", "")
	if p := LoadToolPolicy(); p.ReadOnly || len(p.Allow) != 0 {
		t.Errorf("empty env gave %+v, want everything allowed", p)
	}
	t.Setenv("GENIEACS_READ_ONLY", "TRUE")
	t.Setenv("GENIEACS_TOOLS", " search_devices, ,get_parameter ")
	p := LoadToolPolicy()
	if !p.ReadOnly || len(p.Allow) != 2 || p.Allow[0] != "search_devices" || p.Allow[1] != "get_parameter" {
		t.Errorf("got %+v", p)
	}
	t.Setenv("GENIEACS_READ_ONLY", "${GENIEACS_READ_ONLY}")
	if LoadToolPolicy().ReadOnly {
		t.Error("an unexpanded placeholder turned read-only mode on")
	}
}

func TestValidate(t *testing.T) {
	for _, tc := range []struct {
		cfg  ACSConfig
		want string // "" means valid
	}{
		{ACSConfig{BaseURL: "http://localhost:7557"}, ""},
		{ACSConfig{BaseURL: "https://acs.example.com/nbi"}, ""},
		{ACSConfig{BaseURL: "HTTPS://acs.example.com"}, ""},
		{ACSConfig{BaseURL: "localhost:7557"}, "must be an http:// or https:// URL"},
		{ACSConfig{BaseURL: "ftp://acs.example.com"}, "must be an http:// or https:// URL"},
		{ACSConfig{BaseURL: "http://"}, "must be an http:// or https:// URL"},
		{ACSConfig{BaseURL: "http://:7557"}, "must be an http:// or https:// URL"},
		{ACSConfig{BaseURL: "http://a b:7557"}, "is not a URL"},
		{ACSConfig{BaseURL: "https://acs", ClientCertFile: "c.pem"}, "must be set together"},
		{ACSConfig{BaseURL: "https://acs", ClientKeyFile: "k.pem"}, "must be set together"},
	} {
		err := tc.cfg.Validate()
		switch {
		case tc.want == "" && err != nil:
			t.Errorf("%+v: unexpected error %v", tc.cfg, err)
		case tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)):
			t.Errorf("%+v: err = %v, want it to contain %q", tc.cfg, err, tc.want)
		}
	}
}

func TestTLSConfig(t *testing.T) {
	if cfg, err := (ACSConfig{}).TLSConfig(); cfg != nil || err != nil {
		t.Errorf("nothing set: got %v, %v; want nil, nil", cfg, err)
	}

	dir := t.TempDir()
	certPEM, keyPEM := selfSigned(t)
	certFile := filepath.Join(dir, "cert.pem")
	keyFile := filepath.Join(dir, "key.pem")
	junk := filepath.Join(dir, "junk.pem")
	os.WriteFile(certFile, certPEM, 0o600)
	os.WriteFile(keyFile, keyPEM, 0o600)
	os.WriteFile(junk, []byte("not a certificate"), 0o600)

	cfg, err := ACSConfig{CAFile: certFile, ClientCertFile: certFile, ClientKeyFile: keyFile}.TLSConfig()
	if err != nil || cfg == nil || cfg.RootCAs == nil || len(cfg.Certificates) != 1 || cfg.MinVersion != tls.VersionTLS12 {
		t.Fatalf("full config: %+v, %v", cfg, err)
	}
	if _, err := (ACSConfig{CAFile: filepath.Join(dir, "missing.pem")}).TLSConfig(); err == nil || !strings.Contains(err.Error(), "ACS_CA_FILE") {
		t.Errorf("missing CA file: err = %v", err)
	}
	if _, err := (ACSConfig{CAFile: junk}).TLSConfig(); err == nil || !strings.Contains(err.Error(), "no PEM certificate") {
		t.Errorf("junk CA file: err = %v", err)
	}
	if _, err := (ACSConfig{ClientCertFile: certFile, ClientKeyFile: junk}).TLSConfig(); err == nil || !strings.Contains(err.Error(), "ACS_CLIENT_CERT") {
		t.Errorf("bad key: err = %v", err)
	}
}

func TestLoadACSConfig_TLSFiles(t *testing.T) {
	t.Setenv("ACS_CA_FILE", " /etc/ca.pem ")
	t.Setenv("ACS_CLIENT_CERT", "/etc/c.pem")
	t.Setenv("ACS_CLIENT_KEY", "/etc/k.pem")
	cfg := LoadACSConfig()
	if cfg.CAFile != "/etc/ca.pem" || cfg.ClientCertFile != "/etc/c.pem" || cfg.ClientKeyFile != "/etc/k.pem" {
		t.Errorf("got %+v", cfg)
	}
}

func TestLoadAuditConfig(t *testing.T) {
	for _, tc := range []struct {
		log, reads string
		want       AuditConfig
	}{
		{"", "", AuditConfig{Sink: "stderr"}},
		{"stderr", "true", AuditConfig{Sink: "stderr", Reads: true}},
		{"OFF", "", AuditConfig{}},
		{"none", "", AuditConfig{}},
		{"0", "", AuditConfig{}},
		{"false", "yes", AuditConfig{Reads: true}},
		{" /var/log/genieacs-mcp/audit.jsonl ", "no", AuditConfig{Sink: "/var/log/genieacs-mcp/audit.jsonl"}},
	} {
		t.Setenv("GENIEACS_AUDIT_LOG", tc.log)
		t.Setenv("GENIEACS_AUDIT_READS", tc.reads)
		if got := LoadAuditConfig(); got != tc.want {
			t.Errorf("GENIEACS_AUDIT_LOG=%q GENIEACS_AUDIT_READS=%q: got %+v, want %+v", tc.log, tc.reads, got, tc.want)
		}
	}
}

// selfSigned returns a throwaway PEM certificate and its key.
func selfSigned(t *testing.T) ([]byte, []byte) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "test"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		IsCA:                  true,
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature,
		BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}),
		pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})
}
