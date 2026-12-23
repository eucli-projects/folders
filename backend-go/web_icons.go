package main

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"image"
	"io"
	"mime"
	"net/http"
	"net/url"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	maxWebIconHTMLBytes     = 1024 * 1024
	maxWebIconManifestBytes = 512 * 1024
	maxInlineSVGIconBytes   = 160 * 1024
	maxWebIconCandidates    = 24
	maxWebIconFetchRefs     = 48
	webIconRequestTimeout   = 12 * time.Second
	webIconUserAgent        = "FastWindowFolders/1.0 WebIconDiscovery"
)

type webIconDiscoveryPayload struct {
	URL     string `json:"url"`
	DelayMS int    `json:"delayMs,omitempty"`
}

type webIconDiscoveryResult struct {
	URL        string             `json:"url"`
	Candidates []webIconCandidate `json:"candidates"`
	Warnings   []string           `json:"warnings,omitempty"`
}

type webIconCandidate struct {
	Automatic bool   `json:"automatic"`
	ID        string `json:"id"`
	Label     string `json:"label"`
	Source    string `json:"source"`
	URL       string `json:"url"`
	MediaType string `json:"mediaType"`
	Sizes     string `json:"sizes,omitempty"`
	Width     int    `json:"width,omitempty"`
	Height    int    `json:"height,omitempty"`
	AssetID   string `json:"assetId,omitempty"`
	DataURL   string `json:"dataUrl,omitempty"`
}

type webIconCandidateHandler func(candidate webIconCandidate) (webIconCandidate, error)

type webIconRef struct {
	URL       string
	Label     string
	Source    string
	MediaType string
	Sizes     string
	Priority  int
	Order     int
}

type htmlTag struct {
	Name  string
	Attrs map[string]string
}

func discoverWebIcons(rawURL string) (webIconDiscoveryResult, error) {
	return discoverWebIconsWithProgress(context.Background(), rawURL, nil)
}

func discoverWebIconsWithProgress(ctx context.Context, rawURL string, onCandidate webIconCandidateHandler) (webIconDiscoveryResult, error) {
	client := webIconHTTPClient(rawURL)
	defer client.CloseIdleConnections()
	page, err := loadWebPage(ctx, client, rawURL)
	if err != nil && page.url == nil {
		return webIconDiscoveryResult{}, fmt.Errorf("fetch web page failed: %w", err)
	}
	result, err := page.icons(ctx, client, false, onCandidate)
	if err != nil {
		return webIconDiscoveryResult{}, err
	}
	if len(result.Candidates) == 0 {
		return result, errors.New("未发现可用网页图标")
	}
	return result, nil
}

func fetchWebResource(ctx context.Context, client *http.Client, rawURL string, maxBytes int64, accept string) ([]byte, *url.URL, error) {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || parsed == nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return nil, nil, errors.New("valid http or https url is required")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set("User-Agent", webIconUserAgent)
	req.Header.Set("Accept", accept)
	resp, err := client.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, nil, fmt.Errorf("unexpected HTTP status %d", resp.StatusCode)
	}
	if resp.ContentLength > maxBytes {
		return nil, nil, fmt.Errorf("response is too large: max %d bytes", maxBytes)
	}
	payload, err := readLimited(resp.Body, maxBytes)
	if err != nil {
		return nil, nil, err
	}
	return payload, resp.Request.URL, nil
}

