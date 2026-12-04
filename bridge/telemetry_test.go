// SPDX-License-Identifier: GPL-2.0-only

package bridge

import (
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"

	"oblikovati.org/addin/opregistry"
	"oblikovati.org/addin/router"
	"oblikovati.org/api/client"
	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"
	"oblikovati.org/mcp-bridge/bridge/icons"
)

type recordedTelemetryCall struct {
	method string
	req    []byte
}

// fakeTelemetryHost is a named fake HostCaller that records Tier 1 headless telemetry
// RPCs (ClientApplications, Status, and Message Center) and enforces UI-budget purity.
type fakeTelemetryHost struct {
	mu              sync.Mutex
	calls           []recordedTelemetryCall
	registeredNames []string
	unregisteredIDs []int
	statusHistory   []string
	messages        []wire.AddErrorMessageArgs
	nextClientID    int
	failErr         error
}

func newFakeTelemetryHost() *fakeTelemetryHost {
	return &fakeTelemetryHost{nextClientID: 41}
}

func (f *fakeTelemetryHost) Call(method string, req []byte) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, recordedTelemetryCall{method: method, req: req})
	if f.failErr != nil {
		return nil, f.failErr
	}
	return f.dispatchLocked(method, req)
}

func (f *fakeTelemetryHost) dispatchLocked(method string, req []byte) ([]byte, error) {
	switch method {
	case wire.MethodClientAppsRegister:
		var in wire.RegisterClientApplicationArgs
		if err := json.Unmarshal(req, &in); err != nil {
			return nil, err
		}
		f.nextClientID++
		f.registeredNames = append(f.registeredNames, in.Name)
		return json.Marshal(wire.RegisterClientApplicationResult{ID: f.nextClientID})
	case wire.MethodClientAppsUnregister:
		var in wire.UnregisterClientApplicationArgs
		if err := json.Unmarshal(req, &in); err != nil {
			return nil, err
		}
		f.unregisteredIDs = append(f.unregisteredIDs, in.ID)
		return []byte(`{"ok":true}`), nil
	case wire.MethodStatusSetText:
		var in wire.SetStatusTextArgs
		if err := json.Unmarshal(req, &in); err != nil {
			return nil, err
		}
		f.statusHistory = append(f.statusHistory, in.Text)
		return []byte(`{"ok":true}`), nil
	case wire.MethodErrorsAddMessage:
		var in wire.AddErrorMessageArgs
		if err := json.Unmarshal(req, &in); err != nil {
			return nil, err
		}
		f.messages = append(f.messages, in)
		return []byte(`{"ok":true}`), nil
	default:
		return []byte(`{"ok":true}`), nil
	}
}

func TestStatusAndConflictFormattingHelpers(t *testing.T) {
	if got := ActiveStatusText("127.0.0.1:7800"); got != "MCP 127.0.0.1:7800 · Active" {
		t.Errorf("ActiveStatusText = %q, want %q", got, "MCP 127.0.0.1:7800 · Active")
	}
	if got := ActiveStatusText(""); got != "MCP · Inactive" {
		t.Errorf("ActiveStatusText(\"\") = %q, want %q", got, "MCP · Inactive")
	}
	if got := ConflictStatusText("127.0.0.1:7800"); got != "MCP 127.0.0.1:7800 · Port Conflict" {
		t.Errorf("ConflictStatusText = %q, want %q", got, "MCP 127.0.0.1:7800 · Port Conflict")
	}
	if got := ConflictStatusText(""); got != "MCP · Port Conflict" {
		t.Errorf("ConflictStatusText(\"\") = %q, want %q", got, "MCP · Port Conflict")
	}
	msg := BindConflictMessage("127.0.0.1:7800", errors.New("address already in use"))
	if !strings.Contains(msg, "127.0.0.1:7800") || !strings.Contains(msg, "OBK_MCP_ADDR") {
		t.Errorf("BindConflictMessage = %q, want address and OBK_MCP_ADDR guidance", msg)
	}
}

func TestStartRegistersClientAppUpdatesStatusBarAndZeroChromeUI(t *testing.T) {
	fake := newFakeTelemetryHost()
	srv, err := NewServer(fake)
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	if srv.StatusGlyph() != icons.StatusError16SVG {
		t.Fatal("inactive server should report error/inactive 16px glyph before Start")
	}
	if err := srv.Start("127.0.0.1:0"); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if srv.ClientAppID() != 42 {
		t.Errorf("ClientAppID = %d, want 42", srv.ClientAppID())
	}
	if len(fake.registeredNames) != 1 || fake.registeredNames[0] != ClientAppName {
		t.Errorf("registeredNames = %v, want [%q]", fake.registeredNames, ClientAppName)
	}
	wantActive := ActiveStatusText(srv.Addr())
	if len(fake.statusHistory) != 1 || fake.statusHistory[0] != wantActive {
		t.Errorf("statusHistory = %v, want [%q]", fake.statusHistory, wantActive)
	}
	if srv.StatusGlyph() != icons.StatusActive16SVG {
		t.Error("started server should report active 16px glyph")
	}
	assertTier1HeadlessCallsOnly(t, fake.calls)

	if err := srv.Stop(); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if srv.ClientAppID() != 0 {
		t.Errorf("ClientAppID after Stop = %d, want 0", srv.ClientAppID())
	}
	if len(fake.unregisteredIDs) != 1 || fake.unregisteredIDs[0] != 42 {
		t.Errorf("unregisteredIDs = %v, want [42]", fake.unregisteredIDs)
	}
	if fake.statusHistory[len(fake.statusHistory)-1] != "" {
		t.Errorf("last status after Stop = %q, want empty", fake.statusHistory[len(fake.statusHistory)-1])
	}
	if err := srv.Stop(); err != nil {
		t.Fatalf("idempotent second Stop: %v", err)
	}
}

