package i18n

import (
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// localePtPT is the canonical European Portuguese id, spelled once so the
// catalog, negotiation, and parity assertions cannot drift apart.
const localePtPT = "pt-pt"

func TestNormalize(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ in, want string }{
		{"en", "en"},
		{"zh-cn", "zh-cn"},
		{"zh-CN", "zh-cn"},
		{"zh-tw", "zh-tw"},
		{"zh-TW", "zh-tw"},
		{"zh-hk", "zh-hk"},
		{"zh-HK", "zh-hk"},
		{"ja", "ja"},
		{"ja-JP", "ja"},
		{"ko", "ko"},
		{"ko-KR", "ko"},
		{"fr", "fr"},
		{"fr-FR", "fr"},
		{"fr-CA", "fr"},
		{"fr-CH", "fr"},
		{"ru", "ru"},
		{"ru-RU", "ru"},
		{" RU-KZ ", "ru"},
		{localePtPT, localePtPT},
		{"pt-PT", localePtPT},
		{"pseudo", "pseudo"},
		{"", "en"},
		{"de", "en"},
		{"EN", "en"},
	} {
		if got := Normalize(tc.in); got != tc.want {
			t.Fatalf("Normalize(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestTranslatesAndFallsBack(t *testing.T) {
	t.Parallel()
	en := T("en", "webapp.shellUnavailable")
	if en == "webapp.shellUnavailable" || en == "" {
		t.Fatalf("en catalog did not resolve the key, got %q", en)
	}
	// The pseudo catalog must differ from en; that is what makes it usable as the
	// externalization oracle.
	if pseudo := T("pseudo", "webapp.shellUnavailable"); pseudo == en {
		t.Fatalf("pseudo message should differ from en, both %q", en)
	}
	if chinese := T("zh-cn", "webapp.shellUnavailable"); chinese == en {
		t.Fatalf("zh-cn message should differ from en, both %q", en)
	}
	if taiwan := T("zh-tw", "webapp.shellUnavailable"); taiwan == en {
		t.Fatalf("zh-tw message should differ from en, both %q", en)
	}
	if hongKong := T("zh-hk", "webapp.shellUnavailable"); hongKong == en {
		t.Fatalf("zh-hk message should differ from en, both %q", en)
	}
	if japanese := T("ja", "webapp.shellUnavailable"); japanese == en {
		t.Fatalf("ja message should differ from en, both %q", en)
	}
	if korean := T("ko", "webapp.shellUnavailable"); korean == en {
		t.Fatalf("ko message should differ from en, both %q", en)
	}
	if french := T("fr", "webapp.shellUnavailable"); french == en {
		t.Fatalf("fr message should differ from en, both %q", en)
	}
	if portuguese := T(localePtPT, "webapp.shellUnavailable"); portuguese == en {
		t.Fatalf("pt-pt message should differ from en, both %q", en)
	}
	// An unknown locale falls back to en rather than erroring or blanking.
	if got := T("klingon", "webapp.shellUnavailable"); got != en {
		t.Fatalf("unknown locale = %q, want en fallback %q", got, en)
	}
	// A missing key degrades to the key itself, never empty.
	if got := T("en", "does.not.exist"); got != "does.not.exist" {
		t.Fatalf("missing key = %q, want the key echoed back", got)
	}
}

func TestTf(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		locale string
		key    string
		vars   map[string]any
		want   string
	}{
		{"interpolates a placeholder", "en", "share.pageTitle",
			map[string]any{"title": "Fix the flake"}, "Fix the flake; kandev share"},
		{"count of one selects the singular", "en", "share.messageCount",
			map[string]any{"count": 1}, "1 message"},
		{"count of zero selects the plural", "en", "share.messageCount",
			map[string]any{"count": 0}, "0 messages"},
		{"count of many selects the plural", "en", "share.messageCount",
			map[string]any{"count": 12}, "12 messages"},
		// French CLDR routes an integer part of zero to _one, unlike English.
		{"french zero selects the singular", "fr", "share.messageCount",
			map[string]any{"count": 0}, "0 message"},
		{"french one selects the singular", "fr", "share.messageCount",
			map[string]any{"count": 1}, "1 message"},
		{"french many falls back to the plural", "fr", "startup.unit.turns",
			map[string]any{"count": 1000000}, "tours"},
		// JSON-decoded numbers arrive as float64; they must still select a form.
		{"float count selects a form", "en", "share.messageCount",
			map[string]any{"count": float64(1)}, "1 message"},
		// Only an exact 1 is singular. Truncating to an int would pick the
		// singular here and render "1.5 message".
		{"fractional count is plural", "en", "share.messageCount",
			map[string]any{"count": 1.5}, "1.5 messages"},
		// Widths other than int reach Tf from proto fields and store aggregates;
		// falling through to the base key would render the plural for every value.
		{"int32 count selects the singular", "en", "share.messageCount",
			map[string]any{"count": int32(1)}, "1 message"},
		{"uint64 count selects the plural", "en", "share.messageCount",
			map[string]any{"count": uint64(4)}, "4 messages"},
		// A key with no _one/_other entries must not resolve to a missing
		// suffixed key and echo it back — it falls back to the base message.
		{"key without plural forms falls back", "en", "share.untitledTask",
			map[string]any{"count": 3}, "Untitled task"},
		// A placeholder with no value stays visible; a silent hole in a
		// sentence is much harder to notice in review than "{{title}}".
		{"missing var leaves the placeholder", "en", "share.pageTitle",
			nil, "{{title}}; kandev share"},
		{"unsupported locale falls back to en", "klingon", "share.messageCount",
			map[string]any{"count": 2}, "2 messages"},
		{"non-numeric count is ignored", "en", "share.untitledTask",
			map[string]any{"count": "many"}, "Untitled task"},
	} {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := Tf(tc.locale, tc.key, tc.vars); got != tc.want {
				t.Fatalf("Tf(%q, %q, %v) = %q, want %q", tc.locale, tc.key, tc.vars, got, tc.want)
			}
		})
	}
}