func readLimited(reader io.Reader, maxBytes int64) ([]byte, error) {
	payload, err := io.ReadAll(io.LimitReader(reader, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(payload)) > maxBytes {
		return nil, fmt.Errorf("response is too large: max %d bytes", maxBytes)
	}
	return payload, nil
}

func webIconRefsFromLinkTag(baseURL *url.URL, tag htmlTag, order int) ([]webIconRef, string) {
	rel := strings.ToLower(strings.TrimSpace(tag.Attrs["rel"]))
	href := strings.TrimSpace(tag.Attrs["href"])
	if rel == "" || href == "" {
		return nil, ""
	}
	resolved, ok := resolveWebIconURL(baseURL, href)
	if !ok {
		return nil, ""
	}
	tokens := relTokens(rel)
	if hasRelToken(tokens, "manifest") {
		return nil, resolved
	}
	label, source, priority, isIcon := classifyLinkIconRel(tokens)
	if !isIcon {
		return nil, ""
	}
	return []webIconRef{{URL: resolved, Label: label, Source: source, MediaType: strings.TrimSpace(tag.Attrs["type"]), Sizes: strings.TrimSpace(tag.Attrs["sizes"]), Priority: priority, Order: order}}, ""
}

func webIconRefsFromMetaTag(baseURL *url.URL, tag htmlTag, order int) []webIconRef {
	name := strings.ToLower(strings.TrimSpace(firstNonEmpty(tag.Attrs["name"], tag.Attrs["property"])))
	content := strings.TrimSpace(tag.Attrs["content"])
	if name == "" || content == "" {
		return nil
	}
	resolved, ok := resolveWebIconURL(baseURL, content)
	if !ok {
		return nil
	}
	if strings.HasPrefix(name, "msapplication-") && (strings.Contains(name, "image") || strings.Contains(name, "logo") || strings.Contains(name, "tileimage")) {
		return []webIconRef{{URL: resolved, Label: "Windows 磁贴图标", Source: "meta", Priority: priorityExtra, Order: order}}
	}
	switch name {
	case "avatar", "author:image", "profile:image", "profile:avatar", "twitter:creator:image", "twitter:site:image":
		return []webIconRef{{URL: resolved, Label: "作者头像", Source: "avatar", Priority: priorityAvatar, Order: order}}
	default:
		return nil
	}
}

func webIconRefsFromImageTag(baseURL *url.URL, tag htmlTag, order int) []webIconRef {
	semantic := htmlTagSemanticText(tag)
	label := ""
	source := ""
	priority := 0
	if hasLogoSemantic(semantic) && !hasAvatarSemantic(semantic) {
		label = "网站 Logo"
		source = "brand-logo"
		priority = priorityLogo
	} else if hasAvatarSemantic(semantic) {
		label = "作者头像"
		source = "avatar"
		priority = priorityAvatar
	} else {
		return nil
	}
	imageURL := imageURLFromTag(tag)
	if imageURL == "" {
		return nil
	}
	resolved, ok := resolveWebIconURL(baseURL, imageURL)
	if !ok {
		return nil
	}
	return []webIconRef{{URL: resolved, Label: label, Source: source, MediaType: strings.TrimSpace(tag.Attrs["type"]), Sizes: imageTagSizes(tag), Priority: priority, Order: order}}
}

func imageTagSizes(tag htmlTag) string {
	if sizes := strings.TrimSpace(tag.Attrs["sizes"]); sizes != "" {
		return sizes
	}
	width := strings.TrimSpace(tag.Attrs["width"])
	height := strings.TrimSpace(tag.Attrs["height"])
	if width == "" || height == "" {
		return ""
	}
	return width + "x" + height
}

func commonLogoPathRefs(pageURL *url.URL, order int) []webIconRef {
	paths := []string{
		"/logo.svg",
		"/logo.png",
		"/brand.svg",
		"/brand.png",
		"/assets/logo.svg",
		"/assets/logo.png",
		"/static/logo.svg",
		"/static/logo.png",
	}
	refs := make([]webIconRef, 0, len(paths))
	for index, path := range paths {
		base := *pageURL
		base.Path = path
		base.RawQuery = ""
		base.Fragment = ""
		refs = append(refs, webIconRef{URL: base.String(), Label: "站点 Logo", Source: "site-logo", Priority: priorityGuess, Order: order + index})
	}
	return refs
}

func classifyLinkIconRel(tokens map[string]bool) (label string, source string, priority int, ok bool) {
	switch {
	case hasRelToken(tokens, "apple-touch-icon") || hasRelToken(tokens, "apple-touch-icon-precomposed"):
		return "Apple Touch 图标", "html", priorityApple, true
	case hasRelToken(tokens, "mask-icon"):
		return "Mask SVG 图标", "html", priorityExtra, true
	case hasRelToken(tokens, "fluid-icon"):
		return "Fluid 图标", "html", priorityExtra, true
	case hasRelToken(tokens, "icon"):
		return "Favicon", "html", priorityFavicon, true
	default:
		return "", "", 0, false
	}
}

func htmlTagSemanticText(tag htmlTag) string {
	keys := []string{"id", "class", "alt", "title", "aria-label", "itemprop", "property", "name", "role", "src", "srcset", "href", "data-src", "data-lazy-src", "data-original"}
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		if value := strings.TrimSpace(tag.Attrs[key]); value != "" {
			parts = append(parts, value)
		}
	}
	return strings.ToLower(strings.Join(parts, " "))
}

