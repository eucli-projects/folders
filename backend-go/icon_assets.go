package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
)

const (
	iconThumbMaxEdge        = 256
	iconThumbCacheDir       = "_icon_thumbs"
	iconMemoryCacheMaxBytes = 64 * 1024 * 1024
	iconBundleMaxIDs        = 256
	iconBundleMaxBodyBytes  = 1 << 20
	iconBundleMagic         = "FWI1"
)

type cachedIconAsset struct {
	assetID string
	mime    string
	bytes   []byte
}

type iconAssetCache struct {
	mu         sync.RWMutex
	entries    map[string]cachedIconAsset
	order      []string
	totalBytes int64
}

func (c *iconAssetCache) get(assetID string) (cachedIconAsset, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.entries == nil {
		return cachedIconAsset{}, false
	}
	item, ok := c.entries[assetID]
	return item, ok
}

func (c *iconAssetCache) put(item cachedIconAsset) {
	if item.assetID == "" || len(item.bytes) == 0 {
		return
	}
	if int64(len(item.bytes)) > iconMemoryCacheMaxBytes {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entries == nil {
		c.entries = make(map[string]cachedIconAsset)
	}
	if existing, ok := c.entries[item.assetID]; ok {
		c.totalBytes -= int64(len(existing.bytes))
	} else {
		c.order = append(c.order, item.assetID)
	}
	copied := cachedIconAsset{
		assetID: item.assetID,
		mime:    item.mime,
		bytes:   append([]byte(nil), item.bytes...),
	}
	c.entries[item.assetID] = copied
	c.totalBytes += int64(len(copied.bytes))
	c.evictLocked()
}

func (c *iconAssetCache) evictLocked() {
	for c.totalBytes > iconMemoryCacheMaxBytes && len(c.order) > 0 {
		oldest := c.order[0]
		c.order = c.order[1:]
		if entry, ok := c.entries[oldest]; ok {
			c.totalBytes -= int64(len(entry.bytes))
			delete(c.entries, oldest)
		}
	}
}

func iconMimeTypeForExt(ext string) string {
	switch strings.ToLower(ext) {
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

func isResizableIconExt(ext string) bool {
	switch strings.ToLower(ext) {
	case ".png", ".jpg", ".jpeg", ".gif":
		return true
	default:
		return false
	}
}

func fitIconDimensions(width int, height int, maxEdge int) (int, int) {
	if width <= 0 || height <= 0 || maxEdge <= 0 {
		return width, height
	}
	if width <= maxEdge && height <= maxEdge {
		return width, height
	}
	if width >= height {
		dstH := (height*maxEdge + width/2) / width
		if dstH < 1 {
			dstH = 1
		}
		return maxEdge, dstH
	}
	dstW := (width*maxEdge + height/2) / height
	if dstW < 1 {
		dstW = 1
	}
	return dstW, maxEdge
}

func optimizeIconAssetBytes(payload []byte, ext string) ([]byte, string, bool) {
	ext = strings.ToLower(ext)
	if !isResizableIconExt(ext) || len(payload) == 0 {
		return payload, ext, false
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(payload))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
		return payload, ext, false
	}
	if cfg.Width <= iconThumbMaxEdge && cfg.Height <= iconThumbMaxEdge {
		return payload, ext, false
	}
	src, err := decodeStaticRasterIcon(payload, ext)
	if err != nil || src == nil {
		return payload, ext, false
	}
	dstW, dstH := fitIconDimensions(src.Bounds().Dx(), src.Bounds().Dy(), iconThumbMaxEdge)
	scaled := downscaleImageBox(src, dstW, dstH)
	encoded, outExt, err := encodeResizedIcon(scaled, ext)
	if err != nil || len(encoded) == 0 {
		return payload, ext, false
	}
	return encoded, outExt, true
}

func decodeStaticRasterIcon(payload []byte, ext string) (image.Image, error) {
	if ext == ".gif" {
		decoded, err := gif.DecodeAll(bytes.NewReader(payload))
		if err != nil || len(decoded.Image) != 1 {
			return nil, err
		}
		return decoded.Image[0], nil
	}
	src, _, err := image.Decode(bytes.NewReader(payload))
	return src, err
}

func encodeResizedIcon(img *image.RGBA, sourceExt string) ([]byte, string, error) {
	var buf bytes.Buffer
	if sourceExt == ".jpg" || sourceExt == ".jpeg" {
		if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 88}); err != nil {
			return nil, "", err
		}
		return buf.Bytes(), ".jpg", nil
	}
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := enc.Encode(&buf, img); err != nil {
		return nil, "", err
	}
	return buf.Bytes(), ".png", nil
}

