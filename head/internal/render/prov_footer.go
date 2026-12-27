package render

import (
	"bytes"
	"context"

	"github.com/a-h/templ"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

type pageProvKey struct{}

type pageProvItemKey struct {
	kind, property, value, layer string
}

type pageProvData struct {
	Items []PageProvItem
	seen  map[pageProvItemKey]struct{}
	err   error
}

type PageProvItem struct {
	FieldRow   oracle2.FieldRow
	Stmts      []oracle2.StatementRow
	Property   string
	ExtraLabel string
	Extra      templ.Component
}

// WithPageProvCollector starts a fresh, render-local collection for a page shell.
func WithPageProvCollector(ctx context.Context) context.Context {
	return context.WithValue(ctx, pageProvKey{}, &pageProvData{seen: make(map[pageProvItemKey]struct{})})
}

func pageProv(ctx context.Context) *pageProvData {
	if ctx == nil {
		return nil
	}
	p, _ := ctx.Value(pageProvKey{}).(*pageProvData)
	return p
}

func HasPageProvCollector(ctx context.Context) bool { return pageProv(ctx) != nil }

func (p *pageProvData) reserve(key pageProvItemKey) bool {
	if p == nil {
		return false
	}
	if _, ok := p.seen[key]; ok {
		return false
	}
	p.seen[key] = struct{}{}
	return true
}

func CollectPageProv(ctx context.Context, row oracle2.FieldRow, stmts []oracle2.StatementRow) {
	p := pageProv(ctx)
	if p.reserve(pageProvItemKey{"row", row.Property, row.ValueJSON, row.Layer}) {
		p.Items = append(p.Items, PageProvItem{FieldRow: row, Stmts: stmts, Property: row.Property})
	}
}

func CollectPageProvExtra(ctx context.Context, key string, comp templ.Component) {
	collectPageProvComponent(ctx, pageProvItemKey{kind: "extra", value: key}, PageProvItem{}, comp)
}

func CollectPageProvLabel(ctx context.Context, property, label string, comp templ.Component) {
	collectPageProvComponent(ctx, pageProvItemKey{kind: "label", property: property, value: label}, PageProvItem{Property: property, ExtraLabel: label}, comp)
}

func collectPageProvComponent(ctx context.Context, key pageProvItemKey, item PageProvItem, comp templ.Component) {
	p := pageProv(ctx)
	if !p.reserve(key) || p.err != nil {
		return
	}
	var buf bytes.Buffer
	if p.err = comp.Render(ctx, &buf); p.err != nil {
		return
	}
	// Only re-emit markup rendered by the server-side templ component above.
	item.Extra = templ.Raw(buf.String())
	p.Items = append(p.Items, item)
}
