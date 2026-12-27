package main

import "testing"

func TestDots(t *testing.T) {
	for r, g := range dotGlyph {
		for _, row := range g {
			if len(g) != 7 || len(row) != len(g[0]) {
				t.Error(string(r), g)
			}
		}
	}
	for a, b := range map[string]string{"Claude": "CLA", "Figma": "FIG", "VS Code": "VSC", "3ds Max 2026": "3DS", "카카오톡": "", "X": "X", "": ""} {
		if g := dotShort(a); g != b {
			t.Error(a, g)
		}
	}
}
