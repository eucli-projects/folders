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
