package http

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html"
	"io/fs"
	"strings"
	"text/template"

	"github.com/gofiber/fiber/v3"

	"github.com/audryus/callmeback"
)

// locale is a language the frontend is served in (web/project.inlang).
// English is at /, the others under their prefix.
type locale struct {
	code, prefix, ogLocale, name string
	title, description           string
}

var locales = []locale{
	{
		code: "en", prefix: "", ogLocale: "en_US", name: "English",
		title:       "callmeback · Inspect every callback and webhook",
		description: "callmeback gives you a unique URL that captures every callback and webhook sent to it, so you can see exactly what other systems send you.",
	},
	{
		code: "pt-BR", prefix: "/pt-BR", ogLocale: "pt_BR", name: "Português",
		title:       "callmeback · Inspecione cada callback e webhook",
		description: "O callmeback dá a você uma URL única que captura cada callback e webhook enviado a ela, para você ver exatamente o que outros sistemas enviam.",
	},
	{
		code: "de", prefix: "/de", ogLocale: "de_DE", name: "Deutsch",
		title:       "callmeback · Jeden Callback und Webhook inspizieren",
		description: "callmeback gibt dir eine eindeutige URL, die jeden Callback und Webhook erfasst, der an sie gesendet wird, damit du genau siehst, was andere Systeme dir schicken.",
	},
}

// pageLocale returns the locale path is in and whether path is that
// locale's landing page, the only page search engines should index.
func pageLocale(path string) (locale, bool) {
	for _, l := range locales[1:] {
		if rest, ok := strings.CutPrefix(path, l.prefix); ok && (rest == "" || rest[0] == '/') {
			return l, rest == "" || rest == "/"
		}
	}
	return locales[0], path == "/"
}

// home is the landing page's URL in l, as the frontend links to it.
func (s *Server) home(l locale) string { return s.PublicURL + l.prefix + "/" }

// site is what the server builds once from the frontend's index.html and
// PublicURL: each page's HTML and the files for crawlers.
type site struct {
	landing, other        map[string][]byte // by locale code
	robots, sitemap, llms []byte
}

// buildSite reads index.html and fills its head for each locale. Without a
// frontend build, the pages are nil and the SPA routes answer 404.
func (s *Server) buildSite() (*site, error) {
	st := &site{landing: map[string][]byte{}, other: map[string][]byte{}}
	if index, err := fs.ReadFile(s.frontend, "index.html"); err == nil {
		for _, l := range locales {
			st.landing[l.code] = withHead(index, l.code, s.landingHead(l))
			st.other[l.code] = withHead(index, l.code, otherHead(l))
		}
	}
	st.robots = fmt.Appendf(nil, "User-agent: *\nDisallow: /api/\nDisallow: /c/\nDisallow: /f/\nAllow: /\n\nSitemap: %s/sitemap.xml\n", s.PublicURL)
	st.sitemap = s.sitemap()
	var llms bytes.Buffer
	if err := llmsTemplate.Execute(&llms, map[string]any{
		"URL": s.PublicURL, "MaxBody": callmeback.MaxCallbackBody >> 20, "PerMinute": s.Limits.CapturesPerMinute,
		"Keep": s.Limits.CallbacksPerEndpoint, "KeepHours": int(s.Limits.MessageRetention.Hours()), "Locales": locales, "Home": s.home,
	}); err != nil {
		return nil, err
	}
	st.llms = llms.Bytes()
	return st, nil
}

// withHead puts lang on <html> and head between index.html's seo markers.
// Without the markers, as in an unexpected build, the page keeps its own.
func withHead(index []byte, lang, head string) []byte {
	page := string(index)
	start, end := strings.Index(page, "<!-- seo"), strings.Index(page, "<!-- /seo -->")
	if start < 0 || end < start {
		return index
	}
	page = page[:start] + head + page[end+len("<!-- /seo -->"):]
	return []byte(strings.Replace(page, `<html lang="en">`, `<html lang="`+lang+`">`, 1))
}

