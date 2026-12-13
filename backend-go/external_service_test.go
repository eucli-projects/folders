package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	control "fast-window-folders-control"
)

func reserveTestPort(t *testing.T) net.Listener {
	t.Helper()
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	return ln
}

func testSettings(t *testing.T) externalSettings {
	t.Helper()
	ln := reserveTestPort(t)
	port := ln.Addr().(*net.TCPAddr).Port
	if err := ln.Close(); err != nil {
		t.Fatal(err)
	}
	return externalSettings{Enabled: true, Port: port, Key: strings.Repeat("a", 32)}
}
func invokeExternal(t *testing.T, cfg externalSettings, path string, args control.Args, want int) control.Reply {
	t.Helper()
	verb := "GET"
	var body bytes.Buffer
	if args != nil {
		verb = "POST"
		if err := json.NewEncoder(&body).Encode(args); err != nil {
			t.Fatal(err)
		}
	}
	req, err := http.NewRequest(verb, fmt.Sprintf("http://127.0.0.1:%d/api/v1/%s", cfg.Port, path), &body)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+cfg.Key)
	res, err := (&http.Client{Timeout: 3 * time.Second}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var reply control.Reply
	if err := json.NewDecoder(res.Body).Decode(&reply); err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != want || reply.OK != (want == 200) {
		t.Fatalf("%s: HTTP %d want %d: %+v", path, res.StatusCode, want, reply)
	}
	return reply
}
func TestExternalLifecycle(t *testing.T) {
	svc := readyService(t)
	svc.startExternal()
	defer svc.external.stop()
	if s := svc.external.status(); s.Running || s.Settings.Enabled || s.Settings.Port != control.DefaultPort {
		t.Fatal("unexpected defaults")
	}
	cfg := testSettings(t)
	if err := svc.configureExternal(cfg, true); err != nil {
		t.Fatal(err)
	}
	invokeExternal(t, cfg, "health", nil, 200)
	rotated := cfg
	rotated.Key = strings.Repeat("b", 32)
	if err := svc.configureExternal(rotated, true); err != nil {
		t.Fatal(err)
	}
	invokeExternal(t, cfg, "health", nil, 401)
	invokeExternal(t, rotated, "health", nil, 200)
	busy := reserveTestPort(t)
	defer busy.Close()
	other := rotated
	other.Port = busy.Addr().(*net.TCPAddr).Port
	if err := svc.configureExternal(other, true); err == nil {
		t.Fatal("occupied port accepted")
	}
	invokeExternal(t, rotated, "health", nil, 200)
	svc.external.stop()
	svc.startExternal()
	invokeExternal(t, rotated, "health", nil, 200)
	rotated.Enabled = false
	if err := svc.configureExternal(rotated, true); err != nil {
		t.Fatal(err)
	}
	if svc.external.status().Running {
		t.Fatal("did not stop")
	}
}

func TestExternalCollectionWorkflow(t *testing.T) {
	svc := readyService(t)
	cfg := testSettings(t)
	if err := svc.configureExternal(cfg, false); err != nil {
		t.Fatal(err)
	}
	defer svc.external.stop()
	invokeExternal(t, cfg, "item/open", nil, 404)
	invokeExternal(t, cfg, "group/add", nil, 405)
	g := invokeExternal(t, cfg, "group/add", control.Args{"category": "all", "name": "项目"}, 200)
	item := invokeExternal(t, cfg, "item/add", control.Args{"category": "url", "group": "default", "name": "中文 文档", "url": "https://example.com/a?a=1&b=2"}, 200)
	if item.ID == "" || item.Version == g.Version {
		t.Fatal("missing identity")
	}
	invokeExternal(t, cfg, "item/update", control.Args{"category": "url", "id": item.ID, "name": "stale", "expected-version": g.Version}, 409)
	ref := invokeExternal(t, cfg, "all-view/add", control.Args{"group": g.ID, "source": "url", "id": item.ID}, 200)
	if ref.ID == "" || ref.ID == item.ID {
		t.Fatal("reference ID missing")
	}
	renamed := invokeExternal(t, cfg, "item/update", control.Args{"category": "url", "id": item.ID, "name": "更新", "expected-version": ref.Version}, 200)
	found := invokeExternal(t, cfg, "all-view/list?group="+g.ID, nil, 200)
	rows := found.Data.([]any)
	if len(rows) != 1 || rows[0].(map[string]any)["name"] != "更新" || found.Version != renamed.Version {
		t.Fatal(found)
	}
	invokeExternal(t, cfg, "all-view/remove", control.Args{"id": ref.ID, "expected-version": found.Version}, 200)
	invokeExternal(t, cfg, "item/get?category=url&id="+item.ID, nil, 200)
	invokeExternal(t, cfg, "item/remove", control.Args{"id": item.ID, "category": "url"}, 400)
	box := invokeExternal(t, cfg, "container/add", control.Args{"category": "url", "group": "default", "name": "夹"}, 200)
	put := invokeExternal(t, cfg, "container/put", control.Args{"category": "url", "id": box.ID, "item": item.ID, "expected-version": box.Version}, 200)
	invokeExternal(t, cfg, "container/extract", control.Args{"category": "url", "id": box.ID, "item": item.ID, "expected-version": put.Version}, 200)
}