func hasLogoSemantic(text string) bool {
	if text == "" {
		return false
	}
	if containsAny(text, []string{"logo", "brand", "site-logo", "site_logo", "navbar-brand", "header-logo", "masthead", "wordmark"}) {
		return true
	}
	return false
}

func hasAvatarSemantic(text string) bool {
	if text == "" {
		return false
	}
	if containsAny(text, []string{"avatar", "author", "creator", "channel", "profile", "userpic", "user-pic", "headshot", "face"}) {
		return true
	}
	return false
}

func containsAny(text string, needles []string) bool {
	for _, needle := range needles {
		if strings.Contains(text, needle) {
			return true
		}
	}
	return false
}

func imageURLFromTag(tag htmlTag) string {
	for _, key := range []string{"src", "data-src", "data-lazy-src", "data-original", "data-url"} {
		if value := strings.TrimSpace(tag.Attrs[key]); value != "" {
			return value
		}
	}
	return bestSrcSetURL(firstNonEmpty(tag.Attrs["srcset"], tag.Attrs["data-srcset"]))
}

func bestSrcSetURL(srcset string) string {
	type srcsetCandidate struct {
		url   string
		score float64
	}
	best := srcsetCandidate{}
	for _, rawPart := range strings.Split(srcset, ",") {
		part := strings.TrimSpace(rawPart)
		if part == "" {
			continue
		}
		fields := strings.Fields(part)
		if len(fields) == 0 {
			continue
		}
		score := 1.0
		if len(fields) > 1 {
			score = srcsetDescriptorScore(fields[1])
		}
		if fields[0] != "" && score >= best.score {
			best = srcsetCandidate{url: fields[0], score: score}
		}
	}
	return best.url
}

func srcsetDescriptorScore(rawDescriptor string) float64 {
	descriptor := strings.TrimSpace(rawDescriptor)
	if strings.HasSuffix(descriptor, "w") {
		width, err := strconv.ParseFloat(strings.TrimSuffix(descriptor, "w"), 64)
		if err == nil {
			return width
		}
		return 1.0
	}
	if strings.HasSuffix(descriptor, "x") {
		density, err := strconv.ParseFloat(strings.TrimSuffix(descriptor, "x"), 64)
		if err == nil {
			return density * 1000
		}
	}
	return 1.0
}

func discoverWebManifestIconRefs(ctx context.Context, client *http.Client, manifestURL string, order int) ([]webIconRef, []string) {
	payload, finalURL, err := fetchWebResource(ctx, client, manifestURL, maxWebIconManifestBytes, "application/manifest+json,application/json,*/*;q=0.6")
	if err != nil {
		return nil, []string{fmt.Sprintf("manifest %s: %v", manifestURL, err)}
	}
	var manifest struct {
		Icons []struct {
			Src     string `json:"src"`
			Sizes   string `json:"sizes"`
			Type    string `json:"type"`
			Purpose string `json:"purpose"`
		} `json:"icons"`
	}
	if err := json.Unmarshal(payload, &manifest); err != nil {
		return nil, []string{fmt.Sprintf("manifest %s: parse failed: %v", manifestURL, err)}
	}
	refs := make([]webIconRef, 0, len(manifest.Icons))
	for index, icon := range manifest.Icons {
		resolved, ok := resolveWebIconURL(finalURL, icon.Src)
		if !ok {
			continue
		}
		refs = append(refs, webIconRef{URL: resolved, Label: "Manifest 图标", Source: "manifest", MediaType: strings.TrimSpace(icon.Type), Sizes: strings.TrimSpace(icon.Sizes), Priority: priorityManifest, Order: order + index})
	}
	return refs, nil
}

