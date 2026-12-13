package command

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	control "fast-window-folders-control"
)

func invoke(t *testing.T, code int, stdin string, argv ...string) string {
	t.Helper()
	var out, stderr bytes.Buffer
	got := Run(argv, strings.NewReader(stdin), &out, &stderr)
	if got != code || (got == 0 && stderr.Len() != 0) || (got != 0 && out.Len() != 0) {
		t.Fatalf("code=%d want=%d, stdout=%s stderr=%s", got, code, &out, &stderr)
	}
	if code != 0 {
		return stderr.String()
	}
	return out.String()
}

func TestPortableConfigAndLocalCommands(t *testing.T) {
	path := filepath.Join(t.TempDir(), "连接", "folders.json")
	key := strings.Repeat("k", 32)
	for _, args := range [][]string{{"--help"}, {"--version"}, {"guide"}, {"guide", "group"}, {"config", "path", "--config", path}, {"item", "update", "--help"}} {
		if invoke(t, success, "", args...) == "" {
			t.Fatal("no output")
		}
	}
	result := invoke(t, 0, key+"\r\n", "--config", path, "config", "set", "--key-file", "-", "--port", "31005", "--json")
	if strings.Contains(result, key) || !strings.Contains(result, "31005") || !json.Valid([]byte(result)) {
		t.Fatal(result)
	}
	shown := invoke(t, 0, "", "config", "show", "--config", path)
	if strings.Contains(shown, key) || !strings.Contains(shown, "********") {
		t.Fatal(shown)
	}
	invoke(t, usageError, "", "config", "set", "--port", "0", "--config", path)
	invoke(t, 0, "", "config", "clear", "--config", path)
	data, err := os.ReadFile(path)
	if err != nil || bytes.Contains(data, []byte(key)) {
		t.Fatal("old key persisted")
	}
	invoke(t, environmentError, "", "health", "--config", path)
}

func TestCallAndOutput(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "settings.json")
	key := strings.Repeat("q", 32)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+key {
			t.Error("key mismatch")
		}
		switch r.URL.Path {
		case "/api/v1/item/add":
			var a control.Args
			if err := json.NewDecoder(r.Body).Decode(&a); err != nil || a["name"] != "名字 & 引号" || a["url"] != "https://example.com/?q=1&b=2" {
				t.Errorf("bad input %#v %v", a, err)
			}
			_ = json.NewEncoder(w).Encode(control.Reply{OK: true, Operation: "item/add", ID: "123", Version: "v1"})
		case "/api/v1/item/search":
			if r.URL.Query().Get("query") != "文 档" {
				t.Error("query mismatch")
			}
			w.WriteHeader(409)
			_ = json.NewEncoder(w).Encode(control.Reply{Operation: "item/search", Error: "业务拒绝"})
		default:
			t.Error("unknown request")
		}
	}))
	defer server.Close()
	port := strings.TrimPrefix(server.URL, "http://127.0.0.1:")
	base := []string{"--config", configPath, "--port", port, "--key", key, "--json"}
	name := filepath.Join(t.TempDir(), "name.txt")
	if err := os.WriteFile(name, []byte("\ufeff名字 & 引号\r\n"), 0600); err != nil {
		t.Fatal(err)
	}
	out := invoke(t, 0, "https://example.com/?q=1&b=2\n", append(base, "item", "add", "--category", "url", "--group", "default", "--name-file", name, "--url-file", "-")...)
	if !strings.Contains(out, "123") || !json.Valid([]byte(out)) {
		t.Fatal(out)
	}
	failure := invoke(t, operationError, "", append(base, "item", "search", "文 档")...)
	if !json.Valid([]byte(failure)) || !strings.Contains(failure, "业务拒绝") {
		t.Fatal(failure)
	}
	if _, err := os.Stat(configPath); !os.IsNotExist(err) {
		t.Fatal("temporary flags were persisted")
	}
	for _, args := range [][]string{{"item", "remove", "--id", "x", "--category", "url"}, {"item", "open"}, {"item", "add", "--category", "all", "--group", "default", "--url", "x"}, {"item", "search", "q", "--query", "q"}, {"group", "add", "--category", "all", "--name", "a", "--name", "b"}, {"health", "--host", "example.com"}} {
		failure = invoke(t, usageError, "", append(base, args...)...)
		if !json.Valid([]byte(failure)) || strings.Contains(failure, key) {
			t.Fatal(failure)
		}
	}
}

