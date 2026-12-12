package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/text/encoding/simplifiedchinese"
)

func TestWebTitleParsing(t *testing.T) {
	base, _ := url.Parse("https://example.com/read")
	for _, tc := range []struct{ html, want string }{
		{`<script>let t='<title>假标题</title>'</script><!-- <title>注释</title> --><svg><title>向量图</title></svg><title>  页面  &amp; &#x4e2d;文 </title><meta property="og:title" content="分享标题">`, "页面 & 中文"},
		{`<title>  </title><meta property="og:site_name" content="站点"><meta name="og:title" content="问题 &amp; 回答">`, "问题 & 回答"},
		{`<META PROPERTY="og:site_name" CONTENT="站点">`, "站点"},
		{`<body><h1>标题以外的内容</h1></body>`, ""},
	} {
		if got := parseWebPage(base, []byte(tc.html)).title; got != tc.want {
			t.Fatalf("title %q want %q", got, tc.want)
		}
	}
	encoded, err := simplifiedchinese.GBK.NewEncoder().String(`<meta charset="gbk"><title>中文标题</title>`)
	if err != nil {
		t.Fatal(err)
	}
	html, err := decodeWebHTML([]byte(encoded), "text/html")
	if err != nil || parseWebPage(base, html).title != "中文标题" {
		t.Fatalf("GBK: %q %v", html, err)
	}
}

func TestTabIconsBeforeAlternatives(t *testing.T) {
	png := mustTinyPNG(t)
	var manifestHits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/":
			http.Redirect(w, r, "/article/42", http.StatusFound)
		case "/article/42":
			fmt.Fprint(w, `<base href="../icons/"><title>文章 42</title><link rel="manifest" href="/site.json"><link rel="apple-touch-icon" href="app.png"><link rel="icon" sizes="16x16" href="tiny.png"><link rel="shortcut icon" sizes="128x128" href="tab.png?a=b&amp;c=d"><img class="logo" src="brand.png"><img class="avatar" src="me.png">`+strings.Repeat(" ", maxWebIconHTMLBytes))
		case "/icons/tab.png":
			if r.URL.Query().Get("c") != "d" {
				t.Error("icon entities not decoded")
			}
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(png)
		case "/site.json":
			manifestHits.Add(1)
			fmt.Fprint(w, `{"icons":[{"src":"/icons/app.png","sizes":"512x512"}]}`)
		case "/icons/me.png", "/icons/app.png", "/icons/brand.png", "/icons/tiny.png", "/favicon.ico":
			w.Header().Set("Content-Type", "image/svg+xml")
			fmt.Fprintf(w, `<svg xmlns="http://www.w3.org/2000/svg" width="32" height="32"><title>%s</title><rect width="30" height="30"/></svg>`, r.URL.Path)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	auto := resolveMetadata(context.Background(), server.URL, metadataFields{true, true})
	if auto.title != "文章 42" || !strings.HasPrefix(auto.iconData, "data:image/png;") || manifestHits.Load() != 0 {
		t.Fatalf("auto: %s %s manifest=%d", auto.title, auto.problem, manifestHits.Load())
	}
	manual, err := discoverWebIcons(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(manual.Candidates[0].URL, "/icons/tab.png") || !manual.Candidates[0].Automatic {
		t.Fatalf("first=%s", manual.Candidates[0].URL)
	}
	for _, item := range manual.Candidates {
		if item.Source == "avatar" && !item.Automatic {
			return
		}
	}
	t.Fatal("missing manual avatar")
}

func TestNoAutomaticAvatarAndIndependentFailures(t *testing.T) {
	png := mustTinyPNG(t)
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/article":
			fmt.Fprint(w, `<title>可用标题</title><img class="avatar" src="/avatar.png">`)
		case "/icon-only":
			fmt.Fprint(w, `<link rel="icon" href="/avatar.png">`)
		case "/avatar.png":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(png)
		case "/slow":
			<-r.Context().Done()
		case "/timeout":
			fmt.Fprint(w, `<title>保留标题</title><link rel="icon" href="/slow">`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer s.Close()
	both := metadataFields{true, true}
	title := resolveMetadata(context.Background(), s.URL+"/article", both)
	if title.title != "可用标题" || title.iconData != "" {
		t.Fatal("avatar was used")
	}
	icon := resolveMetadata(context.Background(), s.URL+"/icon-only", both)
	if icon.title != "" || icon.iconData == "" {
		t.Fatal("icon lost without title")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	partial := resolveMetadata(ctx, s.URL+"/timeout", both)
	if partial.title != "保留标题" || partial.problem != "网页解析超时" {
		t.Fatal("timeout discarded title")
	}
}

func TestLongTabTitleAndInlineFaviconPersist(t *testing.T) {
	title := strings.Repeat("超过编辑框原长度的标题", 10) + " · Example"
	image := `<svg xmlns="http://www.w3.org/2000/svg" width="48" height="48"><circle r="10" fill="#ff8800"/></svg>`
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprintf(w, `<title>%s</title><link rel="icon" href="data:image/svg+xml,%s">`, title, url.PathEscape(image))
	}))
	defer site.Close()
	svc := metadataService(t)
	addWeb(t, svc, "long", site.URL, "", nil)
	stored := itemByID(waitMetadata(t, svc), "long")
	if stored.Name != title || stored.Icon == nil || !strings.HasSuffix(stored.Icon.AssetID, ".svg") {
		t.Fatalf("lost long title or SVG: %+v", stored)
	}
}
