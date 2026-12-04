// SPDX-License-Identifier: GPL-2.0-only

// Package releaseguard_test verifies the add-in's manifest identity, API compatibility,
// and Tier 1 headless UI budget declarations against the compiled entry points.
package releaseguard_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"
)

var addInIDPattern = regexp.MustCompile(`(?m)^const addInID = "([^"]+)"`)

func TestAddInIDMatchesManifestAcrossTargets(t *testing.T) {
	man := readManifest(t)
	if man.ID != "com.oblikovati.mcp-bridge" {
		t.Fatalf("manifest.json id = %q, want %q", man.ID, "com.oblikovati.mcp-bridge")
	}
	for _, target := range []string{"../export.go", "../export_wasm.go"} {
		if got := constantID(t, target); got != man.ID {
			t.Errorf("%s addInID = %q, want manifest id %q", target, got, man.ID)
		}
	}
}

func TestManifestDeclaresHeadlessTierAPICompatAndIcon(t *testing.T) {
	man := readManifest(t)
	if man.UITier != types.UITierHeadless || !man.UITier.Valid() {
		t.Errorf("manifest.json uiTier = %q, want %q", man.UITier, types.UITierHeadless)
	}
	if man.APICompat != "0.168" {
		t.Errorf("manifest.json apiCompat = %q, want %q", man.APICompat, "0.168")
	}
	if man.IconSVG != "icon.svg" {
		t.Errorf("manifest.json iconSvg = %q, want %q", man.IconSVG, "icon.svg")
	}
	iconRaw, err := os.ReadFile(filepath.Join("..", man.IconSVG))
	if err != nil || len(iconRaw) == 0 {
		t.Fatalf("read %q referenced by manifest.json: err=%v, bytes=%d", man.IconSVG, err, len(iconRaw))
	}
}

func readManifest(t *testing.T) wire.AddInManifest {
	t.Helper()
	raw, err := os.ReadFile("../manifest.json")
	if err != nil {
		t.Fatalf("read manifest.json: %v", err)
	}
	var man wire.AddInManifest
	if err := json.Unmarshal(raw, &man); err != nil {
		t.Fatalf("unmarshal manifest.json: %v", err)
	}
	return man
}

func constantID(t *testing.T, sourcePath string) string {
	t.Helper()
	raw, err := os.ReadFile(sourcePath)
	if err != nil {
		t.Fatalf("read %s: %v", sourcePath, err)
	}
	match := addInIDPattern.FindSubmatch(raw)
	if match == nil {
		t.Fatalf("%s does not declare `const addInID = \"...\"`", sourcePath)
	}
	return string(match[1])
}
