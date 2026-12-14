package main

import (
	"bytes"
	"crypto/sha1"
	"encoding/binary"
	"encoding/hex"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func makeSolidPNG(t *testing.T, width int, height int, c color.NRGBA) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			img.SetNRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func makeSolidJPEG(t *testing.T, width int, height int, c color.RGBA) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			img.SetRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 92}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

type decodedBundleEntry struct {
	assetID string
	mime    string
	data    []byte
}

func decodeTestBundle(t *testing.T, raw []byte) []decodedBundleEntry {
	t.Helper()
	if len(raw) < 8 || string(raw[:4]) != iconBundleMagic {
		t.Fatalf("unexpected bundle header: %q (len=%d)", raw[:min(4, len(raw))], len(raw))
	}
	count := int(binary.LittleEndian.Uint32(raw[4:8]))
	offset := 8
	entries := make([]decodedBundleEntry, 0, count)
	for i := 0; i < count; i++ {
		idLen := int(binary.LittleEndian.Uint16(raw[offset : offset+2]))
		offset += 2
		assetID := string(raw[offset : offset+idLen])
		offset += idLen
		mimeLen := int(binary.LittleEndian.Uint16(raw[offset : offset+2]))
		offset += 2
		mime := string(raw[offset : offset+mimeLen])
		offset += mimeLen
		dataLen := int(binary.LittleEndian.Uint32(raw[offset : offset+4]))
		offset += 4
		data := append([]byte(nil), raw[offset:offset+dataLen]...)
		offset += dataLen
		entries = append(entries, decodedBundleEntry{assetID: assetID, mime: mime, data: data})
	}
	if offset != len(raw) {
		t.Fatalf("trailing bundle bytes: parsed=%d total=%d", offset, len(raw))
	}
	return entries
}

func TestImportAssetDownscalesOversizedIconsAndPreservesWallpapers(t *testing.T) {
	svc := readyService(t)
	tempDir := t.TempDir()

	largePNG := makeSolidPNG(t, 640, 320, color.NRGBA{R: 40, G: 120, B: 220, A: 180})
	largePNGPath := filepath.Join(tempDir, "large.png")
	if err := os.WriteFile(largePNGPath, largePNG, 0o644); err != nil {
		t.Fatal(err)
	}
	iconAsset, err := svc.importAsset("icon", largePNGPath, "")
	if err != nil {
		t.Fatal(err)
	}
	iconPath, err := svc.assetPath(iconAsset.ID)
	if err != nil {
		t.Fatal(err)
	}
	storedIcon, err := os.ReadFile(iconPath)
	if err != nil {
		t.Fatal(err)
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(storedIcon))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Width != iconThumbMaxEdge || cfg.Height != 128 {
		t.Fatalf("expected downscaled icon 256x128, got %dx%d", cfg.Width, cfg.Height)
	}

	largeJPG := makeSolidJPEG(t, 800, 400, color.RGBA{R: 200, G: 80, B: 60, A: 255})
	largeJPGPath := filepath.Join(tempDir, "large.jpeg")
	if err := os.WriteFile(largeJPGPath, largeJPG, 0o644); err != nil {
		t.Fatal(err)
	}
	jpgAsset, err := svc.importAsset("icon", largeJPGPath, "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(jpgAsset.ID, ".jpg") {
		t.Fatalf("expected normalized .jpg icon asset, got %s", jpgAsset.ID)
	}
	jpgPath, err := svc.assetPath(jpgAsset.ID)
	if err != nil {
		t.Fatal(err)
	}
	storedJPG, err := os.ReadFile(jpgPath)
	if err != nil {
		t.Fatal(err)
	}
	jpgCfg, _, err := image.DecodeConfig(bytes.NewReader(storedJPG))
	if err != nil {
		t.Fatal(err)
	}
	if jpgCfg.Width != iconThumbMaxEdge || jpgCfg.Height != 128 {
		t.Fatalf("expected downscaled jpeg icon 256x128, got %dx%d", jpgCfg.Width, jpgCfg.Height)
	}

	wallpaperAsset, err := svc.importAsset("wallpaper", largePNGPath, "")
	if err != nil {
		t.Fatal(err)
	}
	wallpaperPath, err := svc.assetPath(wallpaperAsset.ID)
	if err != nil {
		t.Fatal(err)
	}
	storedWallpaper, err := os.ReadFile(wallpaperPath)
	if err != nil {
		t.Fatal(err)
	}
	wpCfg, _, err := image.DecodeConfig(bytes.NewReader(storedWallpaper))
	if err != nil {
		t.Fatal(err)
	}
	if wpCfg.Width != 640 || wpCfg.Height != 320 {
		t.Fatalf("expected wallpaper to keep full dimensions 640x320, got %dx%d", wpCfg.Width, wpCfg.Height)
	}
}

