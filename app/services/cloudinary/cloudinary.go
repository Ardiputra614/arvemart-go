// Package cloudinary mengunggah dan menghapus gambar di Cloudinary lewat
// Upload API resmi (unggahan bertanda tangan), padanan lib/cloudinary.ts dan
// lib/upload-cloudinary.ts di arvemart-nextjs. Env sama dengan Next:
// CLOUDINARY_CLOUD_NAME, CLOUDINARY_API_KEY dan CLOUDINARY_API_SECRET.
// Semua unggahan masuk ke folder induk CLOUDINARY_FOLDER (bawaan "arvemart"),
// karena satu akun Cloudinary bisa dipakai beberapa web.
// CLOUDINARY_API_URL hanya untuk tes (bawaan https://api.cloudinary.com/v1_1).
package cloudinary

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Client memanggil Upload API Cloudinary.
type Client struct {
	CloudName string
	APIKey    string
	APISecret string
	Folder    string // folder induk semua unggahan
	BaseURL   string
	HTTP      *http.Client
	Now       func() time.Time
}

// FromEnv membuat klien dari env.
func FromEnv() *Client {
	base := strings.TrimRight(strings.TrimSpace(os.Getenv("CLOUDINARY_API_URL")), "/")
	if base == "" {
		base = "https://api.cloudinary.com/v1_1"
	}
	root := strings.Trim(strings.TrimSpace(os.Getenv("CLOUDINARY_FOLDER")), "/")
	if root == "" {
		root = "arvemart"
	}
	return &Client{
		Folder:    root,
		CloudName: strings.TrimSpace(os.Getenv("CLOUDINARY_CLOUD_NAME")),
		APIKey:    strings.TrimSpace(os.Getenv("CLOUDINARY_API_KEY")),
		APISecret: strings.TrimSpace(os.Getenv("CLOUDINARY_API_SECRET")),
		BaseURL:   base,
		HTTP:      &http.Client{Timeout: 60 * time.Second},
		Now:       time.Now,
	}
}

// Configured memberi tahu apakah ketiga env Cloudinary terisi.
func (c *Client) Configured() bool {
	return c != nil && c.CloudName != "" && c.APIKey != "" && c.APISecret != ""
}

// Result adalah hasil unggahan.
type Result struct {
	URL      string // secure_url
	PublicID string
}

// Sign membuat tanda tangan Cloudinary: SHA-1 dari parameter yang diurutkan
// (key=value digabung &) lalu API secret.
func Sign(params map[string]string, secret string) string {
	keys := make([]string, 0, len(params))
	for k, v := range params {
		if v != "" {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	parts := make([]string, len(keys))
	for i, k := range keys {
		parts[i] = k + "=" + params[k]
	}
	sum := sha1.Sum([]byte(strings.Join(parts, "&") + secret))
	return hex.EncodeToString(sum[:])
}

// Upload mengunggah gambar ke folder "{induk}/{folder}/{tahun}/{bulan}"; sisanya
// seperti saveUploadCloudinary di Next (overwrite, use_filename, unique_filename).
func (c *Client) Upload(ctx context.Context, data []byte, filename, folder string) (Result, error) {
	if !c.Configured() {
		return Result{}, errors.New("Cloudinary belum dikonfigurasi")
	}
	now := c.Now()
	params := map[string]string{
		"folder":          fmt.Sprintf("%s/%04d/%02d", path.Join(c.Folder, folder), now.Year(), int(now.Month())),
		"overwrite":       "true",
		"use_filename":    "true",
		"unique_filename": "true",
		"timestamp":       strconv.FormatInt(now.Unix(), 10),
	}
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	for k, v := range params {
		_ = w.WriteField(k, v)
	}
	_ = w.WriteField("api_key", c.APIKey)
	_ = w.WriteField("signature", Sign(params, c.APISecret))
	part, err := w.CreateFormFile("file", filename)
	if err != nil {
		return Result{}, err
	}
	if _, err := part.Write(data); err != nil {
		return Result{}, err
	}
	if err := w.Close(); err != nil {
		return Result{}, err
	}
	var out struct {
		SecureURL string `json:"secure_url"`
		URL       string `json:"url"`
		PublicID  string `json:"public_id"`
	}
	if err := c.post(ctx, "image/upload", w.FormDataContentType(), &body, &out); err != nil {
		return Result{}, err
	}
	u := out.SecureURL
	if u == "" {
		u = out.URL
	}
	if u == "" {
		return Result{}, errors.New("Cloudinary tidak mengembalikan URL")
	}
	return Result{URL: u, PublicID: out.PublicID}, nil
}

// Destroy menghapus gambar berdasarkan public_id. Gambar yang sudah tidak
// ada tidak dianggap gagal.
func (c *Client) Destroy(ctx context.Context, publicID string) error {
	if !c.Configured() || strings.TrimSpace(publicID) == "" {
		return nil
	}
	params := map[string]string{
		"public_id": publicID,
		"timestamp": strconv.FormatInt(c.Now().Unix(), 10),
	}
	form := url.Values{}
	for k, v := range params {
		form.Set(k, v)
	}
	form.Set("api_key", c.APIKey)
	form.Set("signature", Sign(params, c.APISecret))
	var out struct {
		Result string `json:"result"`
	}
	return c.post(ctx, "image/destroy", "application/x-www-form-urlencoded", strings.NewReader(form.Encode()), &out)
}

func (c *Client) post(ctx context.Context, action, contentType string, body io.Reader, out any) error {
	endpoint := c.BaseURL + "/" + url.PathEscape(c.CloudName) + "/" + action
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, body)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", contentType)
	res, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if res.StatusCode >= 300 {
		var e struct {
			Error struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		_ = json.Unmarshal(raw, &e)
		if e.Error.Message == "" {
			e.Error.Message = res.Status
		}
		return fmt.Errorf("Cloudinary: %s", e.Error.Message)
	}
	return json.Unmarshal(raw, out)
}

// IsCloudinaryURL sama dengan isCloudinaryUrl di Next.
func IsCloudinaryURL(v string) bool {
	return strings.Contains(v, "res.cloudinary.com") || strings.Contains(v, "cloudinary")
}

// ExtractPublicID mengambil public_id dari URL Cloudinary: bagian setelah
// "/upload/", tanpa versi (v123/) dan tanpa ekstensi, sama dengan Next.
func ExtractPublicID(u string) string {
	i := strings.Index(u, "/upload/")
	if i < 0 {
		return ""
	}
	rest := u[i+len("/upload/"):]
	if strings.HasPrefix(rest, "v") {
		j := strings.Index(rest, "/")
		if j < 0 {
			return ""
		}
		rest = rest[j+1:]
	}
	if q := strings.IndexAny(rest, "?#"); q >= 0 {
		rest = rest[:q]
	}
	if dot := strings.LastIndex(rest, "."); dot >= 0 {
		rest = rest[:dot]
	}
	return rest
}
