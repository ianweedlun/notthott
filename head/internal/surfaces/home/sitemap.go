package home

import (
	"encoding/xml"
	"fmt"
	"net/http"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/render"
)

type sitemapURL struct {
	XMLName xml.Name `xml:"url"`
	Loc     string   `xml:"loc"`
}

type sitemapURLSet struct {
	XMLName xml.Name     `xml:"urlset"`
	Xmlns   string       `xml:"xmlns,attr"`
	URLs    []sitemapURL `xml:"url"`
}

func handleSitemapXML(w http.ResponseWriter, r *http.Request) {
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	} else if proto := r.Header.Get("X-Forwarded-Proto"); proto == "https" || proto == "http" {
		scheme = proto
	}
	host := r.Host
	if host == "" {
		host = "localhost"
	}
	set := sitemapURLSet{Xmlns: "http://www.sitemaps.org/schemas/sitemap/0.9"}
	for _, p := range render.PublicSurfacePaths() {
		set.URLs = append(set.URLs, sitemapURL{Loc: fmt.Sprintf("%s://%s%s", scheme, host, p)})
	}
	data, err := xml.MarshalIndent(set, "", "  ")
	if err != nil {
		http.Error(w, "sitemap encode error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(xml.Header))
	_, _ = w.Write(append(data, '\n'))
}

func sitemapPageMeta(r *http.Request) render.PageMeta {
	if q := querierFromContext(r.Context()); q != nil {
		if m, err := q.QueryBuildMeta(r.Context()); err == nil {
			return render.PageMeta{Title: "Sitemap", Build: m.TargetBuild, StatementCount: m.StatementCount}
		}
	} else if pool := platform.PoolFromContext(r.Context()); pool != nil {
		if m, err := oracle2.QueryBuildMeta(r.Context(), pool); err == nil {
			return render.PageMeta{Title: "Sitemap", Build: m.TargetBuild, StatementCount: m.StatementCount}
		}
	}
	return render.PageMeta{Title: "Sitemap"}
}

func handleSitemapPage(w http.ResponseWriter, r *http.Request) {
	meta := sitemapPageMeta(r)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := SitemapPage(meta, render.SitemapGroups()).Render(r.Context(), w); err != nil {
		http.Error(w, "render error: "+err.Error(), http.StatusInternalServerError)
	}
}