func downscaleImageBox(src image.Image, dstW int, dstH int) *image.RGBA {
	bounds := src.Bounds()
	srcW := bounds.Dx()
	srcH := bounds.Dy()
	rgba := image.NewRGBA(image.Rect(0, 0, srcW, srcH))
	draw.Draw(rgba, rgba.Bounds(), src, bounds.Min, draw.Src)

	dst := image.NewRGBA(image.Rect(0, 0, dstW, dstH))
	for dy := 0; dy < dstH; dy++ {
		sy0, sy1 := sampleRange(dy, srcH, dstH)
		for dx := 0; dx < dstW; dx++ {
			sx0, sx1 := sampleRange(dx, srcW, dstW)
			r, g, b, a := averageBoxRGBA(rgba, sx0, sx1, sy0, sy1)
			off := dst.PixOffset(dx, dy)
			dst.Pix[off+0] = r
			dst.Pix[off+1] = g
			dst.Pix[off+2] = b
			dst.Pix[off+3] = a
		}
	}
	return dst
}

func sampleRange(dstCoord int, srcSize int, dstSize int) (int, int) {
	start := dstCoord * srcSize / dstSize
	end := (dstCoord + 1) * srcSize / dstSize
	if end <= start {
		end = start + 1
	}
	if end > srcSize {
		end = srcSize
	}
	return start, end
}

func averageBoxRGBA(src *image.RGBA, sx0 int, sx1 int, sy0 int, sy1 int) (uint8, uint8, uint8, uint8) {
	var sumR, sumG, sumB, sumA uint64
	for sy := sy0; sy < sy1; sy++ {
		row := src.Pix[sy*src.Stride:]
		for sx := sx0; sx < sx1; sx++ {
			off := sx * 4
			sumR += uint64(row[off+0])
			sumG += uint64(row[off+1])
			sumB += uint64(row[off+2])
			sumA += uint64(row[off+3])
		}
	}
	count := uint64((sx1 - sx0) * (sy1 - sy0))
	if count == 0 {
		return 0, 0, 0, 0
	}
	half := count / 2
	a := uint8((sumA + half) / count)
	r := minUint8(uint8((sumR+half)/count), a)
	g := minUint8(uint8((sumG+half)/count), a)
	b := minUint8(uint8((sumB+half)/count), a)
	return r, g, b, a
}

func minUint8(v uint8, limit uint8) uint8 {
	if v > limit {
		return limit
	}
	return v
}

func (svc *service) iconThumbPath(assetID string, outExt string) string {
	base := filepath.Base(filepath.FromSlash(assetID))
	stem := strings.TrimSuffix(base, filepath.Ext(base))
	return filepath.Join(svc.dataDir, iconThumbCacheDir, stem+strings.ToLower(outExt))
}

func (svc *service) expectedThumbExt(sourceExt string) string {
	switch strings.ToLower(sourceExt) {
	case ".jpg", ".jpeg":
		return ".jpg"
	default:
		return ".png"
	}
}

func (svc *service) readDiskIconThumb(assetID string, sourceExt string) (cachedIconAsset, bool) {
	if !isResizableIconExt(sourceExt) {
		return cachedIconAsset{}, false
	}
	outExt := svc.expectedThumbExt(sourceExt)
	thumbPath := svc.iconThumbPath(assetID, outExt)
	raw, err := os.ReadFile(thumbPath)
	if err != nil || len(raw) == 0 {
		return cachedIconAsset{}, false
	}
	return cachedIconAsset{
		assetID: assetID,
		mime:    iconMimeTypeForExt(outExt),
		bytes:   raw,
	}, true
}

func (svc *service) writeDiskIconThumb(assetID string, outExt string, payload []byte) {
	if len(payload) == 0 {
		return
	}
	thumbPath := svc.iconThumbPath(assetID, outExt)
	if err := os.MkdirAll(filepath.Dir(thumbPath), 0o755); err != nil {
		return
	}
	tmp, err := os.CreateTemp(filepath.Dir(thumbPath), ".thumb-*.tmp")
	if err != nil {
		return
	}
	tmpName := tmp.Name()
	_, writeErr := tmp.Write(payload)
	closeErr := tmp.Close()
	if writeErr != nil || closeErr != nil {
		_ = os.Remove(tmpName)
		return
	}
	if err := os.Rename(tmpName, thumbPath); err != nil {
		_ = os.Remove(tmpName)
	}
}