func TestTfPseudoLocaleKeepsPlaceholderValues(t *testing.T) {
	t.Parallel()
	// The pseudo catalog must translate the message but leave the interpolated
	// value alone — a transliterated URL or filename would be a dead pointer.
	got := Tf("pseudo", "share.messageCount", map[string]any{"count": 7})
	if !strings.Contains(got, "7") {
		t.Fatalf("pseudo render %q dropped the interpolated count", got)
	}
	if got == Tf("en", "share.messageCount", map[string]any{"count": 7}) {
		t.Fatalf("pseudo render is identical to en: %q", got)
	}
}

// @covers AC-PLATFORM-I18N-001.13
func TestRussianCardinals(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		count          float64
		unit, duration string
	}{
		{0, "сообщений", "секунд"},
		{1, "сообщение", "секунда"},
		{2, "сообщения", "секунды"},
		{3, "сообщения", "секунды"},
		{4, "сообщения", "секунды"},
		{5, "сообщений", "секунд"},
		{11, "сообщений", "секунд"},
		{12, "сообщений", "секунд"},
		{13, "сообщений", "секунд"},
		{14, "сообщений", "секунд"},
		{21, "сообщение", "секунда"},
		{22, "сообщения", "секунды"},
		{25, "сообщений", "секунд"},
		{101, "сообщение", "секунда"},
		{111, "сообщений", "секунд"},
		{-22, "сообщения", "секунды"},
		{1.5, "сообщения", "секунды"},
	} {
		vars := map[string]any{"count": tc.count}
		for key, want := range map[string]string{
			"share.messageCount":       fmt.Sprint(tc.count) + " " + tc.unit,
			"startup.unit.messages":    tc.unit,
			"startup.duration.seconds": fmt.Sprint(tc.count) + " " + tc.duration,
		} {
			if got := Tf("ru-RU", key, vars); got != want {
				t.Errorf("%s (%v) = %q, want %q", key, tc.count, got, want)
			}
		}
	}
	// Fractional and few forms can have the same spelling.
	if got := pluralCategory("ru", 1.5); got != "other" {
		t.Errorf("1.5 category = %q, want other", got)
	}
	if got := Tf("ru", "share.pageTitle", map[string]any{"count": 22}); got != "{{title}} · Публикация Kandev" {
		t.Errorf("unsuffixed key lost its placeholder: %q", got)
	}
}

func TestCatalogsHaveMatchingKeys(t *testing.T) {
	t.Parallel()
	load()
	for locale := range supportedLocales {
		if err := checkCatalog(locale, catalogs[locale]); err != nil {
			t.Errorf("%s: %v", locale, err)
		}
	}
}

func checkCatalog(locale string, translated map[string]string) error {
	source := catalogs[DefaultLocale]
	want := maps.Clone(source)
	if locale == "ru" {
		for key, message := range source {
			base, plural := strings.CutSuffix(key, "_other")
			if _, paired := source[base+"_one"]; plural && paired {
				want[base+"_few"] = message
				want[base+"_many"] = message
			}
		}
	}
	placeholder := regexp.MustCompile(`{{[^{}]+}}`)
	for key, message := range want {
		if strings.TrimSpace(translated[key]) == "" {
			return fmt.Errorf("missing or empty key %q", key)
		}
		expected := placeholder.FindAllString(message, -1)
		actual := placeholder.FindAllString(translated[key], -1)
		slices.Sort(expected)
		slices.Sort(actual)
		if !slices.Equal(actual, expected) {
			return fmt.Errorf("%s placeholders %v, want %v", key, actual, expected)
		}
	}
	for key := range translated {
		if _, ok := want[key]; !ok {
			return fmt.Errorf("extra key %q", key)
		}
	}
	return nil
}

