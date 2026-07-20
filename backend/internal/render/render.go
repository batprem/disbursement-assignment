// Package render turns a page name + data into HTML using html/template. Each
// page pairs the shared layout.html with a page file that defines the "content"
// block. Templates and locale-driven funcs are loaded from disk (FRONTEND_DIR)
// so there is no build-time embed step; in dev mode files are re-read on every
// render for a fast edit loop.
package render

import (
	"bytes"
	"fmt"
	"html/template"
	"net/http"
	"path/filepath"
	"strconv"
	"sync"

	"disbursement/internal/i18n"
)

// Renderer parses and executes page templates.
type Renderer struct {
	dir    string // FRONTEND_DIR (contains templates/)
	bundle *i18n.Bundle
	dev    bool

	mu    sync.RWMutex
	cache map[string]*template.Template
}

// New builds a renderer rooted at frontendDir. When dev is true, templates are
// parsed on every render instead of being cached.
func New(frontendDir string, bundle *i18n.Bundle, dev bool) *Renderer {
	return &Renderer{
		dir:    frontendDir,
		bundle: bundle,
		dev:    dev,
		cache:  make(map[string]*template.Template),
	}
}

func (r *Renderer) funcMap() template.FuncMap {
	return template.FuncMap{
		// t localizes a message id in the given locale.
		"t": func(locale, id string) string { return r.bundle.T(locale, id, nil) },
		// thb renders satang as a THB amount, e.g. 123450 -> "1,234.50".
		"thb": FormatTHB,
	}
}

func (r *Renderer) parse(name string) (*template.Template, error) {
	layout := filepath.Join(r.dir, "templates", "layout.html")
	page := filepath.Join(r.dir, "templates", name+".html")
	tmpl, err := template.New("layout.html").Funcs(r.funcMap()).ParseFiles(layout, page)
	if err != nil {
		return nil, fmt.Errorf("render: parse %s: %w", name, err)
	}
	return tmpl, nil
}

func (r *Renderer) template(name string) (*template.Template, error) {
	if r.dev {
		return r.parse(name)
	}
	r.mu.RLock()
	t, ok := r.cache[name]
	r.mu.RUnlock()
	if ok {
		return t, nil
	}
	t, err := r.parse(name)
	if err != nil {
		return nil, err
	}
	r.mu.Lock()
	r.cache[name] = t
	r.mu.Unlock()
	return t, nil
}

// Page renders the named page with data and writes it with the given status.
// Rendering into a buffer first avoids emitting a half-written page (and a wrong
// status) if template execution fails midway.
func (r *Renderer) Page(w http.ResponseWriter, status int, name string, data any) {
	tmpl, err := r.template(name)
	if err != nil {
		http.Error(w, "template error", http.StatusInternalServerError)
		return
	}
	var buf bytes.Buffer
	if err := tmpl.ExecuteTemplate(&buf, "layout", data); err != nil {
		http.Error(w, "template render error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = buf.WriteTo(w)
}

// FormatTHB renders a satang amount as a THB string with grouped thousands and
// two decimal places, e.g. 123450 -> "1,234.50", -500 -> "-5.00".
func FormatTHB(satang int64) string {
	neg := satang < 0
	if neg {
		satang = -satang
	}
	baht := satang / 100
	frac := satang % 100

	digits := strconv.FormatInt(baht, 10)
	var grouped []byte
	for i, d := range []byte(digits) {
		if i > 0 && (len(digits)-i)%3 == 0 {
			grouped = append(grouped, ',')
		}
		grouped = append(grouped, d)
	}
	out := fmt.Sprintf("%s.%02d", grouped, frac)
	if neg {
		out = "-" + out
	}
	return out
}