func conventionalWebIconRefs(pageURL *url.URL, order int) []webIconRef {
	paths := []struct {
		path     string
		label    string
		priority int
	}{
		{path: "/favicon.ico", label: "约定 Favicon", priority: priorityRoot},
		{path: "/favicon.png", label: "约定 PNG 图标", priority: priorityRootPNG},
		{path: "/apple-touch-icon.png", label: "约定 Apple 图标", priority: priorityApple},
		{path: "/apple-touch-icon-precomposed.png", label: "约定 Apple 图标", priority: priorityApple},
	}
	refs := make([]webIconRef, 0, len(paths))
	for index, item := range paths {
		base := *pageURL
		base.Path = item.path
		base.RawQuery = ""
		base.Fragment = ""
		refs = append(refs, webIconRef{URL: base.String(), Label: item.label, Source: "conventional", Priority: item.priority, Order: order + index})
	}
	return refs
}

func normalizeWebIconRefs(refs []webIconRef) []webIconRef {
	byURL := map[string]webIconRef{}
	for _, ref := range refs {
		ref.URL = strings.TrimSpace(ref.URL)
		if ref.URL == "" {
			continue
		}
		key := normalizedWebIconRefKey(ref.URL)
		if key == "" {
			continue
		}
		if current, exists := byURL[key]; !exists || ref.Priority < current.Priority {
			byURL[key] = ref
		}
	}
	next := make([]webIconRef, 0, len(byURL))
	for _, ref := range byURL {
		next = append(next, ref)
	}
	sort.SliceStable(next, func(i, j int) bool {
		if next[i].Priority != next[j].Priority {
			return next[i].Priority < next[j].Priority
		}
		if a, b := webIconQuality(next[i]), webIconQuality(next[j]); a != b {
			return a > b
		}
		return next[i].Order < next[j].Order
	})
	if len(next) > maxWebIconFetchRefs {
		next = next[:maxWebIconFetchRefs]
	}
	return next
}

func normalizedWebIconRefKey(rawURL string) string {
	if strings.HasPrefix(strings.ToLower(rawURL), "data:image/") {
		return rawURL
	}
	parsed, err := url.Parse(rawURL)
	if err != nil || parsed == nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return ""
	}
	parsed.Fragment = ""
	return parsed.String()
}

func fetchWebIconCandidate(ctx context.Context, client *http.Client, ref webIconRef) (webIconCandidate, string, error) {
	payload, contentType, finalURL, err := fetchWebIconPayload(ctx, client, ref.URL)
	if err != nil {
		return webIconCandidate{}, "", err
	}
	ext, mediaType, err := resolveWebIconImageType(ref, contentType, finalURL, payload)
	if err != nil {
		return webIconCandidate{}, "", err
	}
	if int64(len(payload)) > maxIconAssetBytes {
		return webIconCandidate{}, "", fmt.Errorf("web icon is too large: max %d bytes", maxIconAssetBytes)
	}
	if err := validateAssetImageContent(payload, ext); err != nil {
		return webIconCandidate{}, "", err
	}
	width, height := webIconDimensions(payload, ext)
	payloadHash := sha1.Sum(payload)
	idHash := sha1.Sum([]byte(finalURL + ":" + hex.EncodeToString(payloadHash[:])))
	dataURL := "data:" + mediaType + ";base64," + base64.StdEncoding.EncodeToString(payload)
	return webIconCandidate{
		Automatic: ref.Priority <= priorityLogo,
		ID:        "web-icon:" + hex.EncodeToString(idHash[:])[:16],
		Label:     webIconCandidateLabel(ref, width, height),
		Source:    ref.Source,
		URL:       publicWebIconURL(finalURL),
		MediaType: mediaType,
		Sizes:     strings.TrimSpace(ref.Sizes),
		Width:     width,
		Height:    height,
		DataURL:   dataURL,
	}, hex.EncodeToString(payloadHash[:]), nil
}

