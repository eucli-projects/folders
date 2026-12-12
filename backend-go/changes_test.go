package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	control "fast-window-folders-control"
	"github.com/gorilla/websocket"
)

// Exercise desktop settings and change delivery over the same connection as normal UI requests.
func TestExternalChangeReachesDesktop(t *testing.T) {
	svc := readyService(t)
	svc.startExternal()
	defer svc.external.stop()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var upgrader websocket.Upgrader
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			t.Error(err)
			return
		}
		handleConnection(conn, svc)
	}))
	defer server.Close()
	ws, handshake, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http"), nil)
	if handshake != nil && handshake.Body != nil {
		defer handshake.Body.Close()
	}
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	if err := ws.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	rpc := func(method string, params any) any {
		t.Helper()
		if err := ws.WriteJSON(map[string]any{"id": method, "type": "request", "method": method, "params": params}); err != nil {
			t.Fatal(err)
		}
		var response responseFrame
		if err := ws.ReadJSON(&response); err != nil {
			t.Fatal(err)
		}
		if response.ID != method || !response.OK {
			t.Fatal("unexpected RPC response", method, response.Error)
		}
		return response.Result
	}
	cfg := testSettings(t)
	cfg.Key = rpc("external.generateKey", nil).(string)
	if svc.external.status().Running {
		t.Fatal("generating a key enabled the service")
	}
	rpc("external.save", cfg)
	if rpc("external.status", nil).(map[string]any)["running"] != true {
		t.Fatal("status did not reflect save")
	}
	group := invokeExternal(t, cfg, "group/add", control.Args{"category": "all", "name": "关联分组"}, 200)
	var event map[string]string
	if err := ws.ReadJSON(&event); err != nil {
		t.Fatal(err)
	}
	if event["type"] != "event" || event["event"] != "collections.changed" {
		t.Fatal(event)
	}
	view := rpc("collections.category.get", map[string]string{"categoryId": "all"}).(map[string]any)
	if !strings.Contains(fmt.Sprint(view["groups"]), group.ID) {
		t.Fatal("change event preceded persistence")
	}
}
