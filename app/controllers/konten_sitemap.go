package controllers

import (
	"context"

	"github.com/Ardiputra614/arves-go/database"
	"github.com/Ardiputra614/arves-go/seo"

	"arvemart-go/app/konten"
)

// Blog, cerita dan halaman kebijakan ikut masuk /sitemap.xml.
func init() {
	RegisterSitemap(func(ctx context.Context, base string) ([]seo.URL, error) {
		urls, err := konten.BlogSitemapURLs(ctx, database.Default(), base)
		if err != nil {
			return nil, err
		}
		return append(urls, konten.HalamanSitemapURLs(base)...), nil
	})
}
