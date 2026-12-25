// The oblikovati-mcp-bridge add-in: a c-shared library (.so/.dll) loaded by the
// host at runtime, exposing the Oblikovati API over MCP (HTTP/SSE) so an LLM can
// drive the live application. Its own module so the MCP SDK + net/http deps stay
// out of the cgo-free core. Built with its own Go toolchain — the runtime boundary
// to the host is the C ABI, not Go, so the versions are independent (see
// ../include/oblikovati_addin.h).
//
// The SHIPPED library links only the Apache-2.0 contract (oblikovati.org/api).
// The require on the GPL application module (oblikovati) is
// TEST-SCOPE ONLY — the bridge↔real-host integration tests (bridge/e2e_test.go,
// bridge/http_test.go) drive the live router/model. Both modules are sibling repos
// resolved by the go.work workspace at this repo's root (no committed replace).
module oblikovati.org/mcp-bridge

go 1.27.0

toolchain go1.27.5

require (
	github.com/modelcontextprotocol/go-sdk v1.9.1
	oblikovati.org v0.0.0
	oblikovati.org/api v0.172.0
)

require (
	github.com/bitfield/gotestdox v0.2.3 // indirect
	github.com/dnephin/pflag v1.0.7 // indirect
	github.com/fatih/color v1.19.0 // indirect
	github.com/fsnotify/fsnotify v1.10.1 // indirect
	github.com/google/jsonschema-go v0.4.4 // indirect
	github.com/google/shlex v0.0.0-20191202100458-e7afc7fbc510 // indirect
	github.com/mattn/go-colorable v0.1.16 // indirect
	github.com/mattn/go-isatty v0.0.24 // indirect
	github.com/segmentio/asm v1.2.1 // indirect
	github.com/segmentio/encoding v0.5.4 // indirect
	github.com/yosida95/uritemplate/v3 v3.0.2 // indirect
	github.com/yuin/gopher-lua v1.1.2 // indirect
	golang.org/x/image v0.49.0 // indirect
	golang.org/x/mod v0.44.0 // indirect
	golang.org/x/oauth2 v0.38.0 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/sys v0.51.0 // indirect
	golang.org/x/term v0.49.0 // indirect
	golang.org/x/text v0.45.0 // indirect
	golang.org/x/time v0.16.0 // indirect
	golang.org/x/tools v0.54.0 // indirect
	gopkg.in/yaml.v3 v3.0.1 // indirect
	gotest.tools/gotestsum v1.13.0 // indirect
)

tool gotest.tools/gotestsum
