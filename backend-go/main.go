package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

const (
	dataSchemaVersion         = 1
	dataVersion               = 12
	dataFile                  = "data.json"
	metaFile                  = "_meta.json"
	assetsDir                 = "assets"
	iconAssetsDir             = "icons"
	wallpaperAssetsDir        = "wallpapers"
	defaultGroupID            = "default"
	defaultCategoryID         = "all"
	defaultKeyboardNavOrigin  = "top-left"
	maxLayoutCoord            = 2000
	maxIconAssetBytes         = 12 * 1024 * 1024
	maxDataURLAssetBytes      = maxIconAssetBytes
	defaultDesktopIconGap     = 0
	minDesktopIconGap         = 0
	maxDesktopIconGap         = 64
	minDesktopIconScale       = 0.75
	maxDesktopIconScale       = 1.35
	webview2UserDataFolderEnv = "WEBVIEW2_USER_DATA_FOLDER"
)

const defaultDesktopIconScale = minDesktopIconScale

type service struct {
	metadata metadataQueue
	external externalService
	changes  collectionChanges
	icons    iconAssetCache
	dataDir  string
	mu       sync.Mutex
}

func main() {
	if err := run(); err != nil {
		log.Printf("fatal %v", err)
		os.Exit(1)
	}
}

func run() error {
	_ = os.Unsetenv(webview2UserDataFolderEnv)
	cfg, err := parseRuntimeConfig(os.Args[1:], os.LookupEnv)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			fmt.Println("usage: folders-backend -data-dir <dir> -token <token> [-port <0|1024-65535>]")
			return nil
		}
		return err
	}

	dirLock, err := acquireDataDirLock(cfg.DataDir)
	if err != nil {
		return err
	}
	defer func() { _ = dirLock.Close() }()

	svc := &service{dataDir: cfg.DataDir}
	if err := svc.ensureReady(); err != nil {
		return err
	}

	bindAddr := fmt.Sprintf("127.0.0.1:%d", cfg.Port)
	listener, err := net.Listen("tcp", bindAddr)
	if err != nil {
		return fmt.Errorf("failed to bind local websocket %s: %w", bindAddr, err)
	}

	upgrader := websocket.Upgrader{CheckOrigin: func(r *http.Request) bool { return true }}
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/assets/bundle" && r.Method == http.MethodOptions {
			svc.handleAssetBundlePreflight(w, r)
			return
		}
		if r.URL.Query().Get("token") != cfg.Token {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		if r.URL.Path == "/assets/bundle" {
			svc.serveAssetBundle(w, r)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/assets/") {
			svc.serveAsset(w, r)
			return
		}
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		go handleConnection(conn, svc)
	})
	server := &http.Server{Handler: mux}

	stopMetadata := svc.startMetadata()
	defer stopMetadata()
	svc.startExternal()
	defer svc.external.stop()
	textSelectionSvc, err := startTextSelectionService(svc)
	if err != nil {
		_ = listener.Close()
		return err
	}
	defer textSelectionSvc.close()
	addr := listener.Addr().(*net.TCPAddr)
	writeReady(addr.Port, map[string]any{
		textSelectionServiceKey: textSelectionSvc.connection,
	})
	log.Printf("ready {\"url\":\"ws://127.0.0.1:%d\"}", addr.Port)

	return server.Serve(listener)
}

func newService() (*service, error) {
	dataDir := strings.TrimSpace(os.Getenv("FW_APP_DATA_DIR"))
	if dataDir == "" {
		return nil, errors.New("folders backend missing FW_APP_DATA_DIR")
	}
	abs, err := filepath.Abs(dataDir)
	if err != nil {
		return nil, fmt.Errorf("resolve data dir failed: %w", err)
	}
	return &service{dataDir: abs}, nil
}

func handleConnection(conn *websocket.Conn, svc *service) {
	defer func() { _ = conn.Close() }()
	writer := &connectionWriter{conn: conn}
	unsubscribe := svc.changes.subscribe(writer)
	defer unsubscribe()
	requests := newActiveRequestRegistry()
	defer requests.cancelAll()
	for {
		var frame requestFrame
		if err := conn.ReadJSON(&frame); err != nil {
			return
		}
		if frame.ID == "" {
			continue
		}
		if frame.Type == "cancel" {
			requests.cancel(frame.ID)
			continue
		}
		if frame.Type != "request" {
			continue
		}
		ctx, cancel := context.WithCancel(context.Background())
		requests.add(frame.ID, cancel)
		go handleRequest(ctx, frame, writer, requests, svc)
	}
}

