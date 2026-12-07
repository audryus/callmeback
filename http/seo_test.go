package http

import (
	"io"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/audryus/callmeback"
)

// builtIndex is the shape of web/index.html after a build: the head between
// the seo markers is the server's to fill.
const builtIndex = `<!doctype html>
<html lang="en">
  <head>
    <!-- seo: filled by the server -->
    <title>dev title</title>
    <!-- /seo -->
  </head>
  <body><div id="root"></div></body>
</html>`

func seoServer() *Server {
	s := NewServer(":0", fstest.MapFS{"index.html": {Data: []byte(builtIndex)}}, slog.New(slog.DiscardHandler))
	s.PublicURL = testPublicURL
	return s
}

func fetch(t *testing.T, s *Server, path string) (int, string) {
	t.Helper()
	resp, err := s.app.Test(httptest.NewRequest("GET", path, nil))
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(body)
}

// Search engines index each language at its own URL, and learn about the
// others from it.
func TestEachLanguageHasItsOwnIndexableLandingPage(t *testing.T) {
	s := seoServer()
	for _, tt := range []struct{ path, lang, title, canonical string }{
		{"/", "en", "Inspect every callback", testPublicURL + "/"},
		{"/pt-BR/", "pt-BR", "Inspecione cada callback", testPublicURL + "/pt-BR/"},
		{"/pt-BR", "pt-BR", "Inspecione cada callback", testPublicURL + "/pt-BR/"},
		{"/de/", "de", "Jeden Callback", testPublicURL + "/de/"},
	} {
		code, page := fetch(t, s, tt.path)
		for _, want := range []string{
			`<html lang="` + tt.lang + `">`, tt.title, `<link rel="canonical" href="` + tt.canonical + `" />`,
			`hreflang="en" href="` + testPublicURL + `/"`, `hreflang="pt-BR" href="` + testPublicURL + `/pt-BR/"`,
			`hreflang="de" href="` + testPublicURL + `/de/"`, `hreflang="x-default"`, `"@type":"WebApplication"`,
			// Link previews need an absolute image URL; every language shares
			// the English one.
			`<meta property="og:image" content="` + testPublicURL + `/og.png" />`,
			`<meta name="twitter:card" content="summary_large_image" />`,
		} {
			if code != 200 || !strings.Contains(page, want) {
				t.Errorf("%s: %d, missing %s", tt.path, code, want)
			}
		}
		if strings.Contains(page, "noindex") || strings.Contains(page, "dev title") {
			t.Errorf("%s: kept the dev head or is noindex:\n%s", tt.path, page)
		}
	}
}

// The app, sign-in and endpoint pages are private or temporary: they must
// never show up in search results.
func TestOnlyLandingPagesAreIndexed(t *testing.T) {
	s := seoServer()
	for _, path := range []string{"/app", "/signin", "/e/0190a0d4-0000-4000-8000-000000000000", "/pt-BR/app", "/de/signin"} {
		code, page := fetch(t, s, path)
		if code != 200 || !strings.Contains(page, `<meta name="robots" content="noindex" />`) {
			t.Errorf("%s: %d, not noindex:\n%s", path, code, page)
		}
	}
	if _, page := fetch(t, s, "/de/app"); !strings.Contains(page, `<html lang="de">`) {
		t.Errorf("/de/app is not in German: %s", page)
	}
	// A path that only starts like a prefix is not that language.
	if _, page := fetch(t, s, "/devices"); !strings.Contains(page, `<html lang="en">`) {
		t.Errorf("/devices: %s", page)
	}
}

