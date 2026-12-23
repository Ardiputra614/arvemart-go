package cloudinary

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestSignAndPublicID(t *testing.T) {
	// Contoh resmi dokumentasi Cloudinary.
	got := Sign(map[string]string{"eager": "w_400,h_300,c_pad|w_260,h_200,c_crop", "public_id": "sample_image", "timestamp": "1315060510"}, "abcd")
	if got != "bfd09f95f331f558cbd1320e67aa8d488770583e" {
		t.Fatalf("Sign = %s", got)
	}
	cases := map[string]string{
		"https://res.cloudinary.com/demo/image/upload/v1712/banners/2026/12/a_x1.jpg": "banners/2026/12/a_x1",
		"https://res.cloudinary.com/demo/image/upload/services/logo.png":              "services/logo",
		"https://contoh.com/x.png": "",
	}
	for in, want := range cases {
		if got := ExtractPublicID(in); got != want {
			t.Errorf("ExtractPublicID(%q) = %q, mau %q", in, got, want)
		}
	}
}

func TestFromEnvFolder(t *testing.T) {
	t.Setenv("CLOUDINARY_FOLDER", "")
	if got := FromEnv().Folder; got != "arvemart" {
		t.Errorf("bawaan = %q", got)
	}
	t.Setenv("CLOUDINARY_FOLDER", " /toko-uji/ ")
	if got := FromEnv().Folder; got != "toko-uji" {
		t.Errorf("env = %q", got)
	}
}

func TestUploadAndDestroy(t *testing.T) {
	var destroyed string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/toko/image/upload":
			if err := r.ParseMultipartForm(1 << 20); err != nil {
				t.Fatal(err)
			}
			params := map[string]string{}
			for _, k := range []string{"folder", "overwrite", "use_filename", "unique_filename", "timestamp"} {
				params[k] = r.FormValue(k)
			}
			if r.FormValue("api_key") != "KEY" || r.FormValue("signature") != Sign(params, "SECRET") || params["folder"] != "arvemart/banners/2026/03" {
				w.WriteHeader(401)
				_, _ = w.Write([]byte(`{"error":{"message":"Invalid Signature"}}`))
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]string{"secure_url": "https://res.cloudinary.com/toko/image/upload/v1/arvemart/banners/2026/03/a.png", "public_id": "arvemart/banners/2026/03/a"})
		case "/toko/image/destroy":
			_ = r.ParseForm()
			destroyed = r.FormValue("public_id")
			_, _ = w.Write([]byte(`{"result":"ok"}`))
		}
	}))
	defer srv.Close()
	c := &Client{CloudName: "toko", APIKey: "KEY", APISecret: "SECRET", BaseURL: srv.URL, HTTP: srv.Client(), Folder: "arvemart",
		Now: func() time.Time { return time.Date(2026, 3, 5, 0, 0, 0, 0, time.UTC) }}
	res, err := c.Upload(context.Background(), []byte("png"), "a.png", "banners")
	if err != nil || res.PublicID != "arvemart/banners/2026/03/a" {
		t.Fatalf("Upload = %+v %v", res, err)
	}
	if err := c.Destroy(context.Background(), res.PublicID); err != nil || destroyed != "arvemart/banners/2026/03/a" {
		t.Fatalf("Destroy = %v %q", err, destroyed)
	}
	c.APISecret = "SALAH"
	if _, err := c.Upload(context.Background(), []byte("png"), "a.png", "banners"); err == nil || err.Error() != "Cloudinary: Invalid Signature" {
		t.Fatalf("tanda tangan salah harus gagal: %v", err)
	}
}
