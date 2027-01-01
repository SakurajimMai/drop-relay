package server

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"

	"vitoolbox/internal/config"
	"vitoolbox/internal/p2p"
)

func extractTagGroup(body string, re *regexp.Regexp) string {
	m := re.FindStringSubmatch(body)
	if len(m) < 2 {
		return ""
	}
	return m[1]
}

func TestSEO_RoutesMultilingualMetaSSRAndSchema(t *testing.T) {
	ts, st := newTestHTTPServer(t)
	adminPath := st.Admin().AdminPath()

	reHtmlLang := regexp.MustCompile(`<html\s+lang="([^"]+)"`)
	reTitle := regexp.MustCompile(`<title>([^<]+)</title>`)
	reDesc := regexp.MustCompile(`<meta\s+name="description"\s+content="([^"]+)">`)
	reRobots := regexp.MustCompile(`<meta\s+name="robots"\s+content="([^"]+)">`)
	reCanonical := regexp.MustCompile(`<link\s+rel="canonical"\s+href="([^"]+)">`)
	reH1 := regexp.MustCompile(`<h1\s+class="seo-ssr-title">([^<]+)</h1>`)
	reJsonLD := regexp.MustCompile(`<script\s+type="application/ld\+json"\s+id="viSeoJsonLd">([^<]+)</script>`)

	routes := []string{"/", "/pan", "/img", "/txt", "/p2p", "/mcp-hub", "/feedback", "/docs"}

	for _, lang := range seoSupportedLangs {
		seenTitles := make(map[string]string)
		seenDescs := make(map[string]string)
		seenH1s := make(map[string]string)

		for _, rt := range routes {
			reqURL := ts.URL + rt + "?lang=" + lang
			res, err := http.Get(reqURL)
			if err != nil {
				t.Fatalf("GET %s: %v", reqURL, err)
			}
			raw, _ := io.ReadAll(res.Body)
			_ = res.Body.Close()
			if res.StatusCode != http.StatusOK {
				t.Fatalf("GET %s expected 200, got %d", reqURL, res.StatusCode)
			}
			if !strings.Contains(res.Header.Get("Vary"), "Accept-Language") {
				t.Fatalf("GET %s missing Vary: Accept-Language, got %q", reqURL, res.Header.Get("Vary"))
			}

			body := string(raw)

			if !strings.Contains(body, `data-nav="/docs"`) || !strings.Contains(body, `src="/js/docs.js`) {
				t.Fatalf("GET %s missing guide navigation or script", reqURL)
			}

			// Stealth security invariant: never leak /admin or secret adminPath
			if strings.Contains(body, `"/admin`) || strings.Contains(body, adminPath) {
				t.Fatalf("GET %s leaked admin path (%q) in HTML!", reqURL, adminPath)
			}

			if gotLang := extractTagGroup(body, reHtmlLang); gotLang != lang {
				t.Fatalf("GET %s expected <html lang=%q>, got %q", reqURL, lang, gotLang)
			}

			title := extractTagGroup(body, reTitle)
			desc := extractTagGroup(body, reDesc)
			h1 := extractTagGroup(body, reH1)
			robots := extractTagGroup(body, reRobots)
			canonical := extractTagGroup(body, reCanonical)
			jsonLDStr := extractTagGroup(body, reJsonLD)

			if title == "" || desc == "" || h1 == "" {
				t.Fatalf("GET %s missing title=%q desc=%q or h1=%q", reqURL, title, desc, h1)
			}
			if prev, dup := seenTitles[title]; dup {
				t.Fatalf("lang=%s duplicate <title> between %s and %s: %q", lang, prev, rt, title)
			}
			seenTitles[title] = rt
			if prev, dup := seenDescs[desc]; dup {
				t.Fatalf("lang=%s duplicate meta description between %s and %s: %q", lang, prev, rt, desc)
			}
			seenDescs[desc] = rt
			if prev, dup := seenH1s[h1]; dup {
				t.Fatalf("lang=%s duplicate SSR <h1> between %s and %s: %q", lang, prev, rt, h1)
			}
			seenH1s[h1] = rt

			if !strings.HasPrefix(robots, "index, follow") {
				t.Fatalf("GET %s expected indexable robots tag, got %q", reqURL, robots)
			}

			wantCanon := ts.URL + rt + "?lang=" + lang
			if canonical != wantCanon {
				t.Fatalf("GET %s expected canonical %q, got %q", reqURL, wantCanon, canonical)
			}

			// Verify full 9-tag hreflang cluster (x-default + 8 locales)
			if !strings.Contains(body, `rel="alternate" hreflang="x-default" href="`+ts.URL+rt+`"`) {
				t.Fatalf("GET %s missing hreflang x-default", reqURL)
			}
			for _, altCode := range seoSupportedLangs {
				needle := `rel="alternate" hreflang="` + altCode + `" href="` + ts.URL + rt + `?lang=` + altCode + `"`
				if !strings.Contains(body, needle) {
					t.Fatalf("GET %s missing hreflang %s (%s)", reqURL, altCode, needle)
				}
			}

			// Verify OpenGraph & Twitter Card social tags
			for _, socialNeedle := range []string{
				`property="og:type" content="website"`,
				`property="og:image" content="` + ts.URL + `/og-image.png"`,
				`property="og:image:width" content="1200"`,
				`property="og:image:height" content="630"`,
				`name="twitter:card" content="summary_large_image"`,
				`rel="manifest" href="/manifest.webmanifest"`,
				`rel="alternate" type="text/markdown" title="LLMs Context" href="/llms.txt"`,
			} {
				if !strings.Contains(body, socialNeedle) {
					t.Fatalf("GET %s missing tag %q", reqURL, socialNeedle)
				}
			}

			// Verify JSON-LD @graph structure & absence of deprecated HowTo / commercial FAQPage
			if jsonLDStr == "" {
				t.Fatalf("GET %s missing JSON-LD script", reqURL)
			}
			var ld map[string]any
			if err := json.Unmarshal([]byte(jsonLDStr), &ld); err != nil {
				t.Fatalf("GET %s invalid JSON-LD: %v\nraw=%s", reqURL, err, jsonLDStr)
			}
			if ld["@context"] != "https://schema.org" {
				t.Fatalf("GET %s expected @context https://schema.org, got %v", reqURL, ld["@context"])
			}
			graph, ok := ld["@graph"].([]any)
			if !ok || len(graph) != 3 {
				t.Fatalf("GET %s expected 3 @graph nodes (WebSite, WebApplication, BreadcrumbList), got %v", reqURL, ld["@graph"])
			}
			if strings.Contains(jsonLDStr, `"HowTo"`) || strings.Contains(jsonLDStr, `"FAQPage"`) {
				t.Fatalf("GET %s must not emit deprecated HowTo or restricted FAQPage schema: %s", reqURL, jsonLDStr)
			}
		}
	}

	// Verify Accept-Language negotiation without ?lang= query keeps bare canonical URL
	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/p2p", nil)
	req.Header.Set("Accept-Language", "ja-JP,ja;q=0.9,en-US;q=0.8")
	resJA, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("GET /p2p with Accept-Language ja-JP: %v", err)
	}
	rawJA, _ := io.ReadAll(resJA.Body)
	_ = resJA.Body.Close()
	bodyJA := string(rawJA)
	if got := extractTagGroup(bodyJA, reHtmlLang); got != "ja" {
		t.Fatalf("Accept-Language ja-JP expected <html lang=ja>, got %q", got)
	}
	if gotCanon := extractTagGroup(bodyJA, reCanonical); gotCanon != ts.URL+"/p2p" {
		t.Fatalf("Accept-Language negotiation without ?lang= must emit bare canonical %q, got %q", ts.URL+"/p2p", gotCanon)
	}
}

