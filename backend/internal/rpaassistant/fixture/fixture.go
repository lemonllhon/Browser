package fixture

import (
	"encoding/json"
	"fmt"
	"html/template"
	"net/http"
	"strings"
)

const Version = "1.0.0"

type Family struct {
	ID       string   `json:"id"`
	Title    string   `json:"title"`
	Variants []string `json:"variants"`
}

var Families = []Family{
	{ID: "search-open-extract", Title: "Search, open, and extract", Variants: []string{"default", "ambiguous", "stale-dom", "failure", "repair"}},
	{ID: "multi-control-form", Title: "Multi-control form with confirmed submit", Variants: []string{"default", "auth-secret", "validation-failure", "cancel", "repair"}},
	{ID: "pagination-export", Title: "Pagination and export", Variants: []string{"default", "download", "empty-page", "stale-dom", "repair"}},
	{ID: "dynamic-wait-popup", Title: "Dynamic wait and popup", Variants: []string{"default", "delayed", "popup", "timeout", "repair"}},
	{ID: "iframe-shadow-state", Title: "Iframe and Shadow DOM state", Variants: []string{"default", "closed-frame", "closed-shadow", "cross-origin-deny", "repair"}},
}

func Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "fixtureVersion": Version, "families": len(Families)})
	})
	mux.HandleFunc("/manifest", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"schemaVersion": 1, "fixtureVersion": Version, "families": Families})
	})
	mux.HandleFunc("/fixture/iframe-shadow-state/frame", framePage)
	mux.HandleFunc("/fixture/pagination-export/download.csv", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/csv")
		w.Header().Set("Content-Disposition", `attachment; filename="fixture-export.csv"`)
		_, _ = w.Write([]byte("id,name\n1,Alpha\n2,Beta\n"))
	})
	mux.HandleFunc("/fixture/", fixturePage)
	return mux
}

func fixturePage(w http.ResponseWriter, r *http.Request) {
	familyID := strings.TrimPrefix(r.URL.Path, "/fixture/")
	if strings.Contains(familyID, "/") || !knownFamily(familyID) {
		http.NotFound(w, r)
		return
	}
	variant := strings.TrimSpace(r.URL.Query().Get("variant"))
	if variant == "" {
		variant = "default"
	}
	if !knownVariant(familyID, variant) {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = pageTemplate.Execute(w, struct {
		Family  string
		Variant string
		Body    template.HTML
	}{familyID, variant, template.HTML(familyBody(familyID, variant))})
}

func framePage(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(`<!doctype html><html><body><button id="frame-action">Frame action</button><output id="frame-state">idle</output><script>document.querySelector('#frame-action').onclick=()=>document.querySelector('#frame-state').textContent='verified'</script></body></html>`))
}

func knownFamily(id string) bool {
	for _, family := range Families {
		if family.ID == id {
			return true
		}
	}
	return false
}

func knownVariant(familyID, variant string) bool {
	for _, family := range Families {
		if family.ID != familyID {
			continue
		}
		for _, candidate := range family.Variants {
			if candidate == variant {
				return true
			}
		}
	}
	return false
}

func familyBody(family, variant string) string {
	switch family {
	case "search-open-extract":
		duplicate := ""
		if variant == "ambiguous" {
			duplicate = `<button class="result">Open Alpha</button>`
		}
		return `<label>Query <input id="query" autocomplete="off"></label><button id="search">Search</button><section id="results" hidden><button class="result">Open Alpha</button>` + duplicate + `<dl><dt>Name</dt><dd>Alpha</dd><dt>Price</dt><dd>42</dd></dl></section><script>search.onclick=()=>{results.hidden=false;if('` + variant + `'==='stale-dom')search.replaceWith(search.cloneNode(true))}</script>`
	case "multi-control-form":
		secret := ""
		if variant == "auth-secret" {
			secret = `<label>Password <input type="password" value="fixture-secret-canary"></label>`
		}
		return `<form id="form"><label>Name <input name="name" required></label><label>Plan <select name="plan"><option>Basic</option><option>Pro</option></select></label><label><input type="checkbox" name="terms"> Accept</label>` + secret + `<button type="button" id="review">Review</button><button type="submit" id="submit" disabled>Submit</button></form><output id="state">draft</output><script>review.onclick=()=>{submit.disabled=false;state.textContent='confirmation-required'};form.onsubmit=e=>{e.preventDefault();state.textContent='submitted'}</script>`
	case "pagination-export":
		return `<ol id="rows"><li>Alpha</li><li>Beta</li></ol><button id="next">Next</button><a id="export" download href="/fixture/pagination-export/download.csv">Export</a><output id="page">1</output><script>next.onclick=()=>{page.textContent='2';rows.innerHTML='<li>Gamma</li><li>Delta</li>'}</script>`
	case "dynamic-wait-popup":
		delay := "350"
		if variant == "timeout" {
			delay = "5000"
		}
		return `<button id="load">Load</button><div id="dynamic" aria-live="polite"></div><dialog id="popup"><p>Conditional popup</p><button id="close">Close</button></dialog><script>load.onclick=()=>setTimeout(()=>{dynamic.innerHTML='<button id="ready">Ready</button>';if('` + variant + `'==='popup')popup.showModal()},` + delay + `);close.onclick=()=>popup.close()</script>`
	case "iframe-shadow-state":
		frame := `<iframe title="fixture-frame" src="/fixture/iframe-shadow-state/frame"></iframe>`
		if variant == "closed-frame" {
			frame = `<div id="closed-frame">Frame unavailable</div>`
		} else if variant == "cross-origin-deny" {
			frame = `<iframe title="sandboxed-frame" sandbox srcdoc="<button>Opaque frame</button>"></iframe>`
		}
		return frame + `<div id="shadow-host"></div><output id="host-state">idle</output><script>const root=document.querySelector('#shadow-host').attachShadow({mode:'open'});root.innerHTML='<button id="shadow-action">Shadow action</button>';root.querySelector('button').onclick=()=>document.querySelector('#host-state').textContent='verified';if('` + variant + `'==='closed-shadow')document.querySelector('#shadow-host').remove()</script>`
	default:
		return ""
	}
}

var pageTemplate = template.Must(template.New("fixture").Parse(`<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width"><title>{{.Family}} fixture</title><style>body{font:16px system-ui;margin:32px;max-width:760px;color:#18212f;background:#f7f9fb}header{border-bottom:2px solid #0f766e;padding-bottom:16px;margin-bottom:24px}main{display:grid;gap:16px}button,input,select{font:inherit;padding:8px}iframe{width:100%;height:180px;border:1px solid #94a3b8}</style></head><body data-family="{{.Family}}" data-variant="{{.Variant}}"><header><strong>Trace RPA controlled fixture</strong><div>{{.Family}} / {{.Variant}}</div></header><main>{{.Body}}</main></body></html>`))

func URL(baseURL, family, variant string) string {
	return fmt.Sprintf("%s/fixture/%s?variant=%s", strings.TrimRight(baseURL, "/"), family, variant)
}
