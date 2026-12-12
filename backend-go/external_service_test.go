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