func handleRequest(ctx context.Context, frame requestFrame, writer *connectionWriter, requests *activeRequestRegistry, svc *service) {
	defer requests.remove(frame.ID)
	progress := func(event string, payload any) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		return writer.writeJSON(progressFrame{ID: frame.ID, Type: "progress", Event: event, Payload: payload})
	}
	result, err := svc.dispatchSafe(ctx, frame.Method, frame.Params, progress)
	if errors.Is(err, context.Canceled) {
		return
	}
	response := responseFrame{ID: frame.ID, Type: "response", OK: err == nil, Result: result}
	if err != nil {
		response.Error = map[string]any{"message": err.Error()}
	}
	_ = writer.writeJSON(response)
}

func (svc *service) dispatchSafe(ctx context.Context, method string, params json.RawMessage, progress requestProgress) (result any, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("request handler panic: %v", recovered)
		}
	}()
	return svc.dispatch(ctx, method, params, progress)
}

func (svc *service) dispatch(ctx context.Context, method string, params json.RawMessage, progress requestProgress) (any, error) {
	if strings.HasPrefix(method, "external.") {
		return svc.externalRPC(method, params)
	}
	switch method {
	case "collections.web-icons.discover":
		return svc.dispatchWebIconDiscovery(ctx, params, progress)
	case "collections.assets.import":
		return svc.dispatchAssetImport(params)
	case "collections.items.open":
		return svc.dispatchItemOpen(params)
	}

	svc.mu.Lock()
	defer svc.mu.Unlock()

	switch {
	case strings.HasPrefix(method, "collections.metadata."):
		return svc.metadataRPC(method, params)
	case strings.HasPrefix(method, "collections.items."):
		return svc.dispatchItemMethod(method, params)
	case strings.HasPrefix(method, "collections.container"):
		return svc.dispatchContainerMethod(method, params)
	case strings.HasPrefix(method, "collections.groups."):
		return svc.dispatchGroupMethod(method, params)
	case strings.HasPrefix(method, "collections.desktop."):
		return svc.dispatchDesktopMethod(method, params)
	default:
		return svc.dispatchWorkspaceMethod(method, params)
	}
}

func (svc *service) dispatchAssetImport(params json.RawMessage) (any, error) {
	var payload struct {
		Kind       string `json:"kind"`
		SourcePath string `json:"sourcePath"`
		DataURL    string `json:"dataUrl"`
	}
	if err := json.Unmarshal(params, &payload); err != nil {
		return nil, fmt.Errorf("invalid asset import payload: %w", err)
	}
	return svc.importAsset(payload.Kind, payload.SourcePath, payload.DataURL)
}

func (svc *service) dispatchItemOpen(params json.RawMessage) (any, error) {
	var payload removePayload
	if err := json.Unmarshal(params, &payload); err != nil {
		return nil, fmt.Errorf("invalid open item payload: %w", err)
	}
	target, err := svc.readItemTarget(payload.CategoryID, payload.ID)
	if err != nil {
		return nil, err
	}
	if err := openCollectionTarget(target); err != nil {
		return nil, err
	}
	return map[string]any{"ok": true, "target": target}, nil
}

func (svc *service) readItemTarget(categoryID string, id string) (collectionTarget, error) {
	svc.mu.Lock()
	defer svc.mu.Unlock()
	workspaceView, err := svc.readWorkspaceView(categoryID)
	if err != nil {
		return collectionTarget{}, err
	}
	trimmed := strings.TrimSpace(id)
	for _, item := range workspaceView.Items {
		if item.ID == trimmed {
			return item.Target, nil
		}
	}
	return collectionTarget{}, fmt.Errorf("item not found: %s", trimmed)
}

func (svc *service) dispatchWebIconDiscovery(ctx context.Context, params json.RawMessage, progress requestProgress) (any, error) {
	var payload webIconDiscoveryPayload
	if err := json.Unmarshal(params, &payload); err != nil {
		return nil, fmt.Errorf("invalid web icon discovery payload: %w", err)
	}
	if delayMS := min(max(payload.DelayMS, 0), 2000); delayMS > 0 {
		timer := time.NewTimer(time.Duration(delayMS) * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, ctx.Err()
		case <-timer.C:
		}
	}
	return discoverWebIconsWithProgress(ctx, payload.URL, func(candidate webIconCandidate) (webIconCandidate, error) {
		asset, err := svc.importWebIconCandidate(candidate)
		if err != nil {
			return webIconCandidate{}, err
		}
		candidate.AssetID = asset.ID
		candidate.DataURL = ""
		if progress != nil {
			if err := progress("candidate", candidate); err != nil {
				return webIconCandidate{}, err
			}
		}
		return candidate, nil
	})
}

