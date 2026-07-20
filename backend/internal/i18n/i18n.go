// Package i18n loads the TH/EN message catalogs and resolves messages for a
// given locale. It wraps nicksnyder/go-i18n so the rest of the app only needs a
// simple T(locale, id, data) call, which is also wired as the `t` template func.
package i18n

import (
	"fmt"
	"path/filepath"

	"github.com/BurntSushi/toml"
	goi18n "github.com/nicksnyder/go-i18n/v2/i18n"
	"golang.org/x/text/language"

	"disbursement/internal/domain"
)

// SupportedLocales are the UI languages, Thai first (default per FR-022).
func SupportedLocales() []string { return []string{domain.LocaleTH, domain.LocaleEN} }

// Normalize maps an arbitrary locale string to a supported one, defaulting to Thai.
func Normalize(locale string) string {
	if locale == domain.LocaleEN {
		return domain.LocaleEN
	}
	return domain.LocaleTH
}

// Bundle holds the loaded catalogs and a localizer per supported locale.
type Bundle struct {
	localizers map[string]*goi18n.Localizer
}

// Load reads en.toml and th.toml from dir and builds per-locale localizers.
func Load(dir string) (*Bundle, error) {
	bundle := goi18n.NewBundle(language.Thai)
	bundle.RegisterUnmarshalFunc("toml", toml.Unmarshal)
	for _, loc := range SupportedLocales() {
		path := filepath.Join(dir, loc+".toml")
		if _, err := bundle.LoadMessageFile(path); err != nil {
			return nil, fmt.Errorf("i18n: load %s: %w", path, err)
		}
	}
	b := &Bundle{localizers: make(map[string]*goi18n.Localizer)}
	for _, loc := range SupportedLocales() {
		b.localizers[loc] = goi18n.NewLocalizer(bundle, loc)
	}
	return b, nil
}

// T resolves message id in the given locale, interpolating data. On a missing
// message it falls back to the message id so pages still render.
func (b *Bundle) T(locale, id string, data map[string]any) string {
	loc := b.localizers[Normalize(locale)]
	if loc == nil {
		return id
	}
	msg, err := loc.Localize(&goi18n.LocalizeConfig{
		MessageID:    id,
		TemplateData: data,
	})
	if err != nil {
		return id
	}
	return msg
}
