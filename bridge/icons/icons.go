// SPDX-License-Identifier: GPL-2.0-only

// Package icons embeds the Pure SVG 1.1 Dual-Theme glyphs for the Tier 1 headless
// MCP Bridge add-in: the 64x64 catalogue/manager icon and the 16x16 status-bar
// telemetry indicators.
package icons

import _ "embed"

// AppIcon64SVG is the 64x64 Pure SVG 1.1 Dual-Theme add-in icon matching root icon.svg.
//
//go:embed icon-64.svg
var AppIcon64SVG string

// StatusActive16SVG is the 16x16 Pure SVG 1.1 Dual-Theme status glyph for an active listener.
//
//go:embed status-mcp-active-16.svg
var StatusActive16SVG string

// StatusError16SVG is the 16x16 Pure SVG 1.1 Dual-Theme status glyph for a port conflict or error.
//
//go:embed status-mcp-error-16.svg
var StatusError16SVG string

// GlyphAsset pairs a named embedded SVG asset with its expected viewBox dimensions.
type GlyphAsset struct {
	Name    string
	ViewBox string
	SVG     string
}

// All returns every embedded SVG glyph in deterministic registration order.
//
//	for _, asset := range icons.All() {
//		_ = asset.SVG
//	}
func All() []GlyphAsset {
	return []GlyphAsset{
		{Name: "icon-64.svg", ViewBox: "0 0 64 64", SVG: AppIcon64SVG},
		{Name: "status-mcp-active-16.svg", ViewBox: "0 0 16 16", SVG: StatusActive16SVG},
		{Name: "status-mcp-error-16.svg", ViewBox: "0 0 16 16", SVG: StatusError16SVG},
	}
}

// StatusGlyph selects the 16x16 status-bar SVG glyph for a healthy or faulted listener.
//
//	svg := icons.StatusGlyph(true)
func StatusGlyph(healthy bool) string {
	if healthy {
		return StatusActive16SVG
	}
	return StatusError16SVG
}