func TestSEO_EphemeralNoIndexLegacyAliasAndHostSanitization(t *testing.T) {
	ts, st := newTestHTTPServer(t)
	reRobots := regexp.MustCompile(`<meta\s+name="robots"\s+content="([^"]+)">`)
	reCanonical := regexp.MustCompile(`<link\s+rel="canonical"\s+href="([^"]+)">`)

	// 1. Ephemeral user PIN / pairing share URLs MUST be noindex, nofollow, noarchive
	for _, ep := range []struct {
		url       string
		wantCanon string
	}{
		{"/?code=4821", ts.URL + "/"},
		{"/pan?code=9102&lang=en", ts.URL + "/pan"},
		{"/p2p?connect=654321", ts.URL + "/p2p"},
		{"/p2p?pair=112233", ts.URL + "/p2p"},
		{"/img?token=secret-lease-token", ts.URL + "/img"},
	} {
		res, err := http.Get(ts.URL + ep.url)
		if err != nil {
			t.Fatalf("GET %s: %v", ep.url, err)
		}
		raw, _ := io.ReadAll(res.Body)
		_ = res.Body.Close()
		body := string(raw)

		if xrt := res.Header.Get("X-Robots-Tag"); xrt != "noindex, nofollow, noarchive" {
			t.Fatalf("GET %s expected X-Robots-Tag noindex, nofollow, noarchive, got %q", ep.url, xrt)
		}
		if mr := extractTagGroup(body, reRobots); mr != "noindex, nofollow, noarchive" {
			t.Fatalf("GET %s expected meta robots noindex, nofollow, noarchive, got %q", ep.url, mr)
		}
		if canon := extractTagGroup(body, reCanonical); canon != ep.wantCanon {
			t.Fatalf("GET %s expected clean canonical %q, got %q", ep.url, ep.wantCanon, canon)
		}
	}

	// 2. Legacy /qq route canonicalizes to /p2p with noindex, follow
	resQQ, err := http.Get(ts.URL + "/qq")
	if err != nil {
		t.Fatalf("GET /qq: %v", err)
	}
	rawQQ, _ := io.ReadAll(resQQ.Body)
	_ = resQQ.Body.Close()
	bodyQQ := string(rawQQ)
	if mr := extractTagGroup(bodyQQ, reRobots); mr != "noindex, follow" {
		t.Fatalf("GET /qq expected meta robots 'noindex, follow', got %q", mr)
	}
	if canon := extractTagGroup(bodyQQ, reCanonical); canon != ts.URL+"/p2p" {
		t.Fatalf("GET /qq expected canonical %q, got %q", ts.URL+"/p2p", canon)
	}

	// 3. Host-header injection & untrusted X-Forwarded-Host defense
	cfg := config.Default()
	cfg.DataDir = t.TempDir()
	srv, err := New(cfg, st, p2p.NewHub())
	if err != nil {
		t.Fatalf("server.New: %v", err)
	}
	badReq := httptest.NewRequest(http.MethodGet, "http://example.com/pan", nil)
	badReq.Host = `evil.tld"><script>alert(1)</script>`
	badReq.RemoteAddr = "203.0.113.42:51234" // Public untrusted IP
	badReq.Header.Set("X-Forwarded-Host", "spoofed.attacker.tld")
	badReq.Header.Set("X-Forwarded-Proto", "https")
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, badReq)
	safeBody := rec.Body.String()
	if strings.Contains(safeBody, "evil.tld") || strings.Contains(safeBody, "spoofed.attacker.tld") || strings.Contains(safeBody, "<script>alert(1)") {
		t.Fatalf("Host-header injection or untrusted X-Forwarded-Host leaked into HTML:\n%s", safeBody)
	}
	if canon := extractTagGroup(safeBody, reCanonical); canon != "http://localhost:8090/pan" {
		t.Fatalf("expected fallback canonical http://localhost:8090/pan, got %q", canon)
	}

	// Trusted reverse proxy (loopback/private peer) honors X-Forwarded-Proto & X-Forwarded-Host
	proxyReq := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8090/p2p", nil)
	proxyReq.RemoteAddr = "172.18.0.2:44210"
	proxyReq.Header.Set("X-Forwarded-Proto", "https")
	proxyReq.Header.Set("X-Forwarded-Host", "drop.example.org")
	proxyRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(proxyRec, proxyReq)
	if canon := extractTagGroup(proxyRec.Body.String(), reCanonical); canon != "https://drop.example.org/p2p" {
		t.Fatalf("trusted proxy expected canonical https://drop.example.org/p2p, got %q", canon)
	}

	// Configured PublicBaseURL overrides everything cleanly
	cfgPinned := config.Default()
	cfgPinned.DataDir = t.TempDir()
	cfgPinned.PublicBaseURL = "https://relay.official.example"
	srvPinned, err := New(cfgPinned, st, p2p.NewHub())
	if err != nil {
		t.Fatalf("server.New(cfgPinned): %v", err)
	}
	pinnedRec := httptest.NewRecorder()
	srvPinned.Handler().ServeHTTP(pinnedRec, badReq)
	if canon := extractTagGroup(pinnedRec.Body.String(), reCanonical); canon != "https://relay.official.example/pan" {
		t.Fatalf("PublicBaseURL expected canonical https://relay.official.example/pan, got %q", canon)
	}
}

