package render

import (
	"net/http"

	"github.com/ianweedlun/notthott/head/internal/platform"
)

func init() {
	platform.RegisterNotFoundHTMLHandler(renderNotFoundHTTP)
}

func renderNotFoundHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusNotFound)
	_ = NotFoundPage(NewNotFoundPageMeta()).Render(r.Context(), w)
}

// NewNotFoundPageMeta returns clean PageMeta for the house 404 page.
func NewNotFoundPageMeta() PageMeta {
	return PageMeta{
		Title:       "Page not found",
		Description: "The requested page was not found. Search Notthott records or browse the item, spell, quest, NPC, dungeon, and zone indexes.",
	}
}