func (svc *service) dispatchWorkspaceMethod(method string, params json.RawMessage) (any, error) {
	switch method {
	case "collections.health":
		return svc.health(), nil
	case "collections.category.get":
		var payload categoryPayload
		if err := json.Unmarshal(params, &payload); err != nil {
			return nil, fmt.Errorf("invalid category payload: %w", err)
		}
		return svc.readWorkspaceView(payload.CategoryID)
	case "collections.ui-state.get":
		doc, err := svc.readCollections()
		if err != nil {
			return nil, err
		}
		return doc.UIState, nil
	case "collections.ui-state.save":
		var payload uiStatePayload
		if err := json.Unmarshal(params, &payload); err != nil {
			return nil, fmt.Errorf("invalid ui state payload: %w", err)
		}
		return svc.saveUIState(payload.UIState)
	case "collections.category-order.save":
		var payload categoryOrderPayload
		if err := json.Unmarshal(params, &payload); err != nil {
			return nil, fmt.Errorf("invalid category order payload: %w", err)
		}
		return svc.saveCategoryOrderForView(payload.CategoryOrder, payload.CategoryID)
	case "collections.icon.save":
		var payload itemIconPayload
		if err := json.Unmarshal(params, &payload); err != nil {
			return nil, fmt.Errorf("invalid icon payload: %w", err)
		}
		return svc.saveCollectionItemIcon(payload.CategoryID, payload.ID, payload.Icon)
	case "collections.icons.list":
		return svc.listIconAssetIDs()
	default:
		return nil, fmt.Errorf("unknown method: %s", method)
	}
}

func (svc *service) dispatchItemMethod(method string, params json.RawMessage) (any, error) {
	switch method {
	case "collections.items.add":
		var payload itemPayload
		if err := json.Unmarshal(params, &payload); err != nil {
			return nil, fmt.Errorf("invalid item payload: %w", err)
		}
		return svc.addItemInput(payload.CategoryID, payload.Item)
	case "collections.items.update":
		var payload itemPayload
		if err := json.Unmarshal(params, &payload); err != nil {
			return nil, fmt.Errorf("invalid item payload: %w", err)
		}
		return svc.updateItemInput(payload.CategoryID, payload.Item)
	case "collections.items.remove":
		var payload removePayload
		if err := json.Unmarshal(params, &payload); err != nil {
			return nil, fmt.Errorf("invalid remove item payload: %w", err)
		}
		return svc.removeItem(payload.CategoryID, payload.ID)
	case "collections.items.move-to-group":
		var payload itemGroupTransferPayload
		if err := json.Unmarshal(params, &payload); err != nil {
			return nil, fmt.Errorf("invalid item group move payload: %w", err)
		}
		return svc.moveItemToGroup(payload)
	case "collections.items.copy-to-group":
		var payload itemGroupTransferPayload
		if err := json.Unmarshal(params, &payload); err != nil {
			return nil, fmt.Errorf("invalid item group copy payload: %w", err)
		}
		return svc.copyItemToGroup(payload)
	case "collections.items.container.save":
		var payload struct {
			CategoryID  string   `json:"categoryId"`
			IDs         []string `json:"ids"`
			ContainerID string   `json:"containerId"`
		}
		if err := json.Unmarshal(params, &payload); err != nil {
			return nil, fmt.Errorf("invalid item container payload: %w", err)
		}
		return svc.saveCollectionItemContainer(payload.CategoryID, payload.IDs, payload.ContainerID)
	case "collections.items.import-candidates":
		return svc.readImportCandidates()
	case "collections.items.import":
		var payload importItemsPayload
		if err := json.Unmarshal(params, &payload); err != nil {
			return nil, fmt.Errorf("invalid import items payload: %w", err)
		}
		view, _, err := svc.importCollectionItems(payload.CategoryID, payload.GroupID, "", payload.Items, layoutTransferOptions{})
		return view, err
	default:
		return nil, fmt.Errorf("unknown method: %s", method)
	}
}