func TestServeAssetBundlePacksBinaryIconsAndCachesLegacyThumbs(t *testing.T) {
	svc := readyService(t)
	iconDir := filepath.Join(svc.dataDir, assetsDir, iconAssetsDir)
	if err := os.MkdirAll(iconDir, 0o755); err != nil {
		t.Fatal(err)
	}

	// Simulate a pre-existing legacy oversized icon already on disk before this change.
	legacyPNG := makeSolidPNG(t, 512, 512, color.NRGBA{R: 12, G: 180, B: 90, A: 255})
	legacySum := sha1.Sum(legacyPNG)
	legacyName := hex.EncodeToString(legacySum[:]) + ".png"
	legacyID := iconAssetsDir + "/" + legacyName
	if err := os.WriteFile(filepath.Join(iconDir, legacyName), legacyPNG, 0o644); err != nil {
		t.Fatal(err)
	}

	svgBytes := []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="32" height="32"><rect width="32" height="32" fill="#336699"/></svg>`)
	svgSum := sha1.Sum(svgBytes)
	svgName := hex.EncodeToString(svgSum[:]) + ".svg"
	svgID := iconAssetsDir + "/" + svgName
	if err := os.WriteFile(filepath.Join(iconDir, svgName), svgBytes, 0o644); err != nil {
		t.Fatal(err)
	}

	// Verify CORS preflight allows local origins and ignores remote origins.
	preflightAllowed := httptest.NewRequest(http.MethodOptions, "/assets/bundle", nil)
	preflightAllowed.Header.Set("Origin", "http://tauri.localhost")
	preflightRec := httptest.NewRecorder()
	svc.handleAssetBundlePreflight(preflightRec, preflightAllowed)
	if preflightRec.Code != http.StatusNoContent {
		t.Fatalf("expected 204 preflight, got %d", preflightRec.Code)
	}
	if got := preflightRec.Header().Get("Access-Control-Allow-Origin"); got != "http://tauri.localhost" {
		t.Fatalf("expected local CORS origin echoed, got %q", got)
	}

	preflightDenied := httptest.NewRequest(http.MethodOptions, "/assets/bundle", nil)
	preflightDenied.Header.Set("Origin", "https://evil.example")
	preflightDeniedRec := httptest.NewRecorder()
	svc.handleAssetBundlePreflight(preflightDeniedRec, preflightDenied)
	if got := preflightDeniedRec.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("expected remote origin to be rejected, got %q", got)
	}

	body := `{"assetIds":["` + legacyID + `","` + svgID + `","` + legacyID + `","icons/missing00000000000000000000000000000000.png","wallpapers/0123456789abcdef0123456789abcdef01234567.png"]}`
	req := httptest.NewRequest(http.MethodPost, "/assets/bundle", strings.NewReader(body))
	req.Header.Set("Origin", "http://127.0.0.1:20019")
	rec := httptest.NewRecorder()
	svc.serveAssetBundle(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 bundle response, got %d: %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "http://127.0.0.1:20019" {
		t.Fatalf("expected local CORS origin header, got %q", got)
	}
	entries := decodeTestBundle(t, rec.Body.Bytes())
	if len(entries) != 2 {
		t.Fatalf("expected 2 deduplicated icon entries, got %d", len(entries))
	}
	if entries[0].assetID != legacyID || entries[0].mime != "image/png" {
		t.Fatalf("unexpected first bundle entry: %s (%s)", entries[0].assetID, entries[0].mime)
	}
	legacyCfg, _, err := image.DecodeConfig(bytes.NewReader(entries[0].data))
	if err != nil {
		t.Fatal(err)
	}
	if legacyCfg.Width != iconThumbMaxEdge || legacyCfg.Height != iconThumbMaxEdge {
		t.Fatalf("expected legacy oversized icon bundled as 256x256, got %dx%d", legacyCfg.Width, legacyCfg.Height)
	}
	if entries[1].assetID != svgID || entries[1].mime != "image/svg+xml" || string(entries[1].data) != string(svgBytes) {
		t.Fatalf("unexpected svg bundle entry: %#v", entries[1])
	}

	// Ensure persistent thumb was cached under _icon_thumbs and assets/icons stayed clean.
	thumbPath := svc.iconThumbPath(legacyID, ".png")
	if _, err := os.Stat(thumbPath); err != nil {
		t.Fatalf("expected persistent thumb cache at %s: %v", thumbPath, err)
	}
	iconEntries, err := os.ReadDir(iconDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(iconEntries) != 2 {
		t.Fatalf("expected assets/icons to stay pure with 2 files, got %d", len(iconEntries))
	}

	// Verify single icon HTTP route also serves from cache with immutable caching headers.
	singleReq := httptest.NewRequest(http.MethodGet, "/assets/"+legacyID, nil)
	singleRec := httptest.NewRecorder()
	svc.serveAsset(singleRec, singleReq)
	if singleRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for single icon, got %d", singleRec.Code)
	}
	if !strings.Contains(singleRec.Header().Get("Cache-Control"), "immutable") {
		t.Fatalf("expected immutable Cache-Control, got %q", singleRec.Header().Get("Cache-Control"))
	}
	if !bytes.Equal(singleRec.Body.Bytes(), entries[0].data) {
		t.Fatal("expected single icon route to serve the same optimized bytes as bundle")
	}
}

func TestListIconAssetIDsOrdersActiveCategoryFirst(t *testing.T) {
	svc := readyService(t)
	iconFolder := iconAssetsDir + "/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa.png"
	iconURL := iconAssetsDir + "/bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb.png"
	iconShared := iconAssetsDir + "/cccccccccccccccccccccccccccccccccccccccc.png"

	doc, err := svc.readCollections()
	if err != nil {
		t.Fatal(err)
	}
	doc.UIState.ActiveCategoryID = "url"
	for i := range doc.Categories {
		switch doc.Categories[i].ID {
		case "folder":
			doc.Categories[i].Items = []collectionItem{
				{ID: "f1", Name: "F1", Target: collectionTarget{Kind: "folder", Path: `E:\A`}, GroupID: defaultGroupID, Icon: &desktopIcon{Kind: "image", AssetID: iconFolder}},
				{ID: "f2", Name: "F2", Target: collectionTarget{Kind: "folder", Path: `E:\B`}, GroupID: defaultGroupID, Icon: &desktopIcon{Kind: "image", AssetID: iconShared}},
			}
		case "url":
			doc.Categories[i].Items = []collectionItem{
				{ID: "u1", Name: "U1", Target: collectionTarget{Kind: "url", URL: "https://example.com"}, GroupID: defaultGroupID, Icon: &desktopIcon{Kind: "image", AssetID: iconURL}},
				{ID: "u2", Name: "U2", Target: collectionTarget{Kind: "url", URL: "https://example.org"}, GroupID: defaultGroupID, Icon: &desktopIcon{Kind: "image", AssetID: iconShared}},
			}
		}
	}
	if err := svc.writeCollections(doc); err != nil {
		t.Fatal(err)
	}

	ids, err := svc.listIconAssetIDs()
	if err != nil {
		t.Fatal(err)
	}
	if len(ids) != 3 {
		t.Fatalf("expected 3 unique icon IDs, got %v", ids)
	}
	if ids[0] != iconURL || ids[1] != iconShared || ids[2] != iconFolder {
		t.Fatalf("expected active category url icons first, got %v", ids)
	}
}