// landingHead is a landing page's head: what search results and link
// previews show, the page in each language, and what the product is.
func (s *Server) landingHead(l locale) string {
	var b strings.Builder
	attr := html.EscapeString
	fmt.Fprintf(&b, "<title>%s</title>\n", attr(l.title))
	fmt.Fprintf(&b, "    <meta name=\"description\" content=\"%s\" />\n", attr(l.description))
	fmt.Fprintf(&b, "    <link rel=\"canonical\" href=\"%s\" />\n", attr(s.home(l)))
	for _, alt := range locales {
		fmt.Fprintf(&b, "    <link rel=\"alternate\" hreflang=\"%s\" href=\"%s\" />\n", alt.code, attr(s.home(alt)))
	}
	fmt.Fprintf(&b, "    <link rel=\"alternate\" hreflang=\"x-default\" href=\"%s\" />\n", attr(s.home(locales[0])))
	for _, m := range [][2]string{
		{"og:type", "website"}, {"og:site_name", "callmeback"}, {"og:title", l.title},
		{"og:description", l.description}, {"og:url", s.home(l)}, {"og:locale", l.ogLocale},
		// One English image for every language (web/scripts/og-image.mjs).
		{"og:image", s.PublicURL + "/og.png"}, {"og:image:width", "1200"}, {"og:image:height", "630"},
		{"og:image:alt", "callmeback: see exactly what other systems send you"},
	} {
		fmt.Fprintf(&b, "    <meta property=\"%s\" content=\"%s\" />\n", m[0], attr(m[1]))
	}
	for _, alt := range locales {
		if alt.code != l.code {
			fmt.Fprintf(&b, "    <meta property=\"og:locale:alternate\" content=\"%s\" />\n", alt.ogLocale)
		}
	}
	b.WriteString("    <meta name=\"twitter:card\" content=\"summary_large_image\" />\n")
	// json.Marshal escapes <, > and &, so nothing in it can end the script.
	ld, _ := json.Marshal(map[string]any{
		"@context": "https://schema.org", "@type": "WebApplication",
		"name": "callmeback", "url": s.home(l), "description": l.description, "inLanguage": l.code,
		"applicationCategory": "DeveloperApplication", "operatingSystem": "Any",
		"offers": map[string]any{"@type": "Offer", "price": "0", "priceCurrency": "USD"},
	})
	fmt.Fprintf(&b, "    <script type=\"application/ld+json\">%s</script>", ld)
	return b.String()
}

// otherHead is the head of every other page: the app, sign-in and the
// endpoints' pages, which are private or temporary and stay out of search.
func otherHead(l locale) string {
	return fmt.Sprintf("<title>callmeback</title>\n    <meta name=\"description\" content=\"%s\" />\n"+
		"    <meta name=\"robots\" content=\"noindex\" />", html.EscapeString(l.description))
}

// sitemap lists the landing pages, each with its other languages.
func (s *Server) sitemap() []byte {
	var b bytes.Buffer
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	b.WriteString(`<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9" xmlns:xhtml="http://www.w3.org/1999/xhtml">` + "\n")
	for _, l := range locales {
		fmt.Fprintf(&b, "  <url>\n    <loc>%s</loc>\n", html.EscapeString(s.home(l)))
		for _, alt := range locales {
			fmt.Fprintf(&b, "    <xhtml:link rel=\"alternate\" hreflang=\"%s\" href=\"%s\" />\n", alt.code, html.EscapeString(s.home(alt)))
		}
		fmt.Fprintf(&b, "    <xhtml:link rel=\"alternate\" hreflang=\"x-default\" href=\"%s\" />\n  </url>\n", html.EscapeString(s.home(locales[0])))
	}
	b.WriteString("</urlset>\n")
	return b.Bytes()
}

