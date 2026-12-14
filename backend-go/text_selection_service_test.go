package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func newTestTextSelectionServer(t *testing.T) (*service, *httptest.Server, string) {
	t.Helper()
	svc := &service{dataDir: t.TempDir()}
	if err := svc.ensureReady(); err != nil {
		t.Fatalf("ensureReady failed: %v", err)
	}
	token := "test-tsa-token"
	handler := newTextSelectionHTTPHandler(svc, token)
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	return svc, server, token
}

func doServiceJSONRequest(
	t *testing.T,
	ctx context.Context,
	method string,
	url string,
	token string,
	body any,
) (int, []byte) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal request body: %v", err)
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, url, reader)
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	req.Header.Set("X-FW-Protocol", textSelectionProtocolID)
	req.Header.Set("X-FW-Protocol-Version", textSelectionProtocolVersion)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("do request: %v", err)
	}
	defer resp.Body.Close()
	rawResp, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read response body: %v", err)
	}
	return resp.StatusCode, rawResp
}

func decodeServiceError(t *testing.T, raw []byte) textSelectionErrorBody {
	t.Helper()
	var envelope struct {
		Error textSelectionErrorBody `json:"error"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		t.Fatalf("decode error envelope %q: %v", string(raw), err)
	}
	if envelope.Error.Code == "" || strings.TrimSpace(envelope.Error.Message) == "" {
		t.Fatalf("error envelope missing code/message: %s", string(raw))
	}
	return envelope.Error
}

func TestTextSelectionAuthAndRoutingIsolation(t *testing.T) {
	_, server, token := newTestTextSelectionServer(t)
	base := server.URL + textSelectionBasePath

	t.Run("missing bearer token returns 401 UNAUTHORIZED", func(t *testing.T) {
		status, raw := doServiceJSONRequest(t, context.Background(), http.MethodGet, base+"/actions", "", nil)
		if status != http.StatusUnauthorized {
			t.Fatalf("want 401, got %d: %s", status, string(raw))
		}
		errBody := decodeServiceError(t, raw)
		if errBody.Code != "UNAUTHORIZED" {
			t.Fatalf("want UNAUTHORIZED, got %q", errBody.Code)
		}
	})

	t.Run("wrong bearer token returns 401 UNAUTHORIZED", func(t *testing.T) {
		status, raw := doServiceJSONRequest(t, context.Background(), http.MethodGet, base+"/actions", "wrong-token", nil)
		if status != http.StatusUnauthorized {
			t.Fatalf("want 401, got %d: %s", status, string(raw))
		}
		errBody := decodeServiceError(t, raw)
		if errBody.Code != "UNAUTHORIZED" {
			t.Fatalf("want UNAUTHORIZED, got %q", errBody.Code)
		}
	})

	t.Run("unknown routes and retired paths are rejected with 404", func(t *testing.T) {
		for _, badPath := range []string{"/control", "/capabilities", "/api/v1/health", textSelectionBasePath + "/unknown"} {
			status, raw := doServiceJSONRequest(t, context.Background(), http.MethodGet, server.URL+badPath, token, nil)
			if status != http.StatusNotFound {
				t.Fatalf("path %s: want 404, got %d: %s", badPath, status, string(raw))
			}
		}
	})

	t.Run("wrong HTTP methods are rejected with 405", func(t *testing.T) {
		cases := []struct {
			method string
			path   string
		}{
			{http.MethodPost, base + "/actions"},
			{http.MethodGet, base + "/options"},
			{http.MethodGet, base + "/execute"},
		}
		for _, tc := range cases {
			status, raw := doServiceJSONRequest(t, context.Background(), tc.method, tc.path, token, nil)
			if status != http.StatusMethodNotAllowed {
				t.Fatalf("%s %s: want 405, got %d: %s", tc.method, tc.path, status, string(raw))
			}
		}
	})
}

func TestTextSelectionActionsManifestSchema(t *testing.T) {
	_, server, token := newTestTextSelectionServer(t)
	base := server.URL + textSelectionBasePath

	status, raw := doServiceJSONRequest(t, context.Background(), http.MethodGet, base+"/actions", token, nil)
	if status != http.StatusOK {
		t.Fatalf("want 200, got %d: %s", status, string(raw))
	}

	var manifest textSelectionActionsResponse
	if err := json.Unmarshal(raw, &manifest); err != nil {
		t.Fatalf("decode actions manifest: %v", err)
	}
	if manifest.Protocol != "text-selection.actions" || manifest.Version != "1.0.0" {
		t.Fatalf("unexpected protocol/version: %+v", manifest)
	}
	if len(manifest.Actions) != 1 {
		t.Fatalf("want 1 action, got %d", len(manifest.Actions))
	}

	action := manifest.Actions[0]
	if action.ID != "add-collection" {
		t.Fatalf("want action id add-collection, got %q", action.ID)
	}
	if action.SelectionParam != "target" {
		t.Fatalf("want selectionParam target, got %q", action.SelectionParam)
	}

	paramsByName := map[string]textSelectionParameterDescriptor{}
	for _, param := range action.Parameters {
		paramsByName[param.Name] = param
	}

	targetParam, ok := paramsByName["target"]
	if !ok || targetParam.Type != "string" || !targetParam.Required {
		t.Fatalf("target parameter invalid: %+v", targetParam)
	}

	catParam, ok := paramsByName["categoryId"]
	if !ok || catParam.Type != "string" || !catParam.Required || catParam.ValueSource == nil || catParam.ValueSource.Kind != "static" {
		t.Fatalf("categoryId parameter invalid: %+v", catParam)
	}
	if len(catParam.ValueSource.Options) != 3 {
		t.Fatalf("want 3 category options, got %+v", catParam.ValueSource.Options)
	}

	groupParam, ok := paramsByName["groupId"]
	if !ok || groupParam.Type != "string" || !groupParam.Required || groupParam.ValueSource == nil || groupParam.ValueSource.Kind != "dynamic" {
		t.Fatalf("groupId parameter invalid: %+v", groupParam)
	}
	if len(groupParam.ValueSource.DependsOn) != 1 || groupParam.ValueSource.DependsOn[0] != "categoryId" {
		t.Fatalf("groupId must explicitly depend on [categoryId], got %+v", groupParam.ValueSource.DependsOn)
	}
}

func TestTextSelectionOptionsDependencyContract(t *testing.T) {
	svc, server, token := newTestTextSelectionServer(t)
	base := server.URL + textSelectionBasePath

	// Create distinct groups in url vs folder workspaces to verify strict per-category scoping.
	urlView, err := svc.addCollectionGroup("url", collectionGroup{ID: "research", Name: "研究资料"})
	if err != nil {
		t.Fatalf("create url group: %v", err)
	}
	urlGroupID := urlView.Groups[len(urlView.Groups)-1].ID

	folderView, err := svc.addCollectionGroup("folder", collectionGroup{ID: "projects", Name: "工程目录"})
	if err != nil {
		t.Fatalf("create folder group: %v", err)
	}
	folderGroupID := folderView.Groups[len(folderView.Groups)-1].ID

	t.Run("missing categoryId returns MISSING_DEPENDENCY and never queries groups", func(t *testing.T) {
		for _, args := range []map[string]any{{}, {"categoryId": ""}, {"categoryId": "   "}} {
			status, raw := doServiceJSONRequest(t, context.Background(), http.MethodPost, base+"/options", token, map[string]any{
				"actionId":  "add-collection",
				"parameter": "groupId",
				"arguments": args,
			})
			if status != http.StatusBadRequest {
				t.Fatalf("args=%v: want 400, got %d: %s", args, status, string(raw))
			}
			errBody := decodeServiceError(t, raw)
			if errBody.Code != "MISSING_DEPENDENCY" {
				t.Fatalf("args=%v: want MISSING_DEPENDENCY, got %q", args, errBody.Code)
			}
			if errBody.Fields["categoryId"] == "" {
				t.Fatalf("args=%v: expected fields.categoryId error detail", args)
			}
		}
	})

	t.Run("invalid categoryId returns INVALID_ARGUMENT", func(t *testing.T) {
		status, raw := doServiceJSONRequest(t, context.Background(), http.MethodPost, base+"/options", token, map[string]any{
			"actionId":  "add-collection",
			"parameter": "groupId",
			"arguments": map[string]any{"categoryId": "all"},
		})
		if status != http.StatusBadRequest {
			t.Fatalf("want 400, got %d: %s", status, string(raw))
		}
		errBody := decodeServiceError(t, raw)
		if errBody.Code != "INVALID_ARGUMENT" {
			t.Fatalf("want INVALID_ARGUMENT, got %q", errBody.Code)
		}
	})

	t.Run("valid categoryId returns only that category groups", func(t *testing.T) {
		status, raw := doServiceJSONRequest(t, context.Background(), http.MethodPost, base+"/options", token, map[string]any{
			"actionId":  "add-collection",
			"parameter": "groupId",
			"arguments": map[string]any{"categoryId": "url"},
		})
		if status != http.StatusOK {
			t.Fatalf("want 200, got %d: %s", status, string(raw))
		}
		var body textSelectionOptionsResponse
		if err := json.Unmarshal(raw, &body); err != nil {
			t.Fatalf("decode options: %v", err)
		}
		hasURLGroup := false
		hasFolderGroup := false
		for _, opt := range body.Options {
			if opt.Value == urlGroupID {
				hasURLGroup = true
			}
			if opt.Value == folderGroupID {
				hasFolderGroup = true
			}
		}
		if !hasURLGroup || hasFolderGroup {
			t.Fatalf("url options mismatch: %+v", body.Options)
		}
	})

	t.Run("non-dynamic parameter returns OPTIONS_NOT_DYNAMIC", func(t *testing.T) {
		status, raw := doServiceJSONRequest(t, context.Background(), http.MethodPost, base+"/options", token, map[string]any{
			"actionId":  "add-collection",
			"parameter": "categoryId",
			"arguments": map[string]any{},
		})
		if status != http.StatusBadRequest {
			t.Fatalf("want 400, got %d: %s", status, string(raw))
		}
		if errBody := decodeServiceError(t, raw); errBody.Code != "OPTIONS_NOT_DYNAMIC" {
			t.Fatalf("want OPTIONS_NOT_DYNAMIC, got %q", errBody.Code)
		}
	})

	t.Run("unknown action or parameter returns 404", func(t *testing.T) {
		status, raw := doServiceJSONRequest(t, context.Background(), http.MethodPost, base+"/options", token, map[string]any{
			"actionId":  "unknown-action",
			"parameter": "groupId",
		})
		if status != http.StatusNotFound || decodeServiceError(t, raw).Code != "ACTION_NOT_FOUND" {
			t.Fatalf("want 404 ACTION_NOT_FOUND, got %d %s", status, string(raw))
		}

		status, raw = doServiceJSONRequest(t, context.Background(), http.MethodPost, base+"/options", token, map[string]any{
			"actionId":  "add-collection",
			"parameter": "unknownParam",
		})
		if status != http.StatusNotFound || decodeServiceError(t, raw).Code != "PARAMETER_NOT_FOUND" {
			t.Fatalf("want 404 PARAMETER_NOT_FOUND, got %d %s", status, string(raw))
		}
	})
}

func TestTextSelectionExecuteAddCollectionAndValidation(t *testing.T) {
	svc, server, token := newTestTextSelectionServer(t)
	base := server.URL + textSelectionBasePath

	urlView, err := svc.addCollectionGroup("url", collectionGroup{ID: "tech-docs", Name: "技术文档"})
	if err != nil {
		t.Fatalf("create url group: %v", err)
	}
	urlGroupID := urlView.Groups[len(urlView.Groups)-1].ID

	// Pre-populate an existing item to guarantee user data is never cleared or overwritten.
	if _, err := svc.addItemInput("folder", collectionItemInput{
		Target:  collectionTarget{Kind: "folder", Path: `C:\existing-folder`},
		GroupID: defaultGroupID,
	}); err != nil {
		t.Fatalf("seed existing item: %v", err)
	}

	wsServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var upgrader websocket.Upgrader
		conn, upgradeErr := upgrader.Upgrade(w, r, nil)
		if upgradeErr != nil {
			t.Error(upgradeErr)
			return
		}
		handleConnection(conn, svc)
	}))
	defer wsServer.Close()
	wsConn, handshake, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(wsServer.URL, "http"), nil)
	if handshake != nil && handshake.Body != nil {
		defer handshake.Body.Close()
	}
	if err != nil {
		t.Fatalf("dial ws for change event check: %v", err)
	}
	defer wsConn.Close()
	if err := wsConn.SetReadDeadline(time.Now().Add(3 * time.Second)); err != nil {
		t.Fatalf("set ws read deadline: %v", err)
	}

	t.Run("adds URL item, returns completed status + data + text, and publishes change event", func(t *testing.T) {
		status, raw := doServiceJSONRequest(t, context.Background(), http.MethodPost, base+"/execute", token, map[string]any{
			"actionId": "add-collection",
			"arguments": map[string]any{
				"target":     "https://example.com/guide",
				"categoryId": "url",
				"groupId":    urlGroupID,
			},
			"requestId": "req-test-1",
		})
		if status != http.StatusOK {
			t.Fatalf("want 200, got %d: %s", status, string(raw))
		}
		var result textSelectionExecuteResponse
		if err := json.Unmarshal(raw, &result); err != nil {
			t.Fatalf("decode execute response: %v", err)
		}
		if result.Status != "completed" {
			t.Fatalf("want status completed, got %q", result.Status)
		}
		if !strings.Contains(result.Text, "网址") || !strings.Contains(result.Text, "技术文档") {
			t.Fatalf("unexpected text: %q", result.Text)
		}
		dataMap, ok := result.Data.(map[string]any)
		if !ok || dataMap["categoryId"] != "url" || dataMap["groupId"] != urlGroupID || dataMap["itemId"] == "" {
			t.Fatalf("unexpected structured data: %+v", result.Data)
		}

		var event map[string]string
		if err := wsConn.ReadJSON(&event); err != nil {
			t.Fatalf("expected collections.changed notification after adding favorite: %v", err)
		}
		if event["type"] != "event" || event["event"] != "collections.changed" {
			t.Fatalf("unexpected ws event: %+v", event)
		}

		doc, err := svc.readCollections()
		if err != nil {
			t.Fatalf("readCollections: %v", err)
		}
		folderWS, _, _ := workspaceByID(doc, "folder")
		if len(folderWS.Items) != 1 || folderWS.Items[0].Target.Path != `C:\existing-folder` {
			t.Fatalf("existing folder items must be preserved, got %+v", folderWS.Items)
		}
		urlWS, _, _ := workspaceByID(doc, "url")
		if len(urlWS.Items) != 1 || urlWS.Items[0].Target.URL != "https://example.com/guide" || urlWS.Items[0].GroupID != urlGroupID {
			t.Fatalf("new url item not persisted properly: %+v", urlWS.Items)
		}
	})

	t.Run("adds folder and file items cleanly", func(t *testing.T) {
		for _, tc := range []struct {
			category string
			target   string
		}{
			{"folder", `D:\projects\alpha`},
			{"file", `D:\projects\alpha\notes.txt`},
		} {
			status, raw := doServiceJSONRequest(t, context.Background(), http.MethodPost, base+"/execute", token, map[string]any{
				"actionId": "add-collection",
				"arguments": map[string]any{
					"target":     tc.target,
					"categoryId": tc.category,
					"groupId":    defaultGroupID,
				},
			})
			if status != http.StatusOK {
				t.Fatalf("category %s: want 200, got %d: %s", tc.category, status, string(raw))
			}
		}
	})

	t.Run("rejects stale cross-category groupId without falling back to default", func(t *testing.T) {
		status, raw := doServiceJSONRequest(t, context.Background(), http.MethodPost, base+"/execute", token, map[string]any{
			"actionId": "add-collection",
			"arguments": map[string]any{
				"target":     `D:\projects\beta`,
				"categoryId": "folder",
				"groupId":    urlGroupID,
			},
		})
		if status != http.StatusBadRequest && status != http.StatusNotFound {
			t.Fatalf("want 400/404 for cross-category groupId, got %d: %s", status, string(raw))
		}
		errBody := decodeServiceError(t, raw)
		if errBody.Code != "GROUP_NOT_FOUND" && errBody.Code != "INVALID_ARGUMENT" {
			t.Fatalf("unexpected error code: %q", errBody.Code)
		}
	})

	t.Run("rejects invalid URL, empty target, and missing arguments with field details", func(t *testing.T) {
		invalidCases := []struct {
			name  string
			args  map[string]any
			field string
		}{
			{"invalid url", map[string]any{"target": "not-a-url", "categoryId": "url", "groupId": defaultGroupID}, "target"},
			{"empty target", map[string]any{"target": "   ", "categoryId": "folder", "groupId": defaultGroupID}, "target"},
			{"bad category", map[string]any{"target": `C:\a`, "categoryId": "bogus", "groupId": defaultGroupID}, "categoryId"},
			{"missing group", map[string]any{"target": `C:\a`, "categoryId": "folder"}, "groupId"},
		}
		for _, tc := range invalidCases {
			status, raw := doServiceJSONRequest(t, context.Background(), http.MethodPost, base+"/execute", token, map[string]any{
				"actionId":  "add-collection",
				"arguments": tc.args,
			})
			if status != http.StatusBadRequest {
				t.Fatalf("%s: want 400, got %d: %s", tc.name, status, string(raw))
			}
			errBody := decodeServiceError(t, raw)
			if errBody.Code != "INVALID_ARGUMENT" {
				t.Fatalf("%s: want INVALID_ARGUMENT, got %q", tc.name, errBody.Code)
			}
			if errBody.Fields[tc.field] == "" {
				t.Fatalf("%s: expected error.fields[%q], got %+v", tc.name, tc.field, errBody.Fields)
			}
		}
	})

	t.Run("cancelled context aborts execution without persisting", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		_, err := executeTextSelectionAddCollection(ctx, svc, map[string]any{
			"target":     "https://cancelled.example.com",
			"categoryId": "url",
			"groupId":    defaultGroupID,
		})
		if err == nil {
			t.Fatalf("expected error on cancelled context")
		}
	})
}

func TestTextSelectionOutputSchemaAndDataConformance(t *testing.T) {
	_, server, token := newTestTextSelectionServer(t)
	base := server.URL + textSelectionBasePath

	status, raw := doServiceJSONRequest(t, context.Background(), http.MethodGet, base+"/actions", token, nil)
	if status != http.StatusOK {
		t.Fatalf("want 200, got %d: %s", status, string(raw))
	}

	var manifest struct {
		Actions []struct {
			ID     string `json:"id"`
			Output struct {
				HasData      bool           `json:"hasData"`
				TextOptional bool           `json:"textOptional"`
				Schema       map[string]any `json:"schema"`
			} `json:"output"`
		} `json:"actions"`
	}
	if err := json.Unmarshal(raw, &manifest); err != nil {
		t.Fatalf("decode manifest: %v", err)
	}
	if len(manifest.Actions) != 1 || !manifest.Actions[0].Output.HasData {
		t.Fatalf("expected add-collection with hasData=true, got %+v", manifest)
	}
	schema := manifest.Actions[0].Output.Schema
	if schema == nil || schema["type"] != "object" {
		t.Fatalf("output.schema must declare type=object, got %+v", schema)
	}
	props, ok := schema["properties"].(map[string]any)
	if !ok {
		t.Fatalf("output.schema.properties must be an object, got %+v", schema["properties"])
	}
	requiredList, ok := schema["required"].([]any)
	if !ok || len(requiredList) < 5 {
		t.Fatalf("output.schema.required must list all required output fields, got %+v", schema["required"])
	}
	for _, key := range []string{"itemId", "name", "categoryId", "groupId", "target"} {
		if _, exists := props[key]; !exists {
			t.Fatalf("output.schema.properties missing %q", key)
		}
	}

	// Execute across url, folder, file and assert every returned data payload contains every required field.
	for _, tc := range []struct {
		category string
		target   string
	}{
		{"url", "https://schema-check.example.com"},
		{"folder", `D:\schema-folder`},
		{"file", `D:\schema-folder\doc.md`},
	} {
		execStatus, execRaw := doServiceJSONRequest(t, context.Background(), http.MethodPost, base+"/execute", token, map[string]any{
			"actionId": "add-collection",
			"arguments": map[string]any{
				"target":     tc.target,
				"categoryId": tc.category,
				"groupId":    defaultGroupID,
			},
		})
		if execStatus != http.StatusOK {
			t.Fatalf("execute %s failed (%d): %s", tc.category, execStatus, string(execRaw))
		}
		var resp struct {
			Status string         `json:"status"`
			Data   map[string]any `json:"data"`
		}
		if err := json.Unmarshal(execRaw, &resp); err != nil {
			t.Fatalf("decode execute response: %v", err)
		}
		for _, reqField := range requiredList {
			fieldName := reqField.(string)
			val, exists := resp.Data[fieldName]
			if !exists || val == nil {
				t.Fatalf("category %s response data missing required schema field %q: %+v", tc.category, fieldName, resp.Data)
			}
		}
		targetObj, ok := resp.Data["target"].(map[string]any)
		if !ok || targetObj["kind"] != tc.category {
			t.Fatalf("category %s target object does not match schema: %+v", tc.category, resp.Data["target"])
		}
	}
}

func TestTextSelectionDynamicOptionsSearchAndPagination(t *testing.T) {
	svc, server, token := newTestTextSelectionServer(t)
	base := server.URL + textSelectionBasePath

	// Create 4 additional groups under url workspace (total = 5 with default).
	for idx, name := range []string{"Alpha 文档", "Beta 工具", "Gamma 文档", "Delta 设计"} {
		if _, err := svc.addCollectionGroup("url", collectionGroup{
			ID:   fmt.Sprintf("custom-group-%d", idx+1),
			Name: name,
		}); err != nil {
			t.Fatalf("addCollectionGroup %s: %v", name, err)
		}
	}

	t.Run("manifest advertises search and pagination on groupId", func(t *testing.T) {
		status, raw := doServiceJSONRequest(t, context.Background(), http.MethodGet, base+"/actions", token, nil)
		if status != http.StatusOK {
			t.Fatalf("want 200, got %d", status)
		}
		var manifest textSelectionActionsResponse
		if err := json.Unmarshal(raw, &manifest); err != nil {
			t.Fatalf("decode manifest: %v", err)
		}
		var groupParam *textSelectionParameterDescriptor
		for i := range manifest.Actions[0].Parameters {
			if manifest.Actions[0].Parameters[i].Name == "groupId" {
				groupParam = &manifest.Actions[0].Parameters[i]
				break
			}
		}
		if groupParam == nil || groupParam.ValueSource == nil || !groupParam.ValueSource.SupportsSearch || !groupParam.ValueSource.SupportsPagination {
			t.Fatalf("groupId must advertise supportsSearch=true and supportsPagination=true: %+v", groupParam)
		}
	})

	t.Run("paginates through all groups using limit and cursor without duplicates", func(t *testing.T) {
		var collected []string
		var cursor *string
		pages := 0
		for {
			pages++
			body := map[string]any{
				"actionId":  "add-collection",
				"parameter": "groupId",
				"arguments": map[string]any{"categoryId": "url"},
				"limit":     2,
			}
			if cursor != nil {
				body["cursor"] = *cursor
			}
			status, raw := doServiceJSONRequest(t, context.Background(), http.MethodPost, base+"/options", token, body)
			if status != http.StatusOK {
				t.Fatalf("page %d: want 200, got %d: %s", pages, status, string(raw))
			}
			var page textSelectionOptionsResponse
			if err := json.Unmarshal(raw, &page); err != nil {
				t.Fatalf("decode page %d: %v", pages, err)
			}
			for _, item := range page.Options {
				collected = append(collected, item.Label)
			}
			if !page.HasMore {
				if page.NextCursor != nil {
					t.Fatalf("last page should have nil nextCursor, got %q", *page.NextCursor)
				}
				break
			}
			if page.NextCursor == nil || strings.TrimSpace(*page.NextCursor) == "" {
				t.Fatalf("page %d hasMore=true must provide non-empty nextCursor", pages)
			}
			cursor = page.NextCursor
			if pages > 10 {
				t.Fatalf("pagination did not terminate")
			}
		}
		if pages != 3 {
			t.Fatalf("want 3 pages for 5 groups with limit=2, got %d (items=%v)", pages, collected)
		}
		if len(collected) != 5 {
			t.Fatalf("want 5 total groups, got %d: %v", len(collected), collected)
		}
	})

	t.Run("filters options by search keyword and paginates filtered result", func(t *testing.T) {
		status, raw := doServiceJSONRequest(t, context.Background(), http.MethodPost, base+"/options", token, map[string]any{
			"actionId":  "add-collection",
			"parameter": "groupId",
			"arguments": map[string]any{"categoryId": "url"},
			"search":    "文档",
			"limit":     1,
		})
		if status != http.StatusOK {
			t.Fatalf("want 200, got %d: %s", status, string(raw))
		}
		var page1 textSelectionOptionsResponse
		if err := json.Unmarshal(raw, &page1); err != nil {
			t.Fatalf("decode search page1: %v", err)
		}
		if len(page1.Options) != 1 || !page1.HasMore || page1.NextCursor == nil {
			t.Fatalf("expected 1 option with hasMore=true, got %+v", page1)
		}

		status2, raw2 := doServiceJSONRequest(t, context.Background(), http.MethodPost, base+"/options", token, map[string]any{
			"actionId":  "add-collection",
			"parameter": "groupId",
			"arguments": map[string]any{"categoryId": "url"},
			"search":    "文档",
			"cursor":    *page1.NextCursor,
			"limit":     1,
		})
		if status2 != http.StatusOK {
			t.Fatalf("want 200 on search page2, got %d: %s", status2, string(raw2))
		}
		var page2 textSelectionOptionsResponse
		if err := json.Unmarshal(raw2, &page2); err != nil {
			t.Fatalf("decode search page2: %v", err)
		}
		if len(page2.Options) != 1 || page2.HasMore {
			t.Fatalf("expected 1 final option with hasMore=false, got %+v", page2)
		}
	})

	t.Run("rejects invalid cursor or non-positive limit with 400 INVALID_ARGUMENT", func(t *testing.T) {
		for _, body := range []map[string]any{
			{"actionId": "add-collection", "parameter": "groupId", "arguments": map[string]any{"categoryId": "url"}, "limit": 0},
			{"actionId": "add-collection", "parameter": "groupId", "arguments": map[string]any{"categoryId": "url"}, "cursor": "bad-cursor"},
		} {
			status, raw := doServiceJSONRequest(t, context.Background(), http.MethodPost, base+"/options", token, body)
			if status != http.StatusBadRequest {
				t.Fatalf("want 400, got %d: %s", status, string(raw))
			}
			errBody := decodeServiceError(t, raw)
			if errBody.Code != "INVALID_ARGUMENT" {
				t.Fatalf("want INVALID_ARGUMENT, got %q", errBody.Code)
			}
		}
	})
}
