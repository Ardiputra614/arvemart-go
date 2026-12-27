package main

import (
	"strings"
	"testing"

	"github.com/Ardiputra614/arves-go/arvestest"
)

// AdSense hanya di halaman blog publik, dengan CSP yang membolehkannya.
func TestAdsenseHanyaDiBlog(t *testing.T) {
	e := setupToko(t)
	e.seed(t)
	c := arvestest.New(t, routesHandler(e.app))
	const skrip = "adsbygoogle.js?client=ca-pub-5668302686474887"
	for _, path := range []string{"/blog", "/blog/story"} {
		r := c.Get(path).AssertOK().AssertSee(skrip)
		if csp := r.Header.Get("Content-Security-Policy"); !strings.Contains(csp, "'unsafe-inline'") || !strings.Contains(csp, "frame-src 'self' https:") {
			t.Fatalf("CSP %s = %q", path, csp)
		}
	}
	for _, path := range []string{"/", "/mobile-legends", "/login", "/faq"} {
		r := c.Get(path).AssertOK().AssertDontSee("adsbygoogle")
		if csp := r.Header.Get("Content-Security-Policy"); strings.Contains(csp, "unsafe") {
			t.Fatalf("CSP %s longgar: %q", path, csp)
		}
	}
	c.Get("/blog/tidak-ada").AssertStatus(404).AssertDontSee("adsbygoogle")
}
