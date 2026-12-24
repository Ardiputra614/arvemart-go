package controllers

import "testing"

func TestTileInitials(t *testing.T) {
	for name, want := range map[string]string{
		"Mobile Legends": "ML", "PUBG Mobile (ID)": "PM", "Roblox": "RO", "PUBG : New State": "PN", "A": "A", "": "?",
	} {
		if got := tileInitials(name); got != want {
			t.Errorf("tileInitials(%q) = %q, want %q", name, got, want)
		}
	}
	if n := tone("Mobile Legends"); n < 1 || n > 6 || n != tone("Mobile Legends") {
		t.Errorf("tone = %d", n)
	}
}
