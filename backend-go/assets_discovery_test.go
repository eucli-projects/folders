package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestImportAssetCopiesImagesAndRejectsInvalidContent(t *testing.T) {
	svc := readyService(t)
	sourcePath := filepath.Join(t.TempDir(), "icon.png")
	if err := os.WriteFile(sourcePath, mustTinyPNG(t), 0o644); err != nil {
		t.Fatal(err)
	}
	asset, err := svc.importAsset("icon", sourcePath, "")
	if err != nil {
		t.Fatal(err)
	}
	if asset.Kind != "icon" || !strings.HasPrefix(asset.ID, iconAssetsDir+"/") {
		t.Fatalf("unexpected asset: %#v", asset)
	}
	targetPath, err := svc.assetPath(asset.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(targetPath); err != nil {
		t.Fatalf("expected imported asset file: %v", err)
	}
	badPath := filepath.Join(t.TempDir(), "bad.png")
	if err := os.WriteFile(badPath, []byte("not a png"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.importAsset("icon", badPath, ""); err == nil {
		t.Fatal("expected invalid image content to fail")
	}
	wallpaper, err := svc.importAsset("wallpaper", sourcePath, "")
	if err != nil {
		t.Fatal(err)
	}
	if wallpaper.Kind != "wallpaper" || !strings.HasPrefix(wallpaper.ID, wallpaperAssetsDir+"/") {
		t.Fatalf("unexpected wallpaper asset: %#v", wallpaper)
	}
}

func TestImportAssetAcceptsDataURLAsFirstClassSource(t *testing.T) {
	svc := readyService(t)
	payload := mustTinyPNG(t)
	dataURL := "data:image/png;base64," + base64.StdEncoding.EncodeToString(payload)

	asset, err := svc.importAsset("icon", "", dataURL)
	if err != nil {
		t.Fatal(err)
	}
	if asset.Kind != "icon" || !strings.HasPrefix(asset.ID, iconAssetsDir+"/") || !strings.HasSuffix(asset.ID, ".png") {
		t.Fatalf("unexpected data URL asset: %#v", asset)
	}
	targetPath, err := svc.assetPath(asset.ID)
	if err != nil {
		t.Fatal(err)
	}
	stored, err := os.ReadFile(targetPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(stored) != string(payload) {
		t.Fatal("expected stored asset to match decoded data URL payload")
	}
	if _, err := svc.importAsset("icon", "", "data:text/plain;base64,Zm9v"); err == nil {
		t.Fatal("expected non-image data URL to fail")
	}
	if _, err := svc.importAsset("icon", targetPath, dataURL); err == nil {
		t.Fatal("expected mixed asset sources to fail")
	}
}

func TestWebIconDiscoveryReturnsMultipleLocalizableCandidates(t *testing.T) {
	png := mustTinyPNG(t)
	svg := []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="64" height="64"><rect width="64" height="64" fill="#8FA99B"/></svg>`)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			fmt.Fprintf(w, `<html><head><link rel="icon" sizes="16x16" href="/favicon.png"><link rel="apple-touch-icon" sizes="180x180" href="/apple.png"><link rel="manifest" href="/manifest.json"></head></html>`)
		case "/favicon.png", "/apple.png", "/manifest-icon.png", "/favicon.ico":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(png)
		case "/manifest-vector.svg":
			w.Header().Set("Content-Type", "image/svg+xml")
			_, _ = w.Write(svg)
		case "/manifest.json":
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprintf(w, `{"icons":[{"src":"/manifest-icon.png","sizes":"512x512","type":"image/png"},{"src":"/manifest-vector.svg","sizes":"64x64","type":"image/svg+xml"}]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	result, err := discoverWebIcons(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Candidates) != 2 {
		t.Fatalf("expected two distinct icon candidates after duplicate payload dedupe, got %#v", result.Candidates)
	}
	mediaTypes := map[string]bool{}
	for _, candidate := range result.Candidates {
		if candidate.DataURL == "" || !strings.HasPrefix(candidate.DataURL, "data:image/") {
			t.Fatalf("expected localizable data URL candidate, got %#v", candidate)
		}
		if candidate.URL == "" || candidate.Source == "" {
			t.Fatalf("expected candidate provenance, got %#v", candidate)
		}
		mediaTypes[candidate.MediaType] = true
	}
	if !mediaTypes["image/png"] || !mediaTypes["image/svg+xml"] {
		t.Fatalf("expected png and svg candidates, got %#v", result.Candidates)
	}
}

func TestWebIconDiscoveryReportsCandidatesAsTheyAreFetched(t *testing.T) {
	png := mustTinyPNG(t)
	svg := []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="64" height="64"><rect width="64" height="64" fill="#8FA99B"/></svg>`)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			fmt.Fprintf(w, `<html><head><link rel="icon" sizes="16x16" href="/favicon.png"><link rel="apple-touch-icon" sizes="180x180" href="/apple.svg"></head></html>`)
		case "/favicon.png", "/favicon.ico":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(png)
		case "/apple.svg":
			w.Header().Set("Content-Type", "image/svg+xml")
			_, _ = w.Write(svg)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	progressCandidates := []webIconCandidate{}
	result, err := discoverWebIconsWithProgress(context.Background(), server.URL, func(candidate webIconCandidate) (webIconCandidate, error) {
		if candidate.DataURL == "" {
			t.Fatal("expected progress candidate to be immediately localizable")
		}
		progressCandidates = append(progressCandidates, candidate)
		return candidate, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(progressCandidates) != len(result.Candidates) {
		t.Fatalf("expected every final candidate to be reported as progress, progress=%d final=%d", len(progressCandidates), len(result.Candidates))
	}
	for index, candidate := range result.Candidates {
		if progressCandidates[index].ID != candidate.ID {
			t.Fatalf("progress candidate order should match final result, progress=%#v final=%#v", progressCandidates, result.Candidates)
		}
	}
}

func TestWebIconDiscoveryReturnsImportantLogoAndAvatarCandidates(t *testing.T) {
	png := mustTinyPNG(t)
	logoSVG := []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="96" height="96"><circle cx="48" cy="48" r="44" fill="#0EA5E9"/></svg>`)
	inlineSVG := []byte(`<svg class="brand-logo" xmlns="http://www.w3.org/2000/svg" width="80" height="80"><rect width="80" height="80" fill="#7C3AED"/></svg>`)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			fmt.Fprintf(w, `<html><body><header><img class="site-logo" alt="Example Logo" src="/brand-logo.svg">%s</header><main><img class="channel-avatar" alt="Creator Avatar" srcset="/avatar-small.png 64w, /avatar-large.png 128w"></main></body></html>`, inlineSVG)
		case "/favicon.ico":
			w.Header().Set("Content-Type", "image/svg+xml")
			_, _ = w.Write([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="32" height="32"><circle r="10"/></svg>`))
		case "/brand-logo.svg":
			w.Header().Set("Content-Type", "image/svg+xml")
			_, _ = w.Write(logoSVG)
		case "/avatar-small.png", "/avatar-large.png":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(png)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	result, err := discoverWebIcons(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Candidates) == 0 || result.Candidates[0].Source != "conventional" {
		t.Fatal("root favicon must precede logos and avatars")
	}
	sources := map[string]bool{}
	for _, candidate := range result.Candidates {
		if candidate.DataURL == "" || !strings.HasPrefix(candidate.DataURL, "data:image/") {
			t.Fatalf("expected localizable important candidate, got %#v", candidate)
		}
		sources[candidate.Source] = true
	}
	for _, source := range []string{"inline-svg", "brand-logo", "avatar"} {
		if !sources[source] {
			t.Fatalf("expected %s candidate, got %#v", source, result.Candidates)
		}
	}
}

func TestSelectedWebIconCandidateCanBeImportedAsLocalAsset(t *testing.T) {
	svc := readyService(t)
	png := mustTinyPNG(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/":
			w.Header().Set("Content-Type", "text/html")
			fmt.Fprintf(w, `<link rel="icon" sizes="16x16" href="/favicon.png">`)
		case "/favicon.png", "/favicon.ico":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(png)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	result, err := discoverWebIcons(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	asset, err := svc.importAsset("icon", "", result.Candidates[0].DataURL)
	if err != nil {
		t.Fatal(err)
	}
	if asset.Kind != "icon" || !strings.HasPrefix(asset.ID, iconAssetsDir+"/") {
		t.Fatalf("unexpected web icon asset: %#v", asset)
	}
	stored, err := os.ReadFile(filepath.Join(svc.dataDir, assetsDir, filepath.FromSlash(asset.ID)))
	if err != nil {
		t.Fatal(err)
	}
	if string(stored) != string(png) {
		t.Fatal("expected selected web icon bytes to be stored locally")
	}
}

func TestWebIconDiscoveryProgressReturnsStoredAssets(t *testing.T) {
	svc := readyService(t)
	png := mustTinyPNG(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/":
			w.Header().Set("Content-Type", "text/html")
			fmt.Fprintf(w, `<link rel="icon" sizes="16x16" href="/favicon.png">`)
		case "/favicon.png", "/favicon.ico":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(png)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	progressCandidates := []webIconCandidate{}
	result, err := discoverWebIconsWithProgress(context.Background(), server.URL, func(candidate webIconCandidate) (webIconCandidate, error) {
		asset, err := svc.importWebIconCandidate(candidate)
		if err != nil {
			return webIconCandidate{}, err
		}
		candidate.AssetID = asset.ID
		candidate.DataURL = ""
		stored, err := os.ReadFile(filepath.Join(svc.dataDir, assetsDir, filepath.FromSlash(candidate.AssetID)))
		if err != nil {
			return webIconCandidate{}, err
		}
		if string(stored) != string(png) {
			return webIconCandidate{}, fmt.Errorf("progress asset bytes were not stored before reporting")
		}
		progressCandidates = append(progressCandidates, candidate)
		return candidate, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(progressCandidates) == 0 {
		t.Fatal("expected at least one stored progress candidate")
	}
	if result.Candidates[0].AssetID == "" || result.Candidates[0].DataURL != "" {
		t.Fatalf("expected final web icon candidate to reference stored asset only, got %#v", result.Candidates[0])
	}
}

func TestWebIconDiscoveryStreamsFastCandidatesWhileSlowCandidateBlocks(t *testing.T) {
	tabSVG := []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="32" height="32"><rect width="32" height="32" fill="#237e55"/></svg>`)
	slowSVG := []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="64" height="64"><circle cx="32" cy="32" r="28" fill="#0ea5e9"/></svg>`)
	avatarSVG := []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="64" height="64"><polygon points="32,4 60,60 4,60" fill="#d66b27"/></svg>`)
	slowGate := make(chan struct{})
	var releaseSlow sync.Once
	unlockSlow := func() { releaseSlow.Do(func() { close(slowGate) }) }
	t.Cleanup(unlockSlow)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			fmt.Fprintf(w, `<html><head><link rel="icon" href="/tab.svg"></head><body><img class="site-logo" src="/slow-logo.svg"><img class="channel-avatar" src="/fast-avatar.svg"></body></html>`)
		case "/tab.svg":
			w.Header().Set("Content-Type", "image/svg+xml")
			_, _ = w.Write(tabSVG)
		case "/fast-avatar.svg":
			w.Header().Set("Content-Type", "image/svg+xml")
			_, _ = w.Write(avatarSVG)
		case "/slow-logo.svg":
			select {
			case <-slowGate:
			case <-r.Context().Done():
				return
			}
			w.Header().Set("Content-Type", "image/svg+xml")
			_, _ = w.Write(slowSVG)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	progressCandidates := []webIconCandidate{}
	avatarArrivedWhileSlowBlocked := false
	result, err := discoverWebIconsWithProgress(context.Background(), server.URL, func(candidate webIconCandidate) (webIconCandidate, error) {
		progressCandidates = append(progressCandidates, candidate)
		if candidate.Source == "avatar" {
			avatarArrivedWhileSlowBlocked = true
			unlockSlow()
		}
		return candidate, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if !avatarArrivedWhileSlowBlocked {
		t.Fatal("expected fast avatar candidate to stream while slower logo candidate was blocked")
	}
	if len(result.Candidates) != 3 {
		t.Fatalf("expected 3 candidates, got %#v", result.Candidates)
	}
	if result.Candidates[0].Source != "html" {
		t.Fatalf("expected tab icon first, got %#v", result.Candidates)
	}
	if len(progressCandidates) != len(result.Candidates) {
		t.Fatalf("progress count %d != final count %d", len(progressCandidates), len(result.Candidates))
	}
	for i, candidate := range result.Candidates {
		if progressCandidates[i].ID != candidate.ID {
			t.Fatalf("progress order mismatch at %d: %#v vs %#v", i, progressCandidates, result.Candidates)
		}
	}
}

func TestDispatchWebIconDiscoveryCancelsDuringDelayWithoutHTTPRequest(t *testing.T) {
	svc := readyService(t)
	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		http.NotFound(w, r)
	}))
	defer server.Close()

	params, err := json.Marshal(webIconDiscoveryPayload{URL: server.URL, DelayMS: 500})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
	defer cancel()
	_, err = svc.dispatch(ctx, "collections.web-icons.discover", params, nil)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected context deadline exceeded during delay, got %v", err)
	}
	if hits.Load() != 0 {
		t.Fatalf("expected 0 HTTP requests when canceled during delay, got %d", hits.Load())
	}
}

func TestDispatchAssetImportRunsWithoutHoldingServiceLock(t *testing.T) {
	svc := readyService(t)
	dataURL := "data:image/png;base64," + base64.StdEncoding.EncodeToString(mustTinyPNG(t))
	params, err := json.Marshal(map[string]string{
		"kind":    "icon",
		"dataUrl": dataURL,
	})
	if err != nil {
		t.Fatal(err)
	}

	svc.mu.Lock()
	done := make(chan error, 1)
	go func() {
		_, callErr := svc.dispatch(context.Background(), "collections.assets.import", params, nil)
		done <- callErr
	}()

	select {
	case callErr := <-done:
		svc.mu.Unlock()
		if callErr != nil {
			t.Fatalf("expected asset import to succeed without service lock: %v", callErr)
		}
	case <-time.After(2 * time.Second):
		svc.mu.Unlock()
		t.Fatal("collections.assets.import blocked waiting for svc.mu")
	}
}

func TestWallpaperImportHasNoFileSizeLimit(t *testing.T) {
	svc := readyService(t)
	largeImage := append(mustTinyPNG(t), make([]byte, maxIconAssetBytes+1)...)
	sourcePath := filepath.Join(t.TempDir(), "large-wallpaper.png")
	if err := os.WriteFile(sourcePath, largeImage, 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := svc.importAsset("icon", sourcePath, ""); err == nil {
		t.Fatal("expected oversized icon asset to fail")
	}
	wallpaper, err := svc.importAsset("wallpaper", sourcePath, "")
	if err != nil {
		t.Fatal(err)
	}
	if wallpaper.Kind != "wallpaper" || !strings.HasPrefix(wallpaper.ID, wallpaperAssetsDir+"/") {
		t.Fatalf("unexpected wallpaper asset: %#v", wallpaper)
	}
}