func TestShortFlagsTerminatorForceAndHumanOutput(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "settings.json")
	key := strings.Repeat("m", 32)
	var seenQueries []string
	var seenMoveVersion string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/category/list":
			_ = json.NewEncoder(w).Encode(control.Reply{OK: true, Operation: "category/list", Version: "abcdef1234567890", Data: []string{"all", "url", "file", "folder"}})
		case "/api/v1/item/search":
			q := r.URL.Query().Get("query")
			seenQueries = append(seenQueries, q)
			_ = json.NewEncoder(w).Encode(control.Reply{OK: true, Operation: "item/search", Version: "abcdef1234567890", Data: []map[string]any{
				{"id": "it1", "name": "演示", "groupId": "g1", "groupName": "资源", "containerId": "c1", "containerName": "教程", "target": map[string]any{"kind": "url", "url": "https://example.com"}},
			}})
		case "/api/v1/container/get":
			_ = json.NewEncoder(w).Encode(control.Reply{OK: true, Operation: "container/get", Category: "url", ID: "c1", Version: "abcdef1234567890", Data: map[string]any{
				"container": map[string]any{"id": "c1", "name": "教程", "categoryId": "url", "groupId": "g1", "groupName": "资源", "itemCount": 1},
				"items": []map[string]any{
					{"id": "it1", "name": "演示", "groupId": "g1", "groupName": "资源", "containerId": "c1", "containerName": "教程", "target": map[string]any{"kind": "url", "url": "https://example.com"}},
				},
			}})
		case "/api/v1/item/move":
			var a control.Args
			_ = json.NewDecoder(r.Body).Decode(&a)
			seenMoveVersion = a["expected-version"]
			_ = json.NewEncoder(w).Encode(control.Reply{OK: true, Operation: "item/move", Category: "url", ID: "it1,it2", Version: "nextver12345678", Data: map[string]any{"status": "saved", "count": 2}})
		case "/api/v1/all-view/copy-group":
			_ = json.NewEncoder(w).Encode(control.Reply{OK: true, Operation: "all-view/copy-group", Category: "all", ID: "g-all", Version: "nextver12345678", Data: map[string]any{
				"group": map[string]any{"id": "g-all", "name": "资源"}, "createdGroup": true, "containersCreated": 1, "containersReused": 0, "itemsAdded": 3, "itemsSkipped": 0,
			}})
		default:
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
	}))
	defer server.Close()
	port := strings.TrimPrefix(server.URL, "http://127.0.0.1:")
	base := []string{"--config", configPath, "--port", port, "--key", key}

	// guide <topic> --help works instead of returning unknown command.
	guideHelp := invoke(t, success, "", "guide", "group", "--help")
	if !strings.Contains(guideHelp, "all-view copy-group") {
		t.Fatalf("unexpected guide help: %s", guideHelp)
	}
	// item search --help mentions positional keyword.
	searchHelp := invoke(t, success, "", "item", "search", "--help")
	if !strings.Contains(searchHelp, "[<关键词> | --query <值>]") {
		t.Fatalf("search help missing positional usage: %s", searchHelp)
	}
	// -- terminator allows -api and --json as search terms without toggling JSON mode.
	out1 := invoke(t, success, "", append(base, "item", "search", "--", "-api")...)
	out2 := invoke(t, success, "", append(base, "item", "search", "--", "--json")...)
	if strings.HasPrefix(strings.TrimSpace(out2), "{") {
		t.Fatalf("-- --json unexpectedly enabled JSON output: %s", out2)
	}
	// Multi-word positional search.
	invoke(t, success, "", append(base, "item", "search", "ai", "3d")...)
	if len(seenQueries) != 3 || seenQueries[0] != "-api" || seenQueries[1] != "--json" || seenQueries[2] != "ai 3d" {
		t.Fatalf("unexpected queries: %#v", seenQueries)
	}
	// Human output displays groupName and containerName.
	if !strings.Contains(out1, "组:资源(g1)") || !strings.Contains(out1, "夹:教程(c1)") {
		t.Fatalf("missing group/container labels: %s", out1)
	}
	// container get renders structured Chinese view, not a raw JSON blob.
	boxOut := invoke(t, success, "", append(base, "container", "get", "-i", "教程")...)
	if strings.Contains(boxOut, `{"container":`) || !strings.Contains(boxOut, "收纳夹：教程 (c1)") || !strings.Contains(boxOut, "成员:1") {
		t.Fatalf("bad container get output: %s", boxOut)
	}
	// Short flags + --force fetches version automatically.
	moveOut := invoke(t, success, "", append(base, "item", "move", "-c", "url", "-i", "it1,it2", "-g", "资源", "-f")...)
	if seenMoveVersion != "abcdef1234567890" || !strings.Contains(moveOut, "共处理 2 条") {
		t.Fatalf("force move failed: ver=%s out=%s", seenMoveVersion, moveOut)
	}
	// --force + --expected-version together rejected.
	errOut := invoke(t, usageError, "", append(base, "item", "move", "-c", "url", "-i", "it1", "-g", "资源", "-f", "-e", "abcdef12")...)
	if strings.Contains(errOut, "  ：") || !strings.Contains(errOut, "不能同时指定 --force 和 --expected-version") {
		t.Fatalf("unexpected error output: %s", errOut)
	}
	// all-view copy-group human summary.
	cgOut := invoke(t, success, "", append(base, "all-view", "copy-group", "-s", "url", "--source-group", "资源")...)
	if !strings.Contains(cgOut, "目标分组：资源 (g-all) [新建]") || !strings.Contains(cgOut, "收纳夹：新建 1") {
		t.Fatalf("bad copy-group output: %s", cgOut)
	}
}