func (svc *service) loadIconAsset(assetID string) (cachedIconAsset, error) {
	assetID = strings.TrimSpace(filepath.ToSlash(assetID))
	if !isSafeAssetID(assetID) || !strings.HasPrefix(assetID, iconAssetsDir+"/") {
		return cachedIconAsset{}, errors.New("invalid icon asset id")
	}
	if cached, ok := svc.icons.get(assetID); ok {
		return cached, nil
	}
	origPath, err := svc.assetPath(assetID)
	if err != nil {
		return cachedIconAsset{}, err
	}
	if _, err := os.Stat(origPath); err != nil {
		return cachedIconAsset{}, err
	}
	sourceExt := strings.ToLower(filepath.Ext(origPath))
	if thumb, ok := svc.readDiskIconThumb(assetID, sourceExt); ok {
		svc.icons.put(thumb)
		return thumb, nil
	}
	raw, err := os.ReadFile(origPath)
	if err != nil {
		return cachedIconAsset{}, err
	}
	optimized, outExt, resized := optimizeIconAssetBytes(raw, sourceExt)
	if resized {
		svc.writeDiskIconThumb(assetID, outExt, optimized)
	}
	item := cachedIconAsset{
		assetID: assetID,
		mime:    iconMimeTypeForExt(outExt),
		bytes:   optimized,
	}
	svc.icons.put(item)
	return item, nil
}

func isAllowedLocalAssetOrigin(origin string) bool {
	origin = strings.TrimSpace(origin)
	if origin == "" {
		return false
	}
	parsed, err := url.Parse(origin)
	if err != nil {
		return false
	}
	host := strings.ToLower(parsed.Hostname())
	if parsed.Scheme == "tauri" && host == "localhost" {
		return true
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return false
	}
	switch host {
	case "127.0.0.1", "localhost", "::1", "tauri.localhost":
		return true
	default:
		return false
	}
}

func setLocalAssetCORSHeaders(w http.ResponseWriter, r *http.Request) {
	origin := r.Header.Get("Origin")
	if !isAllowedLocalAssetOrigin(origin) {
		return
	}
	w.Header().Set("Access-Control-Allow-Origin", origin)
	w.Header().Add("Vary", "Origin")
}

type assetBundleRequest struct {
	AssetIDs []string `json:"assetIds"`
}

func (svc *service) handleAssetBundlePreflight(w http.ResponseWriter, r *http.Request) {
	setLocalAssetCORSHeaders(w, r)
	w.Header().Set("Access-Control-Allow-Methods", "POST, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
	w.Header().Set("Access-Control-Max-Age", "86400")
	w.WriteHeader(http.StatusNoContent)
}

func (svc *service) serveAssetBundle(w http.ResponseWriter, r *http.Request) {
	setLocalAssetCORSHeaders(w, r)
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	defer func() { _ = r.Body.Close() }()
	var req assetBundleRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, iconBundleMaxBodyBytes)).Decode(&req); err != nil {
		http.Error(w, fmt.Sprintf("invalid asset bundle request: %v", err), http.StatusBadRequest)
		return
	}
	ids := sanitizeBundleIconIDs(req.AssetIDs)
	loaded := svc.loadIconAssetsBatch(ids)
	payload, err := encodeIconAssetBundle(loaded)
	if err != nil {
		http.Error(w, fmt.Sprintf("encode asset bundle failed: %v", err), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
	_, _ = w.Write(payload)
}

func sanitizeBundleIconIDs(raw []string) []string {
	seen := make(map[string]struct{}, len(raw))
	ids := make([]string, 0, len(raw))
	for _, value := range raw {
		assetID := strings.TrimSpace(filepath.ToSlash(value))
		if !isSafeAssetID(assetID) || !strings.HasPrefix(assetID, iconAssetsDir+"/") {
			continue
		}
		if _, exists := seen[assetID]; exists {
			continue
		}
		seen[assetID] = struct{}{}
		ids = append(ids, assetID)
		if len(ids) >= iconBundleMaxIDs {
			break
		}
	}
	return ids
}

func (svc *service) loadIconAssetsBatch(ids []string) []cachedIconAsset {
	if len(ids) == 0 {
		return nil
	}
	results := make([]cachedIconAsset, len(ids))
	okFlags := make([]bool, len(ids))
	workers := runtime.NumCPU()
	if workers > 8 {
		workers = 8
	}
	if workers < 1 {
		workers = 1
	}
	if len(ids) <= 2 || workers == 1 {
		for index, id := range ids {
			if item, err := svc.loadIconAsset(id); err == nil {
				results[index] = item
				okFlags[index] = true
			}
		}
		return compactLoadedIcons(results, okFlags)
	}
	if workers > len(ids) {
		workers = len(ids)
	}
	jobs := make(chan int, len(ids))
	for index := range ids {
		jobs <- index
	}
	close(jobs)
	var wg sync.WaitGroup
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func() {
			defer wg.Done()
			for index := range jobs {
				if item, err := svc.loadIconAsset(ids[index]); err == nil {
					results[index] = item
					okFlags[index] = true
				}
			}
		}()
	}
	wg.Wait()
	return compactLoadedIcons(results, okFlags)
}

