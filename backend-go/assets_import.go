package main

import (
	"bytes"
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

func (svc *service) importAsset(kind string, sourcePath string, dataURL string) (desktopAsset, error) {
	kind = strings.TrimSpace(kind)
	assetSubdir := ""
	var maxAssetBytes int64
	switch kind {
	case "icon":
		assetSubdir = iconAssetsDir
		maxAssetBytes = maxIconAssetBytes
	case "wallpaper":
		assetSubdir = wallpaperAssetsDir
	default:
		return desktopAsset{}, errors.New("asset kind must be icon or wallpaper")
	}

	source, err := loadAssetImportSource(strings.TrimSpace(sourcePath), strings.TrimSpace(dataURL))
	if err != nil {
		return desktopAsset{}, err
	}
	if source.Size <= 0 {
		return desktopAsset{}, errors.New("asset file is empty")
	}
	if maxAssetBytes > 0 && source.Size > maxAssetBytes {
		return desktopAsset{}, fmt.Errorf("%s asset file is too large: max %d bytes", kind, maxAssetBytes)
	}
	if err := validateAssetImageContent(source.Bytes, source.Ext); err != nil {
		return desktopAsset{}, err
	}
	if kind == "icon" {
		optimizedBytes, optimizedExt, _ := optimizeIconAssetBytes(source.Bytes, source.Ext)
		source.Bytes = optimizedBytes
		source.Ext = optimizedExt
		source.Size = int64(len(optimizedBytes))
	}

	hasher := sha1.New()
	if _, err := io.Copy(hasher, bytes.NewReader(source.Bytes)); err != nil {
		return desktopAsset{}, fmt.Errorf("hash asset source failed: %w", err)
	}
	assetName := hex.EncodeToString(hasher.Sum(nil)) + source.Ext
	assetID := filepath.ToSlash(filepath.Join(assetSubdir, assetName))
	targetPath := filepath.Join(svc.dataDir, assetsDir, assetSubdir, assetName)
	if err := os.MkdirAll(filepath.Dir(targetPath), 0o755); err != nil {
		return desktopAsset{}, err
	}
	if _, err := os.Stat(targetPath); errors.Is(err, os.ErrNotExist) {
		out, err := os.OpenFile(targetPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if err != nil {
			return desktopAsset{}, fmt.Errorf("create asset target failed: %w", err)
		}
		_, copyErr := io.Copy(out, bytes.NewReader(source.Bytes))
		closeErr := out.Close()
		if copyErr != nil {
			_ = os.Remove(targetPath)
			return desktopAsset{}, fmt.Errorf("copy asset target failed: %w", copyErr)
		}
		if closeErr != nil {
			_ = os.Remove(targetPath)
			return desktopAsset{}, fmt.Errorf("close asset target failed: %w", closeErr)
		}
	} else if err != nil {
		return desktopAsset{}, err
	}
	if kind == "icon" {
		svc.icons.put(cachedIconAsset{
			assetID: assetID,
			mime:    iconMimeTypeForExt(source.Ext),
			bytes:   source.Bytes,
		})
	}
	return desktopAsset{ID: assetID, Kind: kind}, nil
}

func (svc *service) importWebIconCandidate(candidate webIconCandidate) (desktopAsset, error) {
	if strings.TrimSpace(candidate.DataURL) == "" {
		return desktopAsset{}, errors.New("web icon candidate data URL is required")
	}
	return svc.importAsset("icon", "", candidate.DataURL)
}

func loadAssetImportSource(sourcePath string, dataURL string) (assetImportSource, error) {
	if sourcePath == "" && dataURL == "" {
		return assetImportSource{}, errors.New("asset source path or data URL is required")
	}
	if sourcePath != "" && dataURL != "" {
		return assetImportSource{}, errors.New("asset import accepts exactly one source")
	}
	if dataURL != "" {
		return dataURLAssetImportSource(dataURL)
	}
	return fileAssetImportSource(sourcePath)
}

func fileAssetImportSource(sourcePath string) (assetImportSource, error) {
	ext := strings.ToLower(filepath.Ext(sourcePath))
	if !isSupportedImageExt(ext) {
		return assetImportSource{}, errors.New("asset must be a png, jpg, jpeg, webp, gif, ico, or svg image")
	}
	payload, err := os.ReadFile(sourcePath)
	if err != nil {
		return assetImportSource{}, fmt.Errorf("read asset source failed: %w", err)
	}
	return newAssetImportSource(filepath.Base(sourcePath), ext, payload)
}

func dataURLAssetImportSource(dataURL string) (assetImportSource, error) {
	mediaType, payload, ok := strings.Cut(dataURL, ",")
	if !ok || !strings.HasPrefix(strings.ToLower(mediaType), "data:image/") || !strings.HasSuffix(strings.ToLower(mediaType), ";base64") {
		return assetImportSource{}, errors.New("asset data URL must be a base64 image")
	}
	ext, err := imageExtFromDataURLMediaType(mediaType)
	if err != nil {
		return assetImportSource{}, err
	}
	if int64(len(payload)) > maxDataURLAssetBytes*2 {
		return assetImportSource{}, fmt.Errorf("asset data URL is too large: max %d bytes", maxDataURLAssetBytes)
	}
	decoded, err := base64.StdEncoding.DecodeString(payload)
	if err != nil {
		return assetImportSource{}, fmt.Errorf("decode asset data URL failed: %w", err)
	}
	return newAssetImportSource("data-url"+ext, ext, decoded)
}

func newAssetImportSource(name string, ext string, payload []byte) (assetImportSource, error) {
	ext = strings.ToLower(ext)
	if !isSupportedImageExt(ext) {
		return assetImportSource{}, errors.New("asset must be a png, jpg, jpeg, webp, gif, ico, or svg image")
	}
	bytes := append([]byte(nil), payload...)
	return assetImportSource{Name: name, Ext: ext, Bytes: bytes, Size: int64(len(bytes))}, nil
}

func (svc *service) serveAsset(w http.ResponseWriter, r *http.Request) {
	assetID := strings.TrimSpace(filepath.ToSlash(strings.TrimPrefix(r.URL.Path, "/assets/")))
	if strings.HasPrefix(assetID, iconAssetsDir+"/") {
		svc.serveIconAsset(w, r, assetID)
		return
	}
	path, err := svc.assetPath(assetID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	http.ServeFile(w, r, path)
}

func (svc *service) assetPath(assetID string) (string, error) {
	assetID = strings.TrimSpace(filepath.ToSlash(assetID))
	if !isSafeAssetID(assetID) {
		return "", errors.New("invalid asset id")
	}
	return filepath.Join(svc.dataDir, assetsDir, filepath.FromSlash(assetID)), nil
}

func isSupportedIconColor(color string) bool {
	switch strings.ToUpper(strings.TrimSpace(color)) {
	case "#8FA99B", "#8FA6B8", "#A79AB4", "#B7A38C", "#A9A18E", "#9AA38F", "#A08F8F", "#8F9FA3":
		return true
	default:
		return false
	}
}

func isSupportedImageExt(ext string) bool {
	switch strings.ToLower(ext) {
	case ".png", ".jpg", ".jpeg", ".webp", ".gif", ".ico", ".svg":
		return true
	default:
		return false
	}
}

func imageExtFromDataURLMediaType(mediaType string) (string, error) {
	mediaType = strings.ToLower(strings.TrimSpace(strings.TrimPrefix(mediaType, "data:")))
	mediaType = strings.TrimSuffix(mediaType, ";base64")
	switch mediaType {
	case "image/png":
		return ".png", nil
	case "image/jpeg", "image/jpg":
		return ".jpg", nil
	case "image/webp":
		return ".webp", nil
	case "image/gif":
		return ".gif", nil
	case "image/x-icon", "image/vnd.microsoft.icon", "image/ico":
		return ".ico", nil
	case "image/svg+xml":
		return ".svg", nil
	default:
		return "", errors.New("asset data URL image type is not supported")
	}
}

func validateAssetImageContent(payload []byte, ext string) error {
	switch ext {
	case ".webp":
		if len(payload) < 12 || string(payload[:4]) != "RIFF" || string(payload[8:12]) != "WEBP" {
			return errors.New("asset content is not a supported image")
		}
		return nil
	case ".ico":
		return validateICOImageContent(payload)
	case ".svg":
		return validateSVGImageContent(payload)
	}
	if _, _, err := image.DecodeConfig(bytes.NewReader(payload)); err != nil {
		return errors.New("asset content is not a supported image")
	}
	return nil
}

func validateICOImageContent(payload []byte) error {
	if len(payload) < 22 || payload[0] != 0 || payload[1] != 0 || payload[2] != 1 || payload[3] != 0 {
		return errors.New("asset content is not a supported image")
	}
	count := int(payload[4]) | int(payload[5])<<8
	if count <= 0 || count > 64 || len(payload) < 6+count*16 {
		return errors.New("asset content is not a supported image")
	}
	for index := 0; index < count; index++ {
		entry := 6 + index*16
		size := int(payload[entry+8]) | int(payload[entry+9])<<8 | int(payload[entry+10])<<16 | int(payload[entry+11])<<24
		offset := int(payload[entry+12]) | int(payload[entry+13])<<8 | int(payload[entry+14])<<16 | int(payload[entry+15])<<24
		if size <= 0 || offset < 6+count*16 || offset > len(payload) || size > len(payload)-offset {
			return errors.New("asset content is not a supported image")
		}
		if !isValidICOImagePayload(payload[offset : offset+size]) {
			return errors.New("asset content is not a supported image")
		}
	}
	return nil
}

func isValidICOImagePayload(payload []byte) bool {
	if len(payload) >= 8 && bytes.Equal(payload[:8], []byte("\x89PNG\r\n\x1a\n")) {
		_, _, err := image.DecodeConfig(bytes.NewReader(payload))
		return err == nil
	}
	if len(payload) < 16 {
		return false
	}
	headerSize := int(payload[0]) | int(payload[1])<<8 | int(payload[2])<<16 | int(payload[3])<<24
	if headerSize != 40 && headerSize != 108 && headerSize != 124 {
		return false
	}
	if len(payload) < headerSize {
		return false
	}
	width := int(payload[4]) | int(payload[5])<<8 | int(payload[6])<<16 | int(payload[7])<<24
	height := int(payload[8]) | int(payload[9])<<8 | int(payload[10])<<16 | int(payload[11])<<24
	planes := int(payload[12]) | int(payload[13])<<8
	bitsPerPixel := int(payload[14]) | int(payload[15])<<8
	return width > 0 && height > 0 && planes == 1 && bitsPerPixel > 0
}

func validateSVGImageContent(payload []byte) error {
	if len(bytes.TrimSpace(payload)) == 0 {
		return errors.New("asset content is not a supported image")
	}
	decoder := xml.NewDecoder(bytes.NewReader(payload))
	rootSeen := false
	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return errors.New("asset content is not a supported image")
		}
		start, ok := token.(xml.StartElement)
		if !ok {
			continue
		}
		name := strings.ToLower(start.Name.Local)
		if !rootSeen {
			if name != "svg" {
				return errors.New("asset content is not a supported image")
			}
			rootSeen = true
		}
		if isUnsafeSVGElement(name) {
			return errors.New("asset svg contains unsupported active content")
		}
		for _, attr := range start.Attr {
			if isUnsafeSVGAttribute(attr) {
				return errors.New("asset svg contains unsupported external content")
			}
		}
	}
	if !rootSeen {
		return errors.New("asset content is not a supported image")
	}
	return nil
}

func isUnsafeSVGElement(name string) bool {
	switch name {
	case "script", "foreignobject", "iframe", "object", "embed", "audio", "video", "canvas":
		return true
	default:
		return false
	}
}

func isUnsafeSVGAttribute(attr xml.Attr) bool {
	name := strings.ToLower(attr.Name.Local)
	value := strings.ToLower(strings.TrimSpace(attr.Value))
	if strings.HasPrefix(name, "on") {
		return true
	}
	if strings.Contains(value, "javascript:") {
		return true
	}
	if strings.Contains(value, "url(") && !strings.Contains(value, "url(#") {
		return true
	}
	if name == "href" || name == "src" {
		return value != "" && !strings.HasPrefix(value, "#")
	}
	if name == "style" {
		return strings.Contains(value, "url(")
	}
	return false
}

func isSafeAssetID(assetID string) bool {
	assetID = strings.TrimSpace(filepath.ToSlash(assetID))
	if assetID == "" || strings.Contains(assetID, "..") || strings.HasPrefix(assetID, "/") {
		return false
	}
	parts := strings.Split(assetID, "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return false
	}
	if parts[0] != iconAssetsDir && parts[0] != wallpaperAssetsDir {
		return false
	}
	ext := strings.ToLower(filepath.Ext(parts[1]))
	if !isSupportedImageExt(ext) {
		return false
	}
	name := strings.TrimSuffix(parts[1], ext)
	if len(name) != 40 {
		return false
	}
	for _, ch := range name {
		if (ch < 'a' || ch > 'f') && (ch < '0' || ch > '9') {
			return false
		}
	}
	return true
}
