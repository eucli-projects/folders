package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"unicode/utf8"

	"golang.org/x/net/html"
	"golang.org/x/net/html/charset"
)

// A page is read once for both the title and icon links. Never run page scripts or use browser state.
type webPage struct {
	url      *url.URL
	title    string
	refs     []webIconRef
	manifest string
}

func loadWebPage(ctx context.Context, client *http.Client, raw string) (webPage, error) {
	target, err := normalizeCollectionTarget(collectionTarget{Kind: "url", URL: raw})
	if err != nil {
		return webPage{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target.URL, nil)
	if err != nil {
		return webPage{}, err
	}
	if req.URL.User != nil {
		return webPage{}, errors.New("不自动读取含用户凭据的网址")
	}
	req.Header.Set("User-Agent", webIconUserAgent)
	req.Header.Set("Accept", "text/html,application/xhtml+xml;q=0.9,*/*;q=0.6")
	res, err := client.Do(req)
	if err != nil {
		return webPage{}, err
	}
	defer func() { _ = res.Body.Close() }()
	page := webPage{url: res.Request.URL}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return page, fmt.Errorf("HTTP %d", res.StatusCode)
	}
	// A long article must not invalidate metadata already present in the head.
	body, err := io.ReadAll(io.LimitReader(res.Body, maxWebIconHTMLBytes))
	if err != nil {
		return page, err
	}
	decoded, err := decodeWebHTML(body, res.Header.Get("Content-Type"))
	if err != nil {
		return page, err
	}
	return parseWebPage(page.url, decoded), nil
}

func decodeWebHTML(body []byte, contentType string) ([]byte, error) {
	encoding, name, certain := charset.DetermineEncoding(body, contentType)
	if name == "utf-8" || (!certain && name == "windows-1252" && utf8.Valid(body)) {
		return body, nil
	}
	return encoding.NewDecoder().Bytes(body)
}

func tagFromToken(t html.Token) htmlTag {
	attrs := make(map[string]string, len(t.Attr))
	for _, a := range t.Attr {
		if _, found := attrs[a.Key]; !found {
			attrs[a.Key] = strings.TrimSpace(a.Val)
		}
	}
	return htmlTag{Name: t.Data, Attrs: attrs}
}

func parseWebPage(u *url.URL, body []byte) webPage {
	z := html.NewTokenizer(bytes.NewReader(body))
	var tags []htmlTag
	var title, openGraph, site string
	base := u
	for {
		kind := z.Next()
		if kind == html.ErrorToken {
			break
		}
		if kind != html.StartTagToken && kind != html.SelfClosingTagToken {
			continue
		}
		tag := tagFromToken(z.Token())
		switch tag.Name {
		case "title":
			if title == "" && z.Next() == html.TextToken {
				title = webTitle(z.Token().Data)
			}
		case "meta":
			value := webTitle(tag.Attrs["content"])
			switch strings.ToLower(firstNonEmpty(tag.Attrs["property"], tag.Attrs["name"])) {
			case "og:title":
				openGraph = firstNonEmpty(openGraph, value)
			case "og:site_name":
				site = firstNonEmpty(site, value)
			}
			tags = append(tags, tag)
		case "base":
			if base == u && tag.Attrs["href"] != "" {
				if parsed, err := u.Parse(tag.Attrs["href"]); err == nil && (parsed.Scheme == "http" || parsed.Scheme == "https") {
					base = parsed
				}
			}
		case "link", "img", "source":
			tags = append(tags, tag)
		case "svg":
			if kind == html.StartTagToken {
				if icon := inlineLogo(z, tag); icon != "" {
					tags = append(tags, htmlTag{Name: "svg", Attrs: map[string]string{"src": icon}})
				}
			}
		}
	}
	page := webPage{url: u, title: firstNonEmpty(title, openGraph, site)}
	for _, tag := range tags {
		page.addTag(base, tag)
	}
	return page
}

func webTitle(value string) string { return strings.Join(strings.Fields(value), " ") }

func (p *webPage) addTag(base *url.URL, tag htmlTag) {
	order := len(p.refs)
	switch tag.Name {
	case "link":
		refs, manifest := webIconRefsFromLinkTag(base, tag, order)
		if p.manifest == "" {
			p.manifest = manifest
		}
		p.refs = append(p.refs, refs...)
	case "meta":
		p.refs = append(p.refs, webIconRefsFromMetaTag(base, tag, order)...)
	case "img", "source":
		p.refs = append(p.refs, webIconRefsFromImageTag(base, tag, order)...)
	case "svg":
		p.refs = append(p.refs, webIconRef{URL: tag.Attrs["src"], Label: "内联 SVG Logo", Source: "inline-svg", MediaType: "image/svg+xml", Priority: priorityLogo, Order: order})
	}
}

// Consume the entire SVG, including its own <title> (not the document title).
func inlineLogo(z *html.Tokenizer, tag htmlTag) string {
	want := hasLogoSemantic(htmlTagSemanticText(tag))
	var svg bytes.Buffer
	if want {
		svg.Write(z.Raw())
	}
	for depth := 1; depth > 0; {
		kind := z.Next()
		if kind == html.ErrorToken {
			return ""
		}
		if want {
			if svg.Len()+len(z.Raw()) > maxInlineSVGIconBytes {
				want = false
			} else {
				svg.Write(z.Raw())
			}
		}
		if kind != html.StartTagToken && kind != html.EndTagToken {
			continue
		}
		name, _ := z.TagName()
		if string(name) != "svg" {
			continue
		}
		if kind == html.StartTagToken {
			depth++
		} else {
			depth--
		}
	}
	if !want {
		return ""
	}
	return "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString(svg.Bytes())
}