func TestStartBindConflictSurfacesNonBlockingMessageAndWarningStatus(t *testing.T) {
	primary, err := NewServer(newFakeTelemetryHost())
	if err != nil {
		t.Fatalf("primary NewServer: %v", err)
	}
	if err := primary.Start("127.0.0.1:0"); err != nil {
		t.Fatalf("primary Start: %v", err)
	}
	defer func() { _ = primary.Stop() }()

	conflictHost := newFakeTelemetryHost()
	secondary, err := NewServer(conflictHost)
	if err != nil {
		t.Fatalf("secondary NewServer: %v", err)
	}
	bindErr := secondary.Start(primary.Addr())
	if bindErr == nil {
		_ = secondary.Stop()
		t.Fatal("expected secondary Start on busy port to return error")
	}
	if secondary.ClientAppID() != 0 {
		t.Errorf("secondary ClientAppID = %d, want 0 on failed bind", secondary.ClientAppID())
	}
	if secondary.StatusGlyph() != icons.StatusError16SVG {
		t.Error("failed server should report 16px error glyph")
	}
	if len(conflictHost.messages) != 1 {
		t.Fatalf("Message Center count = %d, want 1", len(conflictHost.messages))
	}
	gotMsg := conflictHost.messages[0]
	if gotMsg.Severity != types.SeverityWarning || !strings.Contains(gotMsg.Text, primary.Addr()) {
		t.Errorf("Message Center entry = %+v, want warning naming %q", gotMsg, primary.Addr())
	}
	wantWarn := ConflictStatusText(primary.Addr())
	if len(conflictHost.statusHistory) != 1 || conflictHost.statusHistory[0] != wantWarn {
		t.Errorf("statusHistory = %v, want [%q]", conflictHost.statusHistory, wantWarn)
	}
}

func TestTelemetryGuardsAndGracefulDegradationOnUnsupportedHost(t *testing.T) {
	failing := &fakeTelemetryHost{failErr: errors.New("rpc unavailable")}
	srv, err := NewServer(failing)
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	// Guard paths before Listen sets an address or with nil conflict error.
	srv.AnnounceActive()
	srv.ReportBindConflict("127.0.0.1:7800", nil)
	if len(failing.calls) != 0 {
		t.Fatalf("expected 0 calls on guard no-ops, got %d", len(failing.calls))
	}
	// Starting and stopping with a failing telemetry transport must still serve HTTP cleanly.
	if err := srv.Start("127.0.0.1:0"); err != nil {
		t.Fatalf("Start with failing telemetry host: %v", err)
	}
	if err := srv.Stop(); err != nil {
		t.Fatalf("Stop with failing telemetry host: %v", err)
	}
}

func TestLiveRouterSessionReceivesHeadlessTelemetry(t *testing.T) {
	host := routerHost{r: router.New(opregistry.Default()), s: seededSession(t)}
	api := client.New(host)

	srv, err := NewServer(host)
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	if err := srv.Start("127.0.0.1:0"); err != nil {
		t.Fatalf("Start: %v", err)
	}
	apps, err := api.ClientApplications().List()
	if err != nil || len(apps.Clients) != 1 || apps.Clients[0].Name != ClientAppName {
		t.Fatalf("ClientApplications().List() = %+v, err=%v, want [%s]", apps, err, ClientAppName)
	}
	status, err := api.Status().Text()
	if err != nil || status.Text != ActiveStatusText(srv.Addr()) {
		t.Fatalf("Status().Text() = %+v, err=%v, want %q", status, err, ActiveStatusText(srv.Addr()))
	}

	conflictSrv, err := NewServer(host)
	if err != nil {
		t.Fatalf("conflict NewServer: %v", err)
	}
	if err := conflictSrv.Start(srv.Addr()); err == nil {
		_ = conflictSrv.Stop()
		t.Fatal("expected busy-port error on live router session")
	}
	errs, err := api.Messages().List()
	if err != nil || !errs.HasWarnings || !strings.Contains(errs.LastMessage, srv.Addr()) {
		t.Fatalf("Messages().List() = %+v, err=%v, want warning naming %s", errs, err, srv.Addr())
	}
	conflictStatus, err := api.Status().Text()
	if err != nil || conflictStatus.Text != ConflictStatusText(srv.Addr()) {
		t.Fatalf("Status().Text() on conflict = %+v, err=%v", conflictStatus, err)
	}

	if err := srv.Stop(); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	appsAfter, err := api.ClientApplications().List()
	if err != nil || len(appsAfter.Clients) != 0 {
		t.Fatalf("ClientApplications().List() after Stop = %+v, err=%v, want empty", appsAfter, err)
	}
}

func assertTier1HeadlessCallsOnly(t *testing.T, calls []recordedTelemetryCall) {
	t.Helper()
	forbiddenPrefixes := []string{"commands.", "ribbon.", "dockableWindows.", "dialogs.", "taskPanels.", "ui."}
	for _, c := range calls {
		for _, prefix := range forbiddenPrefixes {
			if strings.HasPrefix(c.method, prefix) {
				t.Errorf("Tier 1 headless bridge made forbidden UI call %q", c.method)
			}
		}
	}
}
