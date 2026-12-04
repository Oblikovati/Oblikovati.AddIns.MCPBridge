// SPDX-License-Identifier: GPL-2.0-only

package icons_test

import (
	"encoding/xml"
	"io"
	"os"
	"strings"
	"testing"

	"oblikovati.org/mcp-bridge/bridge/icons"
)

type parsedSVGStats struct {
	rootName    string
	xmlns       string
	viewBox     string
	width       string
	height      string
	role        string
	ariaLabel   string
	hasTitle    bool
	hasDesc     bool
	layerIDs    map[string]bool
	hasFillCls  bool
	hasStrkCls  bool
	hasHexColor bool
	elements    []string
}

func TestAllReturnsThreePureSVG11DualThemeGlyphs(t *testing.T) {
	assets := icons.All()
	if len(assets) != 3 {
		t.Fatalf("len(icons.All()) = %d, want 3", len(assets))
	}
	for _, asset := range assets {
		t.Run(asset.Name, func(t *testing.T) {
			assertPureSVG11DualTheme(t, asset)
		})
	}
}

func TestStatusGlyphSelectsHealthyOrErrorAsset(t *testing.T) {
	if got := icons.StatusGlyph(true); got != icons.StatusActive16SVG {
		t.Fatalf("StatusGlyph(true) did not return StatusActive16SVG: got %d bytes", len(got))
	}
	if got := icons.StatusGlyph(false); got != icons.StatusError16SVG {
		t.Fatalf("StatusGlyph(false) did not return StatusError16SVG: got %d bytes", len(got))
	}
	if icons.StatusActive16SVG == icons.StatusError16SVG {
		t.Fatal("active and error status glyphs must be distinct SVGs")
	}
}

func TestEmbeddedAppIconMatchesRootIconSVG(t *testing.T) {
	rootRaw, err := os.ReadFile("../../icon.svg")
	if err != nil {
		t.Fatalf("read root icon.svg: %v", err)
	}
	if string(rootRaw) != icons.AppIcon64SVG {
		t.Fatal("root icon.svg drifted from embedded bridge/icons/icon-64.svg")
	}
}

func assertPureSVG11DualTheme(t *testing.T, asset icons.GlyphAsset) {
	t.Helper()
	for _, forbidden := range []string{
		"<style", "<script", "<foreignObject", "<image",
		"currentColor", "filter=", "xlink:href", "url(",
	} {
		if strings.Contains(asset.SVG, forbidden) {
			t.Errorf("%s contains forbidden SVG construct %q", asset.Name, forbidden)
		}
	}
	stats := parseSVG(t, asset.Name, asset.SVG)
	if stats.rootName != "svg" || stats.xmlns != "http://www.w3.org/2000/svg" {
		t.Errorf("%s root = <%s xmlns=%q>, want <svg xmlns=http://www.w3.org/2000/svg>", asset.Name, stats.rootName, stats.xmlns)
	}
	if stats.viewBox != asset.ViewBox {
		t.Errorf("%s viewBox = %q, want %q", asset.Name, stats.viewBox, asset.ViewBox)
	}
	if stats.width == "" || stats.height == "" || stats.role != "img" || stats.ariaLabel == "" {
		t.Errorf("%s missing width/height/role/aria-label metadata: %+v", asset.Name, stats)
	}
	if !stats.hasTitle || !stats.hasDesc {
		t.Errorf("%s must include both <title> and <desc>", asset.Name)
	}
	for _, layer := range []string{"layer-body", "layer-accent", "layer-badge"} {
		if !stats.layerIDs[layer] {
			t.Errorf("%s missing canonical Dual-Theme group id=%q", asset.Name, layer)
		}
	}
	if !stats.hasFillCls || !stats.hasStrkCls || !stats.hasHexColor {
		t.Errorf("%s missing Dual-Theme semantic classes or fallback hex colors: %+v", asset.Name, stats)
	}
}

func parseSVG(t *testing.T, name, raw string) parsedSVGStats {
	t.Helper()
	dec := xml.NewDecoder(strings.NewReader(raw))
	stats := parsedSVGStats{layerIDs: map[string]bool{}}
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			return stats
		}
		if err != nil {
			t.Fatalf("%s invalid XML: %v", name, err)
		}
		start, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		recordStartElement(&stats, start)
	}
}

func recordStartElement(stats *parsedSVGStats, el xml.StartElement) {
	if stats.rootName == "" {
		stats.rootName = el.Name.Local
		for _, a := range el.Attr {
			recordRootAttr(stats, a)
		}
	}
	stats.elements = append(stats.elements, el.Name.Local)
	switch el.Name.Local {
	case "title":
		stats.hasTitle = true
	case "desc":
		stats.hasDesc = true
	}
	for _, a := range el.Attr {
		recordElementAttr(stats, a)
	}
}

func recordRootAttr(stats *parsedSVGStats, a xml.Attr) {
	switch a.Name.Local {
	case "xmlns":
		stats.xmlns = a.Value
	case "viewBox":
		stats.viewBox = a.Value
	case "width":
		stats.width = a.Value
	case "height":
		stats.height = a.Value
	case "role":
		stats.role = a.Value
	case "aria-label":
		stats.ariaLabel = a.Value
	}
}

func recordElementAttr(stats *parsedSVGStats, a xml.Attr) {
	switch a.Name.Local {
	case "id":
		stats.layerIDs[a.Value] = true
	case "class":
		for _, token := range strings.Fields(a.Value) {
			if strings.HasPrefix(token, "f-") {
				stats.hasFillCls = true
			}
			if strings.HasPrefix(token, "s-") {
				stats.hasStrkCls = true
			}
		}
	case "fill", "stroke":
		if strings.HasPrefix(a.Value, "#") {
			stats.hasHexColor = true
		}
	}
}
