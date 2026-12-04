// SPDX-License-Identifier: GPL-2.0-only

package bridge

import (
	"fmt"

	"oblikovati.org/api/client"
	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"
	"oblikovati.org/mcp-bridge/bridge/icons"
)

// ClientAppName is the session identity registered with ClientApplications on a live host.
const ClientAppName = "Oblikovati MCP Bridge"

// ActiveStatusText formats the 24px status-bar pill text for a healthy MCP listener.
//
//	pill := bridge.ActiveStatusText("127.0.0.1:7800") // "MCP 127.0.0.1:7800 · Active"
func ActiveStatusText(listenAddr string) string {
	if listenAddr == "" {
		return "MCP · Inactive"
	}
	return fmt.Sprintf("MCP %s · Active", listenAddr)
}

// ConflictStatusText formats the 24px status-bar warning text when the MCP port cannot bind.
//
//	pill := bridge.ConflictStatusText("127.0.0.1:7800") // "MCP 127.0.0.1:7800 · Port Conflict"
func ConflictStatusText(listenAddr string) string {
	if listenAddr == "" {
		return "MCP · Port Conflict"
	}
	return fmt.Sprintf("MCP %s · Port Conflict", listenAddr)
}

// BindConflictMessage formats the non-blocking Message Center diagnostic for a busy MCP socket.
//
//	msg := bridge.BindConflictMessage("127.0.0.1:7800", err)
func BindConflictMessage(listenAddr string, listenErr error) string {
	return fmt.Sprintf(
		"MCP Bridge could not bind %q (expected free host:port): %v. "+
			"Close the other Oblikovati instance or set OBK_MCP_ADDR=host:port.",
		listenAddr,
		listenErr,
	)
}

// AnnounceActive registers this MCP Bridge in ClientApplications and updates the host status bar.
//
//	srv.AnnounceActive()
func (s *Server) AnnounceActive() {
	addr := s.Addr()
	if addr == "" {
		return
	}
	api := client.New(s.caller)
	if reg, err := api.ClientApplications().Register(ClientAppName); err == nil && reg.ID > 0 {
		s.setClientAppID(reg.ID)
	}
	_, _ = api.Status().SetText(ActiveStatusText(addr))
}

// ReportBindConflict posts a non-blocking warning to the host Message Center and status bar.
//
//	srv.ReportBindConflict("127.0.0.1:7800", err)
func (s *Server) ReportBindConflict(listenAddr string, listenErr error) {
	if listenErr == nil {
		return
	}
	api := client.New(s.caller)
	_, _ = api.Messages().AddMessage(wire.AddErrorMessageArgs{
		Text:     BindConflictMessage(listenAddr, listenErr),
		Severity: types.SeverityWarning,
	})
	_, _ = api.Status().SetText(ConflictStatusText(listenAddr))
}

// ReleaseHost unregisters any recorded ClientApplications entry and clears the status-bar pill.
//
//	srv.ReleaseHost()
func (s *Server) ReleaseHost() {
	id := s.takeClientAppID()
	api := client.New(s.caller)
	if id > 0 {
		_, _ = api.ClientApplications().Unregister(id)
	}
	_, _ = api.Status().SetText("")
}

// ClientAppID returns the ClientApplications registration ID assigned by the host, or 0.
//
//	id := srv.ClientAppID()
func (s *Server) ClientAppID() int {
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	return s.clientAppID
}

// StatusGlyph returns the embedded 16x16 Pure SVG 1.1 Dual-Theme status glyph for the server state.
//
//	svg := srv.StatusGlyph()
func (s *Server) StatusGlyph() string {
	s.stateMu.Lock()
	healthy := s.healthy
	s.stateMu.Unlock()
	return icons.StatusGlyph(healthy)
}

func (s *Server) setClientAppID(id int) {
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	s.clientAppID = id
}

func (s *Server) takeClientAppID() int {
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	id := s.clientAppID
	s.clientAppID = 0
	s.healthy = false
	return id
}