func TestExternalErgonomicsAndBatchWorkflow(t *testing.T) {
	svc := readyService(t)
	cfg := testSettings(t)
	if err := svc.configureExternal(cfg, false); err != nil {
		t.Fatal(err)
	}
	defer svc.external.stop()

	// Create group and container, then add items directly into container by name.
	g := invokeExternal(t, cfg, "group/add", control.Args{"category": "url", "name": "资源"}, 200)
	box := invokeExternal(t, cfg, "container/add", control.Args{"category": "url", "group": "资源", "name": "教程"}, 200)
	it1 := invokeExternal(t, cfg, "item/add", control.Args{"category": "url", "group": "资源", "container": "教程", "name": "入门", "url": "https://example.com/start"}, 200)
	it2 := invokeExternal(t, cfg, "item/add", control.Args{"category": "url", "group": "资源", "name": "文档", "url": "https://example.com/docs"}, 200)

	// Optional --category on item/get, container/get, container/list, item/list.
	gotItem := invokeExternal(t, cfg, "item/get?id="+it1.ID, nil, 200)
	if gotItem.Category != "url" || gotItem.Data.(map[string]any)["containerName"] != "教程" || gotItem.Data.(map[string]any)["groupName"] != "资源" {
		t.Fatalf("unexpected enriched item: %+v", gotItem)
	}
	gotBox := invokeExternal(t, cfg, "container/get?id=教程", nil, 200)
	if gotBox.Category != "url" || len(gotBox.Data.(map[string]any)["items"].([]any)) != 1 {
		t.Fatalf("unexpected container get by name: %+v", gotBox)
	}
	// Filter item/list by container name and desktop-only (none).
	inBox := invokeExternal(t, cfg, "item/list?category=url&group=资源&container=教程", nil, 200)
	if len(inBox.Data.([]any)) != 1 {
		t.Fatalf("expected 1 item in container: %+v", inBox)
	}
	desktopOnly := invokeExternal(t, cfg, "item/list?category=url&group=资源&container=none", nil, 200)
	if len(desktopOnly.Data.([]any)) != 1 {
		t.Fatalf("expected 1 desktop item: %+v", desktopOnly)
	}
	// Search by container name and group name.
	searchBox := invokeExternal(t, cfg, "item/search?query=教程", nil, 200)
	if len(searchBox.Data.([]any)) != 1 {
		t.Fatalf("expected search to match container name: %+v", searchBox)
	}
	// 8-char version prefix accepted for Change ops; wrong prefix rejected with 409.
	shortVer := it2.Version[:8]
	putBatch := invokeExternal(t, cfg, "container/put", control.Args{"category": "url", "id": "教程", "item": it1.ID + "," + it2.ID, "expected-version": shortVer}, 200)
	invokeExternal(t, cfg, "container/extract", control.Args{"category": "url", "id": "教程", "item": it2.ID, "expected-version": "00000000"}, 409)
	extracted := invokeExternal(t, cfg, "container/extract", control.Args{"category": "url", "id": "教程", "item": it2.ID, "expected-version": putBatch.Version[:8]}, 200)

	// Reorder desktop entries inside 资源 (box + it2).
	reordered := invokeExternal(t, cfg, "item/reorder", control.Args{"category": "url", "group": "资源", "order": it2.ID + "," + box.ID, "expected-version": extracted.Version[:8]}, 200)

	// Copy entire group (with container 教程) to all-view without touching url.
	mirrored := invokeExternal(t, cfg, "all-view/copy-group", control.Args{"source": "url", "source-group": "资源"}, 200)
	mData := mirrored.Data.(map[string]any)
	if mData["containersCreated"].(float64) != 1 || mData["itemsAdded"].(float64) != 2 {
		t.Fatalf("unexpected copy-group reply: %+v", mirrored)
	}
	// Create another container directly in all-view, move container across groups in all-view.
	allBox := invokeExternal(t, cfg, "container/add", control.Args{"category": "all", "group": "资源", "name": "精选"}, 200)
	if allBox.ID == "" {
		t.Fatal("failed to add container in all")
	}
	movedBox := invokeExternal(t, cfg, "container/move", control.Args{"category": "all", "id": "精选", "group": "全部", "expected-version": allBox.Version[:8]}, 200)
	// Duplicate source item error is localized in Chinese.
	dup := invokeExternal(t, cfg, "all-view/add", control.Args{"group": "资源", "source": "url", "id": it1.ID}, 400)
	if !strings.Contains(dup.Error, "已存在同一来源收藏") {
		t.Fatalf("expected Chinese duplicate error, got: %s", dup.Error)
	}
	// Batch remove in all-view and verify url group/container untouched.
	refs := invokeExternal(t, cfg, "all-view/list?group=资源", nil, 200).Data.([]any)
	refIDs := []string{refs[0].(map[string]any)["id"].(string), refs[1].(map[string]any)["id"].(string)}
	invokeExternal(t, cfg, "all-view/remove", control.Args{"id": strings.Join(refIDs, ","), "expected-version": movedBox.Version[:8]}, 200)
	urlBoxAfter := invokeExternal(t, cfg, "container/get?category=url&id="+box.ID, nil, 200)
	if len(urlBoxAfter.Data.(map[string]any)["items"].([]any)) != 1 || g.ID == "" || reordered.Version == "" {
		t.Fatalf("source url modified unexpectedly: %+v", urlBoxAfter)
	}
}