func TestSEO_RobotsSitemapLLMsManifestAndPNGImages(t *testing.T) {
	ts, st := newTestHTTPServer(t)
	adminPath := st.Admin().AdminPath()

	// 1. /robots.txt
	resRob, err := http.Get(ts.URL + "/robots.txt")
	if err != nil {
		t.Fatalf("GET /robots.txt: %v", err)
	}
	rawRob, _ := io.ReadAll(resRob.Body)
	_ = resRob.Body.Close()
	robTxt := string(rawRob)
	if resRob.StatusCode != http.StatusOK || !strings.HasPrefix(resRob.Header.Get("Content-Type"), "text/plain") {
		t.Fatalf("/robots.txt status=%d ct=%q", resRob.StatusCode, resRob.Header.Get("Content-Type"))
	}
	for _, want := range []string{"User-agent: *", "Allow: /p2p", "Allow: /docs", "Disallow: /api/", "Disallow: /*?code=*", "User-agent: GPTBot", "User-agent: ClaudeBot", "User-agent: PerplexityBot", "Sitemap: " + ts.URL + "/sitemap.xml"} {
		if !strings.Contains(robTxt, want) {
			t.Fatalf("/robots.txt missing %q:\n%s", want, robTxt)
		}
	}
	if strings.Contains(strings.ToLower(robTxt), "/admin") || strings.Contains(robTxt, adminPath) {
		t.Fatalf("/robots.txt leaked admin path!")
	}

	// 2. /sitemap.xml
	resMap, err := http.Get(ts.URL + "/sitemap.xml")
	if err != nil {
		t.Fatalf("GET /sitemap.xml: %v", err)
	}
	rawMap, _ := io.ReadAll(resMap.Body)
	_ = resMap.Body.Close()
	mapStr := string(rawMap)
	if resMap.StatusCode != http.StatusOK || !strings.HasPrefix(resMap.Header.Get("Content-Type"), "application/xml") {
		t.Fatalf("/sitemap.xml status=%d ct=%q", resMap.StatusCode, resMap.Header.Get("Content-Type"))
	}
	if strings.Contains(strings.ToLower(mapStr), "/admin") || strings.Contains(mapStr, adminPath) {
		t.Fatalf("/sitemap.xml leaked admin path!")
	}
	if !strings.Contains(mapStr, "<loc>"+ts.URL+"/docs</loc>") {
		t.Fatal("sitemap missing user guide")
	}
	// Verify well-formed XML with 8 routes * (1 x-default + 8 locales) = 72 <url> nodes
	dec := xml.NewDecoder(bytes.NewReader(rawMap))
	urlCount := 0
	xhtmlLinkCount := 0
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("/sitemap.xml XML parse error: %v", err)
		}
		if se, ok := tok.(xml.StartElement); ok {
			if se.Name.Local == "url" {
				urlCount++
			}
			if se.Name.Local == "link" || se.Name.Local == "xhtml:link" {
				xhtmlLinkCount++
			}
		}
	}
	wantURLs := len(seoCanonicalRoutes) * (len(seoSupportedLangs) + 1)
	if urlCount != wantURLs {
		t.Fatalf("/sitemap.xml expected %d <url> entries, got %d", wantURLs, urlCount)
	}
	if xhtmlLinkCount != wantURLs*(len(seoSupportedLangs)+1) {
		t.Fatalf("/sitemap.xml expected %d hreflang links, got %d", wantURLs*(len(seoSupportedLangs)+1), xhtmlLinkCount)
	}

	// 3. /llms.txt & /llms-full.txt (AI Search / GEO)
	for _, ep := range []struct {
		path       string
		expectTech bool
	}{
		{"/llms.txt", false},
		{"/llms-full.txt", true},
	} {
		resLLM, err := http.Get(ts.URL + ep.path)
		if err != nil {
			t.Fatalf("GET %s: %v", ep.path, err)
		}
		rawLLM, _ := io.ReadAll(resLLM.Body)
		_ = resLLM.Body.Close()
		llmStr := string(rawLLM)
		if resLLM.StatusCode != http.StatusOK || !strings.HasPrefix(resLLM.Header.Get("Content-Type"), "text/markdown") {
			t.Fatalf("%s status=%d ct=%q", ep.path, resLLM.StatusCode, resLLM.Header.Get("Content-Type"))
		}
		if !strings.Contains(llmStr, "# DropRelay") || !strings.Contains(llmStr, ts.URL+"/mcp") || !strings.Contains(llmStr, ts.URL+"/docs") {
			t.Fatalf("%s missing heading, MCP endpoint or guide:\n%s", ep.path, llmStr)
		}
		if ep.expectTech && !strings.Contains(llmStr, "Two-Phase Anti-Crawler Peek -> Extract") {
			t.Fatalf("/llms-full.txt missing technical architecture section")
		}
		if strings.Contains(strings.ToLower(llmStr), "/admin") || strings.Contains(llmStr, adminPath) {
			t.Fatalf("%s leaked admin path!", ep.path)
		}
	}

	// 4. /manifest.webmanifest
	resMan, err := http.Get(ts.URL + "/manifest.webmanifest?lang=de")
	if err != nil {
		t.Fatalf("GET /manifest.webmanifest: %v", err)
	}
	rawMan, _ := io.ReadAll(resMan.Body)
	_ = resMan.Body.Close()
	if resMan.StatusCode != http.StatusOK || !strings.HasPrefix(resMan.Header.Get("Content-Type"), "application/manifest+json") {
		t.Fatalf("/manifest.webmanifest status=%d ct=%q", resMan.StatusCode, resMan.Header.Get("Content-Type"))
	}
	var man map[string]any
	if err := json.Unmarshal(rawMan, &man); err != nil {
		t.Fatalf("/manifest.webmanifest invalid JSON: %v", err)
	}
	if man["lang"] != "de" || man["display"] != "standalone" {
		t.Fatalf("/manifest.webmanifest unexpected fields: %v", man)
	}
	if strings.Contains(strings.ToLower(string(rawMan)), "/admin") || strings.Contains(string(rawMan), adminPath) {
		t.Fatalf("/manifest.webmanifest leaked admin path!")
	}

	// 5. Pure-Go Social & App Icon PNGs (/og-image.png 1200x630, /apple-touch-icon.png 180x180, /icon-512.png 512x512)
	for _, imgSpec := range []struct {
		path  string
		wantW int
		wantH int
	}{
		{"/og-image.png", 1200, 630},
		{"/apple-touch-icon.png", 180, 180},
		{"/icon-512.png", 512, 512},
	} {
		resImg, err := http.Get(ts.URL + imgSpec.path)
		if err != nil {
			t.Fatalf("GET %s: %v", imgSpec.path, err)
		}
		rawImg, _ := io.ReadAll(resImg.Body)
		_ = resImg.Body.Close()
		if resImg.StatusCode != http.StatusOK || resImg.Header.Get("Content-Type") != "image/png" {
			t.Fatalf("%s status=%d ct=%q", imgSpec.path, resImg.StatusCode, resImg.Header.Get("Content-Type"))
		}
		decoded, err := png.Decode(bytes.NewReader(rawImg))
		if err != nil {
			t.Fatalf("%s PNG decode failed: %v", imgSpec.path, err)
		}
		if decoded.Bounds().Dx() != imgSpec.wantW || decoded.Bounds().Dy() != imgSpec.wantH {
			t.Fatalf("%s expected %dx%d, got %dx%d", imgSpec.path, imgSpec.wantW, imgSpec.wantH, decoded.Bounds().Dx(), decoded.Bounds().Dy())
		}
		if imgSpec.path == "/og-image.png" {
			if dumpPath := os.Getenv("SEO_DUMP_OG_PNG"); dumpPath != "" {
				_ = os.WriteFile(dumpPath, rawImg, 0o644)
			}
		}

		// Verify HEAD succeeds with zero body
		headReq, _ := http.NewRequest(http.MethodHead, ts.URL+imgSpec.path, nil)
		headRes, err := http.DefaultClient.Do(headReq)
		if err != nil {
			t.Fatalf("HEAD %s: %v", imgSpec.path, err)
		}
		headBody, _ := io.ReadAll(headRes.Body)
		_ = headRes.Body.Close()
		if headRes.StatusCode != http.StatusOK || len(headBody) != 0 {
			t.Fatalf("HEAD %s expected 200 empty body, got status=%d len=%d", imgSpec.path, headRes.StatusCode, len(headBody))
		}
	}
}