func (svc *service) dispatchContainerMethod(method string, params json.RawMessage) (any, error) {
	switch method {
	case "collections.containers.add":
		var payload containerPayload
		if err := json.Unmarshal(params, &payload); err != nil {
			return nil, fmt.Errorf("invalid container payload: %w", err)
		}
		return svc.addCollectionContainer(payload.CategoryID, payload.Container)
	case "collections.containers.update":
		var payload containerPayload
		if err := json.Unmarshal(params, &payload); err != nil {
			return nil, fmt.Errorf("invalid container payload: %w", err)
		}
		return svc.updateCollectionContainer(payload.CategoryID, payload.Container)
	case "collections.containers.remove":
		var payload removePayload
		if err := json.Unmarshal(params, &payload); err != nil {
			return nil, fmt.Errorf("invalid remove container payload: %w", err)
		}
		return svc.removeCollectionContainer(payload.CategoryID, payload.ID)
	case "collections.containers.create-from-items":
		var payload categoryCreateContainerFromItemsPayload
		if err := json.Unmarshal(params, &payload); err != nil {
			return nil, fmt.Errorf("invalid create container payload: %w", err)
		}
		return svc.createCollectionContainerFromItems(payload)
	case "collections.container.items.place":
		var payload categoryContainerItemsPlacement
		if err := json.Unmarshal(params, &payload); err != nil {
			return nil, fmt.Errorf("invalid container placement payload: %w", err)
		}
		return svc.placeCollectionContainerItems(payload)
	case "collections.container.item.extract-to-desktop":
		var payload categoryExtractContainerItemToDesktopPayload
		if err := json.Unmarshal(params, &payload); err != nil {
			return nil, fmt.Errorf("invalid container extraction payload: %w", err)
		}
		return svc.extractCollectionContainerItemToDesktop(payload)
	default:
		return nil, fmt.Errorf("unknown method: %s", method)
	}
}

func (svc *service) dispatchDesktopMethod(method string, params json.RawMessage) (any, error) {
	switch method {
	case "collections.desktop.wallpaper.deck":
		return svc.readDesktopWallpaperDeck()
	case "collections.desktop.layout.save":
		var payload categoryDesktopLayoutSavePayload
		if err := json.Unmarshal(params, &payload); err != nil {
			return nil, fmt.Errorf("invalid desktop layout payload: %w", err)
		}
		return svc.saveCollectionDesktopLayouts(payload)
	case "collections.desktop.wallpaper.save":
		var payload categoryWallpaperPayload
		if err := json.Unmarshal(params, &payload); err != nil {
			return nil, fmt.Errorf("invalid wallpaper payload: %w", err)
		}
		return svc.saveDesktopWallpaper(payload.CategoryID, payload.Wallpaper)
	case "collections.desktop.icon-layout.save":
		var payload categoryIconLayoutPayload
		if err := json.Unmarshal(params, &payload); err != nil {
			return nil, fmt.Errorf("invalid desktop icon layout payload: %w", err)
		}
		return svc.saveCollectionDesktopIconLayout(payload.CategoryID, payload.IconLayout)
	default:
		return nil, fmt.Errorf("unknown method: %s", method)
	}
}

func (svc *service) dispatchGroupMethod(method string, params json.RawMessage) (any, error) {
	switch method {
	case "collections.groups.add":
		var payload groupPayload
		if err := json.Unmarshal(params, &payload); err != nil {
			return nil, fmt.Errorf("invalid group payload: %w", err)
		}
		return svc.addCollectionGroup(payload.CategoryID, payload.Group)
	case "collections.groups.update":
		var payload groupPayload
		if err := json.Unmarshal(params, &payload); err != nil {
			return nil, fmt.Errorf("invalid group payload: %w", err)
		}
		return svc.updateCollectionGroup(payload.CategoryID, payload.Group)
	case "collections.groups.order.save":
		var payload groupOrderPayload
		if err := json.Unmarshal(params, &payload); err != nil {
			return nil, fmt.Errorf("invalid group order payload: %w", err)
		}
		return svc.saveCollectionGroupOrder(payload.CategoryID, payload.GroupOrder)
	case "collections.groups.remove":
		var payload groupRemovePayload
		if err := json.Unmarshal(params, &payload); err != nil {
			return nil, fmt.Errorf("invalid remove group payload: %w", err)
		}
		return svc.removeCollectionGroup(payload.CategoryID, payload.ID)
	default:
		return nil, fmt.Errorf("unknown method: %s", method)
	}
}

func writeReady(port int, services map[string]any) {
	ready := map[string]any{
		"type": "ready",
		"ipc": map[string]any{
			"mode":            "direct",
			"transport":       "local-websocket",
			"url":             fmt.Sprintf("ws://127.0.0.1:%d", port),
			"protocolVersion": 1,
		},
		"services": services,
	}
	line, _ := json.Marshal(ready)
	fmt.Println(string(line))
}
