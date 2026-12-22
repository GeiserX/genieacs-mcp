module github.com/geiserx/genieacs-mcp

go 1.26.0

// go1.27.3+ rejects certificates from the eight compromised eMudhra (emSign)
// intermediates; go1.27.4 also fixes GO-2026-6859 (net/http MaxBytesReader race).
// go1.27.5 fixes GO-2026-7038, GO-2026-7049, GO-2026-7051 and GO-2026-7052.
// setup-go builds CI and the release binaries with this version.
toolchain go1.27.5

require (
	github.com/joho/godotenv v1.5.1
	github.com/mark3labs/mcp-go v1.10.0
)

require (
	github.com/google/jsonschema-go v0.4.4 // indirect
	github.com/google/uuid v1.6.0 // indirect
	github.com/santhosh-tekuri/jsonschema/v6 v6.0.3 // indirect
	github.com/spf13/cast v1.10.0 // indirect
	github.com/yosida95/uritemplate/v3 v3.0.2 // indirect
	golang.org/x/text v0.45.0 // indirect
	golang.org/x/time v0.14.0 // indirect
)
