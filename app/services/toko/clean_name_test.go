package toko

import "testing"

func TestCleanName(t *testing.T) {
	for in, want := range map[string]string{
		"720 UC (600 \u00c2 + 120)":     "720 UC (600 + 120)",
		"985 UC (900 + \u00c2\u00a085)": "985 UC (900 + 85)",
		"60 UC":                         "60 UC",
	} {
		if got := cleanName(in); got != want {
			t.Errorf("cleanName(%q) = %q, want %q", in, got, want)
		}
	}
}