// llmsTemplate is /llms.txt (llmstxt.org): what callmeback is and how to
// use it, for language models. The numbers come from the code, so it can't
// drift from what the server does.
var llmsTemplate = template.Must(template.New("llms").Parse(`# callmeback

> callmeback is a web app for inspecting HTTP callbacks and webhooks. A user signs in, creates an endpoint and gets a unique URL ({{.URL}}/c/{uuid}). Every HTTP request sent to that URL is stored and shown on the endpoint's page, with its method, path, query string, headers and body.

## What it is for

- Debugging callbacks and webhooks from payment providers, OAuth apps, CI jobs and other services: see exactly what they send.
- Checking signatures, headers and payload formats before writing the code that handles them.

## How it works

1. Sign in at {{.URL}}/signin with a one-time code sent by email, or with GitHub, Google or Microsoft. There is no password.
2. Create an endpoint. The free plan has one endpoint per user.
3. Give the endpoint's URL to the system that sends the callback.
4. Open the endpoint's page, {{.URL}}/e/{uuid}, to see each request as it arrives. The page checks for new requests every 2 seconds.

## Sending to an endpoint

- URL: ` + "`{{.URL}}/c/{uuid}`" + `, plus any path after it: ` + "`/c/{uuid}/orders/42?x=1`" + ` is stored with path ` + "`/orders/42`" + ` and query ` + "`x=1`" + `.
- Any method (GET, POST, PUT, PATCH, DELETE…) and any content type. Sending needs no authentication.
- The reply is ` + "`200 OK`" + ` with ` + "`{\"ok\":true,\"id\":\"<request id>\"}`" + `, so the sender counts the delivery as done.
- Bodies up to {{.MaxBody}} MiB; a larger one is refused with 413.
- Up to {{.PerMinute}} requests a minute per endpoint; more are refused with 429 and Retry-After.
- An endpoint keeps its newest {{.Keep}} requests for {{.KeepHours}} hours; older ones are deleted.

Example:

    curl -X POST {{.URL}}/c/{uuid} -H 'Content-Type: application/json' -d '{"event":"order.paid"}'

## Privacy

An endpoint's page is public: anyone with its link can read the requests it received. Only its owner can clear them or delete the endpoint. Don't send real secrets to an endpoint.

## Pages
{{range .Locales}}
- [callmeback ({{.Name}})]({{call $.Home .}}){{end}}
- [Sign in]({{.URL}}/signin)
`))

// Exported for the template.
func (l locale) Name() string { return l.name }

// handleSPA serves the frontend's index.html for paths that aren't files,
// with the head of the page's locale, so the React router can take over.
func (s *Server) handleSPA(c fiber.Ctx) error {
	if strings.HasPrefix(c.Path(), "/api") {
		return fiber.ErrNotFound
	}
	st, err := s.site()
	if err != nil {
		return err
	}
	l, landing := pageLocale(c.Path())
	if landing && s.LocalUser != nil {
		// A self-hosted server has no landing page: it opens the app.
		return c.Redirect().Status(fiber.StatusFound).To(l.prefix + "/app")
	}
	page := st.other[l.code]
	if landing {
		page = st.landing[l.code]
	}
	if page == nil {
		return c.Status(fiber.StatusNotFound).SendString("frontend not built: run `make build`")
	}
	c.Type("html")
	// The static handler set 404 before falling back here.
	return c.Status(fiber.StatusOK).Send(page)
}

// crawlerFile serves one of the files built for crawlers. A self-hosted
// server has none: it is not meant to be found.
func (s *Server) crawlerFile(contentType string, pick func(*site) []byte) fiber.Handler {
	return func(c fiber.Ctx) error {
		if s.LocalUser != nil {
			return fiber.ErrNotFound
		}
		st, err := s.site()
		if err != nil {
			return err
		}
		c.Set(fiber.HeaderContentType, contentType)
		c.Set(fiber.HeaderCacheControl, "public, max-age=3600")
		return c.Send(pick(st))
	}
}