func TestRussianCatalogRequiresCompleteForms(t *testing.T) {
	t.Parallel()
	load()
	if catalogs["ru"] == nil {
		t.Fatal("missing Russian catalog")
	}
	for _, key := range []string{"startup.unit.rows_few", "share.messageCount_many"} {
		broken := maps.Clone(catalogs["ru"])
		delete(broken, key)
		if err := checkCatalog("ru", broken); err == nil || !strings.Contains(err.Error(), key) {
			t.Errorf("missing %s: got %v", key, err)
		}
	}
	broken := maps.Clone(catalogs["ru"])
	broken["share.messageCount_few"] = "{{n}} сообщения"
	if err := checkCatalog("ru", broken); err == nil {
		t.Error("renamed count placeholder accepted")
	}
}

func TestFromRequest(t *testing.T) {
	t.Parallel()

	t.Run("cookie wins", func(t *testing.T) {
		t.Parallel()
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.AddCookie(&http.Cookie{Name: LocaleCookie, Value: "pseudo"})
		r.Header.Set("Accept-Language", "en")
		if got := FromRequest(r); got != "pseudo" {
			t.Fatalf("got %q, want pseudo", got)
		}
	})

	t.Run("zh-cn cookie wins over accept-language", func(t *testing.T) {
		t.Parallel()
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.AddCookie(&http.Cookie{Name: LocaleCookie, Value: "zh-cn"})
		r.Header.Set("Accept-Language", "en")
		if got := FromRequest(r); got != "zh-cn" {
			t.Fatalf("got %q, want zh-cn", got)
		}
	})

	t.Run("invalid cookie ignored", func(t *testing.T) {
		t.Parallel()
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.AddCookie(&http.Cookie{Name: LocaleCookie, Value: "klingon"})
		if got := FromRequest(r); got != DefaultLocale {
			t.Fatalf("got %q, want %q", got, DefaultLocale)
		}
	})

	t.Run("invalid cookie does not skip accept-language", func(t *testing.T) {
		t.Parallel()
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.AddCookie(&http.Cookie{Name: LocaleCookie, Value: "klingon"})
		r.Header.Set("Accept-Language", "ja;q=1.0, en;q=0.5")
		if got := FromRequest(r); got != "ja" {
			t.Fatalf("got %q, want ja", got)
		}
	})

	t.Run("accept-language honored by q-value", func(t *testing.T) {
		t.Parallel()
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.Header.Set("Accept-Language", "fr;q=0.9, pseudo;q=1.0")
		if got := FromRequest(r); got != "pseudo" {
			t.Fatalf("got %q, want pseudo", got)
		}
	})

	t.Run("accept-language canonicalizes zh-CN and honors q-value", func(t *testing.T) {
		t.Parallel()
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.Header.Set("Accept-Language", "en;q=0.4, zh-CN;q=0.9")
		if got := FromRequest(r); got != "zh-cn" {
			t.Fatalf("got %q, want zh-cn", got)
		}
	})

	t.Run("accept-language selects zh-TW", func(t *testing.T) {
		t.Parallel()
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.Header.Set("Accept-Language", "zh-TW,zh;q=0.9,en;q=0.8")
		if got := FromRequest(r); got != "zh-tw" {
			t.Fatalf("got %q, want zh-tw", got)
		}
	})

	t.Run("accept-language selects zh-HK", func(t *testing.T) {
		t.Parallel()
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.Header.Set("Accept-Language", "zh-HK;q=1.0, en;q=0.5")
		if got := FromRequest(r); got != "zh-hk" {
			t.Fatalf("got %q, want zh-hk", got)
		}
	})

	t.Run("ja cookie wins over accept-language", func(t *testing.T) {
		t.Parallel()
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.AddCookie(&http.Cookie{Name: LocaleCookie, Value: "ja"})
		r.Header.Set("Accept-Language", "en")
		if got := FromRequest(r); got != "ja" {
			t.Fatalf("got %q, want ja", got)
		}
	})

	t.Run("ja-JP cookie collapses onto ja", func(t *testing.T) {
		t.Parallel()
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.AddCookie(&http.Cookie{Name: LocaleCookie, Value: "ja-JP"})
		r.Header.Set("Accept-Language", "en")
		if got := FromRequest(r); got != "ja" {
			t.Fatalf("got %q, want ja", got)
		}
	})

	t.Run("accept-language selects ja", func(t *testing.T) {
		t.Parallel()
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.Header.Set("Accept-Language", "ja;q=1.0, en;q=0.5")
		if got := FromRequest(r); got != "ja" {
			t.Fatalf("got %q, want ja", got)
		}
	})

	t.Run("accept-language ja-JP collapses onto ja", func(t *testing.T) {
		t.Parallel()
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.Header.Set("Accept-Language", "ja-JP,en;q=0.8")
		if got := FromRequest(r); got != "ja" {
			t.Fatalf("got %q, want ja", got)
		}
	})

	t.Run("ko cookie wins over accept-language", func(t *testing.T) {
		t.Parallel()
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.AddCookie(&http.Cookie{Name: LocaleCookie, Value: "ko"})
		r.Header.Set("Accept-Language", "en")
		if got := FromRequest(r); got != "ko" {
			t.Fatalf("got %q, want ko", got)
		}
	})

	t.Run("ko-KR cookie collapses onto ko", func(t *testing.T) {
		t.Parallel()
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.AddCookie(&http.Cookie{Name: LocaleCookie, Value: "ko-KR"})
		r.Header.Set("Accept-Language", "en")
		if got := FromRequest(r); got != "ko" {
			t.Fatalf("got %q, want ko", got)
		}
	})

	t.Run("accept-language selects ko", func(t *testing.T) {
		t.Parallel()
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.Header.Set("Accept-Language", "ko;q=1.0, en;q=0.5")
		if got := FromRequest(r); got != "ko" {
			t.Fatalf("got %q, want ko", got)
		}
	})

	t.Run("accept-language ko-KR collapses onto ko", func(t *testing.T) {
		t.Parallel()
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.Header.Set("Accept-Language", "ko-KR,en;q=0.8")
		if got := FromRequest(r); got != "ko" {
			t.Fatalf("got %q, want ko", got)
		}
	})

	t.Run("fr cookie wins over accept-language", func(t *testing.T) {
		t.Parallel()
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.AddCookie(&http.Cookie{Name: LocaleCookie, Value: "fr"})
		r.Header.Set("Accept-Language", "en")
		if got := FromRequest(r); got != "fr" {
			t.Fatalf("got %q, want fr", got)
		}
	})

	t.Run("fr-FR cookie collapses onto fr", func(t *testing.T) {
		t.Parallel()
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.AddCookie(&http.Cookie{Name: LocaleCookie, Value: "fr-FR"})
		r.Header.Set("Accept-Language", "en")
		if got := FromRequest(r); got != "fr" {
			t.Fatalf("got %q, want fr", got)
		}
	})

	t.Run("accept-language selects fr", func(t *testing.T) {
		t.Parallel()
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.Header.Set("Accept-Language", "fr;q=1.0, en;q=0.5")
		if got := FromRequest(r); got != "fr" {
			t.Fatalf("got %q, want fr", got)
		}
	})

	t.Run("accept-language fr-CA collapses onto fr", func(t *testing.T) {
		t.Parallel()
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.Header.Set("Accept-Language", "fr-CA,en;q=0.8")
		if got := FromRequest(r); got != "fr" {
			t.Fatalf("got %q, want fr", got)
		}
	})

	t.Run("accept-language prefers supported French over unsupported German", func(t *testing.T) {
		t.Parallel()
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.Header.Set("Accept-Language", "de;q=1.0, fr-CH;q=0.5")
		if got := FromRequest(r); got != "fr" {
			t.Fatalf("got %q, want fr", got)
		}
	})

	t.Run("zh-tw cookie wins over accept-language", func(t *testing.T) {
		t.Parallel()
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.AddCookie(&http.Cookie{Name: LocaleCookie, Value: "zh-tw"})
		r.Header.Set("Accept-Language", "en")
		if got := FromRequest(r); got != "zh-tw" {
			t.Fatalf("got %q, want zh-tw", got)
		}
	})

	t.Run("region subtag matches base locale", func(t *testing.T) {
		t.Parallel()
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.Header.Set("Accept-Language", "en-GB")
		if got := FromRequest(r); got != "en" {
			t.Fatalf("got %q, want en", got)
		}
	})

	t.Run("nil request is safe", func(t *testing.T) {
		t.Parallel()
		if got := FromRequest(nil); got != DefaultLocale {
			t.Fatalf("got %q, want %q", got, DefaultLocale)
		}
	})
}