// Websites also use percent-encoded SVG favicons. Keep the local import format
// unchanged; fetchWebIconCandidate validates the decoded image before it is used.
func inlineWebIcon(raw string) ([]byte, string, string, error) {
	const label = "inline:data-url"
	header, payload, ok := strings.Cut(raw, ",")
	if !ok {
		return nil, "", label, errors.New("invalid icon data URL")
	}
	if strings.HasSuffix(strings.ToLower(header), ";base64") {
		source, err := dataURLAssetImportSource(raw)
		if err != nil {
			return nil, "", label, err
		}
		return source.Bytes, webIconMediaTypeFromExt(source.Ext), label, nil
	}
	kind, _, _ := strings.Cut(header, ";")
	if !strings.EqualFold(kind, "data:image/svg+xml") {
		return nil, "", label, errors.New("expected inline SVG image")
	}
	decoded, err := url.PathUnescape(payload)
	if err != nil {
		return nil, "", label, err
	}
	if len(decoded) > maxInlineSVGIconBytes {
		return nil, "", label, errors.New("inline SVG image too large")
	}
	return []byte(decoded), "image/svg+xml", label, nil
}

func fetchWebIconPayload(ctx context.Context, client *http.Client, rawURL string) ([]byte, string, string, error) {
	if err := ctx.Err(); err != nil {
		return nil, "", "", err
	}
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(rawURL)), "data:image/") {
		return inlineWebIcon(rawURL)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, "", "", err
	}
	req.Header.Set("User-Agent", webIconUserAgent)
	req.Header.Set("Accept", "image/avif,image/webp,image/svg+xml,image/png,image/jpeg,image/gif,image/x-icon,*/*;q=0.6")
	resp, err := client.Do(req)
	if err != nil {
		return nil, "", "", err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, "", "", fmt.Errorf("unexpected HTTP status %d", resp.StatusCode)
	}
	if resp.ContentLength > maxIconAssetBytes {
		return nil, "", "", fmt.Errorf("web icon is too large: max %d bytes", maxIconAssetBytes)
	}
	payload, err := readLimited(resp.Body, maxIconAssetBytes)
	if err != nil {
		return nil, "", "", err
	}
	return payload, resp.Header.Get("Content-Type"), resp.Request.URL.String(), nil
}

func resolveWebIconImageType(ref webIconRef, contentType string, finalURL string, payload []byte) (string, string, error) {
	if ext, mediaType := sniffWebIconImageType(payload); ext != "" {
		return ext, mediaType, nil
	}
	if ext, mediaType := webIconMediaTypeExt(ref.MediaType); ext != "" {
		return ext, mediaType, nil
	}
	if ext, mediaType := webIconMediaTypeExt(contentType); ext != "" {
		return ext, mediaType, nil
	}
	if ext := strings.ToLower(filepath.Ext(pathFromURL(finalURL))); isSupportedImageExt(ext) {
		return normalizeImageExt(ext), webIconMediaTypeFromExt(ext), nil
	}
	return "", "", errors.New("web icon content type is not supported")
}