func TestCrawlersFindTheSitemapAndStayOutOfTheAPIAndCaptures(t *testing.T) {
	s := seoServer()
	_, robots := fetch(t, s, "/robots.txt")
	for _, want := range []string{"Disallow: /api/", "Disallow: /c/", "Disallow: /f/", "Sitemap: " + testPublicURL + "/sitemap.xml"} {
		if !strings.Contains(robots, want) {
			t.Errorf("robots.txt misses %q:\n%s", want, robots)
		}
	}
	_, sitemap := fetch(t, s, "/sitemap.xml")
	for _, want := range []string{"<loc>" + testPublicURL + "/</loc>", "<loc>" + testPublicURL + "/pt-BR/</loc>", "<loc>" + testPublicURL + "/de/</loc>"} {
		if !strings.Contains(sitemap, want) {
			t.Errorf("sitemap misses %q:\n%s", want, sitemap)
		}
	}
}

// A language model reading /llms.txt learns the real URL to send to and the
// limits the server enforces.
func TestLLMsTxtExplainsHowToSendToAnEndpoint(t *testing.T) {
	code, txt := fetch(t, seoServer(), "/llms.txt")
	for _, want := range []string{"# callmeback", testPublicURL + "/c/{uuid}", "1 MiB", "120 requests a minute", "newest 10 requests for 2 hours", testPublicURL + "/pt-BR/"} {
		if code != 200 || !strings.Contains(txt, want) {
			t.Errorf("%d, llms.txt misses %q:\n%s", code, want, txt)
		}
	}
}

// Every response, page or API, refuses framing and sniffing and pins HTTPS,
// even though TLS ends at the proxy and the server sees plain HTTP.
func TestEveryResponseCarriesTheSecurityHeaders(t *testing.T) {
	s := seoServer()
	for _, path := range []string{"/", "/api/nope", "/robots.txt"} {
		resp, err := s.app.Test(httptest.NewRequest("GET", path, nil))
		if err != nil {
			t.Fatal(err)
		}
		for header, want := range map[string]string{
			"X-Frame-Options":              "DENY",
			"X-Content-Type-Options":       "nosniff",
			"Strict-Transport-Security":    "max-age=31536000; includeSubDomains",
			"Referrer-Policy":              "strict-origin-when-cross-origin",
			"Permissions-Policy":           "geolocation=(), microphone=(), camera=(), payment=(), usb=()",
			"Cross-Origin-Opener-Policy":   "same-origin",
			"Cross-Origin-Resource-Policy": "same-origin",
			"X-XSS-Protection":             "0",
		} {
			if got := resp.Header.Get(header); got != want {
				t.Errorf("%s: %s = %q, want %q", path, header, got, want)
			}
		}
		if csp := resp.Header.Get("Content-Security-Policy"); !strings.Contains(csp, "frame-ancestors 'none'") {
			t.Errorf("%s: CSP %q", path, csp)
		}
		// No other site may read these responses from a browser.
		if acao := resp.Header.Get("Access-Control-Allow-Origin"); acao != "" {
			t.Errorf("%s: Access-Control-Allow-Origin %q", path, acao)
		}
	}
}

// A self-hosted server is a private tool: no landing page to show, nothing
// for search engines or language models to find.
func TestSelfHostedServerOpensTheAppAndHidesFromCrawlers(t *testing.T) {
	s := seoServer()
	s.LocalUser = &callmeback.LocalUser
	for path, want := range map[string]string{"/": "/app", "/pt-BR/": "/pt-BR/app", "/de": "/de/app"} {
		resp, err := s.app.Test(httptest.NewRequest("GET", path, nil))
		if err != nil {
			t.Fatal(err)
		}
		if loc := resp.Header.Get("Location"); resp.StatusCode != 302 || loc != want {
			t.Errorf("GET %s = %d → %q, want 302 → %q", path, resp.StatusCode, loc, want)
		}
	}
	for _, path := range []string{"/robots.txt", "/sitemap.xml", "/llms.txt"} {
		if status, _ := fetch(t, s, path); status != 404 {
			t.Errorf("GET %s = %d, want 404", path, status)
		}
	}
	if _, body := fetch(t, s, "/app"); !strings.Contains(body, "noindex") {
		t.Error("/app is not noindex")
	}
}
