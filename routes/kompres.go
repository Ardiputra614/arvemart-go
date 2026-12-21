package routes

import (
	"bufio"
	"compress/gzip"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
)

// Kompresi gzip (level tercepat) untuk jawaban teks (HTML, CSS, JS, JSON,
// XML, SVG). Hasil ukur: CSS situs 108 KB menjadi 20 KB, halaman layanan
// 54 KB menjadi 8 KB. Gambar, SSE (/realtime), permintaan Range dan
// jawaban di bawah 1 KB tidak dikompres.
// Matikan dengan COMPRESS=false bila reverse proxy sudah mengompres.

const minKompres = 1024

var gzPool = sync.Pool{New: func() any {
	w, _ := gzip.NewWriterLevel(io.Discard, gzip.BestSpeed)
	return w
}}

func kompresAktif() bool {
	return !strings.EqualFold(strings.TrimSpace(os.Getenv("COMPRESS")), "false")
}

func gzipHandler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Add("Vary", "Accept-Encoding")
		if r.Method == http.MethodHead || r.URL.Path == "/realtime" || r.Header.Get("Range") != "" ||
			!strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
			next.ServeHTTP(w, r)
			return
		}
		gw := &gzipWriter{ResponseWriter: w}
		defer gw.close()
		next.ServeHTTP(gw, r)
	})
}

type gzipWriter struct {
	http.ResponseWriter
	gz      *gzip.Writer
	buf     []byte // isi awal sebelum diputuskan (sampai minKompres)
	status  int
	decided bool
	plain   bool
}

func kompresibel(ct string) bool {
	ct = strings.ToLower(ct)
	for _, t := range []string{"text/", "application/json", "application/javascript", "application/xml", "application/rss+xml", "image/svg+xml", "application/ld+json"} {
		if strings.HasPrefix(ct, t) {
			return true
		}
	}
	return false
}

func (g *gzipWriter) WriteHeader(code int) {
	if g.status == 0 {
		g.status = code
	}
	// 1xx, 204, 304 dan pengalihan tanpa isi langsung dikirim apa adanya.
	if code < 200 || code == http.StatusNoContent || code == http.StatusNotModified {
		g.decide(false)
	}
}

func (g *gzipWriter) decide(compress bool) {
	if g.decided {
		return
	}
	g.decided = true
	h := g.ResponseWriter.Header()
	if compress && h.Get("Content-Encoding") == "" {
		h.Set("Content-Encoding", "gzip")
		h.Del("Content-Length")
		g.gz = gzPool.Get().(*gzip.Writer)
		g.gz.Reset(g.ResponseWriter)
	} else {
		g.plain = true
	}
	if g.status == 0 {
		g.status = http.StatusOK
	}
	g.ResponseWriter.WriteHeader(g.status)
}

func (g *gzipWriter) Write(p []byte) (int, error) {
	if !g.decided {
		if !kompresibel(g.Header().Get("Content-Type")) && g.Header().Get("Content-Type") != "" {
			g.decide(false)
		} else {
			g.buf = append(g.buf, p...)
			if len(g.buf) < minKompres {
				return len(p), nil
			}
			if g.Header().Get("Content-Type") == "" {
				g.Header().Set("Content-Type", http.DetectContentType(g.buf))
			}
			g.decide(kompresibel(g.Header().Get("Content-Type")))
			buf := g.buf
			g.buf = nil
			if _, err := g.out(buf); err != nil {
				return 0, err
			}
			return len(p), nil
		}
	}
	return g.out(p)
}

func (g *gzipWriter) out(p []byte) (int, error) {
	if g.gz != nil {
		return g.gz.Write(p)
	}
	return g.ResponseWriter.Write(p)
}

func (g *gzipWriter) close() {
	if !g.decided {
		// jawaban kecil: kirim apa adanya
		g.decide(false)
		if len(g.buf) > 0 {
			_, _ = g.ResponseWriter.Write(g.buf)
		}
		return
	}
	if g.gz != nil {
		_ = g.gz.Close()
		gzPool.Put(g.gz)
		g.gz = nil
	}
}

// Flush meneruskan isi yang sudah dikompres.
func (g *gzipWriter) Flush() {
	if g.gz != nil {
		_ = g.gz.Flush()
	}
	if f, ok := g.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// Unwrap supaya http.ResponseController tetap bisa dipakai.
func (g *gzipWriter) Unwrap() http.ResponseWriter { return g.ResponseWriter }

// Hijack untuk koneksi yang perlu diambil alih (tidak dipakai saat ini).
func (g *gzipWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	return http.NewResponseController(g.ResponseWriter).Hijack()
}