func webIconMediaTypeExt(value string) (string, string) {
	mediaType := strings.ToLower(strings.TrimSpace(value))
	if mediaType == "" {
		return "", ""
	}
	if parsed, _, err := mime.ParseMediaType(mediaType); err == nil {
		mediaType = parsed
	}
	switch mediaType {
	case "image/png":
		return ".png", "image/png"
	case "image/jpeg", "image/jpg":
		return ".jpg", "image/jpeg"
	case "image/webp":
		return ".webp", "image/webp"
	case "image/gif":
		return ".gif", "image/gif"
	case "image/x-icon", "image/vnd.microsoft.icon", "image/ico":
		return ".ico", "image/x-icon"
	case "image/svg+xml":
		return ".svg", "image/svg+xml"
	default:
		return "", ""
	}
}

func webIconMediaTypeFromExt(ext string) string {
	switch normalizeImageExt(ext) {
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".webp":
		return "image/webp"
	case ".gif":
		return "image/gif"
	case ".ico":
		return "image/x-icon"
	case ".svg":
		return "image/svg+xml"
	default:
		return "application/octet-stream"
	}
}

func normalizeImageExt(ext string) string {
	ext = strings.ToLower(strings.TrimSpace(ext))
	if ext == ".jpeg" {
		return ".jpg"
	}
	return ext
}

func sniffWebIconImageType(payload []byte) (string, string) {
	trimmed := bytes.TrimSpace(payload)
	lowerTrimmed := bytes.ToLower(trimmed)
	switch {
	case bytes.HasPrefix(payload, []byte("\x89PNG\r\n\x1a\n")):
		return ".png", "image/png"
	case bytes.HasPrefix(payload, []byte("\xff\xd8\xff")):
		return ".jpg", "image/jpeg"
	case bytes.HasPrefix(payload, []byte("GIF87a")) || bytes.HasPrefix(payload, []byte("GIF89a")):
		return ".gif", "image/gif"
	case len(payload) >= 12 && string(payload[:4]) == "RIFF" && string(payload[8:12]) == "WEBP":
		return ".webp", "image/webp"
	case len(payload) >= 4 && payload[0] == 0 && payload[1] == 0 && payload[2] == 1 && payload[3] == 0:
		return ".ico", "image/x-icon"
	case bytes.HasPrefix(lowerTrimmed, []byte("<svg")) || bytes.Contains(lowerTrimmed[:minInt(len(lowerTrimmed), 256)], []byte("<svg")):
		return ".svg", "image/svg+xml"
	default:
		return "", ""
	}
}

func webIconDimensions(payload []byte, ext string) (int, int) {
	switch normalizeImageExt(ext) {
	case ".png", ".jpg", ".gif":
		config, _, err := image.DecodeConfig(bytes.NewReader(payload))
		if err == nil {
			return config.Width, config.Height
		}
	case ".ico":
		return icoLargestDimensions(payload)
	case ".svg":
		return svgDimensions(payload)
	case ".webp":
		return webpDimensions(payload)
	}
	return 0, 0
}

func icoLargestDimensions(payload []byte) (int, int) {
	if len(payload) < 22 {
		return 0, 0
	}
	count := int(payload[4]) | int(payload[5])<<8
	if count <= 0 || len(payload) < 6+count*16 {
		return 0, 0
	}
	bestWidth, bestHeight := 0, 0
	for index := 0; index < count; index++ {
		entry := 6 + index*16
		width := int(payload[entry])
		height := int(payload[entry+1])
		if width == 0 {
			width = 256
		}
		if height == 0 {
			height = 256
		}
		if width*height > bestWidth*bestHeight {
			bestWidth, bestHeight = width, height
		}
	}
	return bestWidth, bestHeight
}

func svgDimensions(payload []byte) (int, int) {
	decoder := xml.NewDecoder(bytes.NewReader(payload))
	for {
		token, err := decoder.Token()
		if err != nil {
			return 0, 0
		}
		start, ok := token.(xml.StartElement)
		if !ok {
			continue
		}
		if strings.ToLower(start.Name.Local) != "svg" {
			return 0, 0
		}
		attrs := map[string]string{}
		for _, attr := range start.Attr {
			attrs[strings.ToLower(attr.Name.Local)] = attr.Value
		}
		width := parseSVGLength(attrs["width"])
		height := parseSVGLength(attrs["height"])
		if width > 0 && height > 0 {
			return width, height
		}
		return parseSVGViewBox(attrs["viewbox"])
	}
}

