// SPDX-License-Identifier: GPL-2.0-only

package bridge

import (
	"testing"
)

func TestNopE3dFan(t *testing.T) {
	t.Parallel()
	cs := freshPart(t)
	addBridgeE3dDuct(t, cs)
	// Standard 30×30×3 mm E3D hotend fan frame joined onto the duct outlet (x=1.5..4.5 cm),
	// with a Ø22 mm circular fan aperture centered inside the frame.
	addBoxFeature(t, cs, [][]float64{{1.5, -1.5}, {4.5, 1.5}}, "30 mm", "30 mm", "3 mm", "join", "e3d fan frame")
	s := addSketchOn(t, cs)
	addConstrainedCircle(t, cs, s, []float64{3.0, 0}, "11 mm", "11 mm")
	applyCut(t, cs, s, 0, "e3d fan aperture")
	if got := partVolume(t, cs); got <= 0 {
		t.Errorf("e3d_fan volume = %.6f, want positive", got)
	}
}