func compactLoadedIcons(results []cachedIconAsset, okFlags []bool) []cachedIconAsset {
	loaded := make([]cachedIconAsset, 0, len(results))
	for index, ok := range okFlags {
		if ok {
			loaded = append(loaded, results[index])
		}
	}
	return loaded
}

func encodeIconAssetBundle(items []cachedIconAsset) ([]byte, error) {
	total := 8
	for _, item := range items {
		if len(item.assetID) > 0xffff || len(item.mime) > 0xffff {
			return nil, errors.New("icon bundle header exceeds uint16")
		}
		total += 2 + len(item.assetID) + 2 + len(item.mime) + 4 + len(item.bytes)
	}
	buf := bytes.NewBuffer(make([]byte, 0, total))
	buf.WriteString(iconBundleMagic)
	if err := binary.Write(buf, binary.LittleEndian, uint32(len(items))); err != nil {
		return nil, err
	}
	for _, item := range items {
		if err := writeBundleEntry(buf, item); err != nil {
			return nil, err
		}
	}
	return buf.Bytes(), nil
}

func writeBundleEntry(buf *bytes.Buffer, item cachedIconAsset) error {
	if err := binary.Write(buf, binary.LittleEndian, uint16(len(item.assetID))); err != nil {
		return err
	}
	buf.WriteString(item.assetID)
	if err := binary.Write(buf, binary.LittleEndian, uint16(len(item.mime))); err != nil {
		return err
	}
	buf.WriteString(item.mime)
	if err := binary.Write(buf, binary.LittleEndian, uint32(len(item.bytes))); err != nil {
		return err
	}
	buf.Write(item.bytes)
	return nil
}

func (svc *service) serveIconAsset(w http.ResponseWriter, r *http.Request, assetID string) {
	item, err := svc.loadIconAsset(assetID)
	if errors.Is(err, os.ErrNotExist) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	setLocalAssetCORSHeaders(w, r)
	w.Header().Set("Content-Type", item.mime)
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	w.Header().Set("Content-Length", strconv.Itoa(len(item.bytes)))
	_, _ = w.Write(item.bytes)
}

func (svc *service) listIconAssetIDs() ([]string, error) {
	doc, err := svc.readCollections()
	if err != nil {
		return nil, err
	}
	seen := make(map[string]struct{})
	assetIDs := make([]string, 0)
	appendWorkspace := func(workspace categoryWorkspace) {
		for _, item := range workspace.Items {
			if item.Icon == nil || item.Icon.Kind != "image" {
				continue
			}
			assetID := strings.TrimSpace(filepath.ToSlash(item.Icon.AssetID))
			if !isSafeAssetID(assetID) || !strings.HasPrefix(assetID, iconAssetsDir+"/") {
				continue
			}
			if _, exists := seen[assetID]; exists {
				continue
			}
			seen[assetID] = struct{}{}
			assetIDs = append(assetIDs, assetID)
		}
	}
	activeID := normalizeCategoryID(doc.UIState.ActiveCategoryID)
	if activeID != "" {
		if activeWorkspace, _, err := workspaceByID(doc, activeID); err == nil {
			appendWorkspace(activeWorkspace)
		}
	}
	for _, workspace := range orderedCategoryWorkspaces(doc) {
		if workspace.ID == activeID {
			continue
		}
		appendWorkspace(workspace)
	}
	return assetIDs, nil
}