func parseSVGLength(value string) int {
	value = strings.TrimSpace(value)
	value = strings.TrimSuffix(value, "px")
	parsed, err := strconv.ParseFloat(value, 64)
	if err != nil || parsed <= 0 {
		return 0
	}
	return int(parsed + 0.5)
}

func parseSVGViewBox(value string) (int, int) {
	parts := strings.Fields(strings.ReplaceAll(strings.TrimSpace(value), ",", " "))
	if len(parts) != 4 {
		return 0, 0
	}
	width, widthErr := strconv.ParseFloat(parts[2], 64)
	height, heightErr := strconv.ParseFloat(parts[3], 64)
	if widthErr != nil || heightErr != nil || width <= 0 || height <= 0 {
		return 0, 0
	}
	return int(width + 0.5), int(height + 0.5)
}

func webpDimensions(payload []byte) (int, int) {
	if len(payload) >= 30 && string(payload[:4]) == "RIFF" && string(payload[8:12]) == "WEBP" && string(payload[12:16]) == "VP8X" {
		width := 1 + int(payload[24]) + int(payload[25])<<8 + int(payload[26])<<16
		height := 1 + int(payload[27]) + int(payload[28])<<8 + int(payload[29])<<16
		return width, height
	}
	return 0, 0
}

func webIconCandidateLabel(ref webIconRef, width int, height int) string {
	sizeText := strings.TrimSpace(ref.Sizes)
	if sizeText == "" && width > 0 && height > 0 {
		sizeText = fmt.Sprintf("%dx%d", width, height)
	}
	if sizeText == "" {
		return ref.Label
	}
	return fmt.Sprintf("%s %s", ref.Label, sizeText)
}

func publicWebIconURL(rawURL string) string {
	if strings.HasPrefix(strings.ToLower(rawURL), "data:") {
		return "inline:data-url"
	}
	return rawURL
}

func pathFromURL(rawURL string) string {
	parsed, err := url.Parse(rawURL)
	if err != nil || parsed == nil {
		return rawURL
	}
	return parsed.Path
}

func resolveWebIconURL(baseURL *url.URL, value string) (string, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", false
	}
	if strings.HasPrefix(strings.ToLower(value), "data:image/") {
		return value, true
	}
	parsed, err := url.Parse(value)
	if err != nil {
		return "", false
	}
	resolved := baseURL.ResolveReference(parsed)
	if resolved == nil || resolved.User != nil || (resolved.Scheme != "http" && resolved.Scheme != "https") || resolved.Host == "" {
		return "", false
	}
	return resolved.String(), true
}

func relTokens(rel string) map[string]bool {
	tokens := map[string]bool{}
	for _, token := range strings.Fields(strings.ToLower(rel)) {
		tokens[token] = true
	}
	return tokens
}

func hasRelToken(tokens map[string]bool, token string) bool {
	return tokens[strings.ToLower(token)]
}

func maxDeclaredIconSize(sizes string) int {
	maxSize := 0
	for _, field := range strings.Fields(strings.ToLower(sizes)) {
		left, right, ok := strings.Cut(field, "x")
		if !ok {
			continue
		}
		width, widthErr := strconv.Atoi(left)
		height, heightErr := strconv.Atoi(right)
		if widthErr != nil || heightErr != nil || width <= 0 || height <= 0 {
			continue
		}
		if width > maxSize {
			maxSize = width
		}
		if height > maxSize {
			maxSize = height
		}
	}
	return maxSize
}

func limitStrings(values []string, max int) []string {
	if len(values) <= max {
		return values
	}
	return values[:max]
}

func minInt(a int, b int) int {
	if a < b {
		return a
	}
	return b
}
