//go:build integration

package main

import (
	"bytes"
	"encoding/json"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	control "fast-window-folders-control"
)

// Run the real CLI process against the real local HTTP handler and isolated collection data.
func TestCLIWithFolders(t *testing.T) {
	site := metadataFixture(t, nil, nil)
	svc := metadataService(t)
	cfg := testSettings(t)
	if err := svc.configureExternal(cfg, false); err != nil {
		t.Fatal(err)
	}
	defer svc.external.stop()
	configPath := filepath.Join(t.TempDir(), "config.json")
	call := func(args ...string) control.Reply {
		t.Helper()
		cmd := exec.Command("go", append([]string{"-C", "../cli", "run", "./cmd/folders-cli", "--config", configPath, "--json"}, args...)...)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		cmd.Stdin = strings.NewReader(cfg.Key)
		raw, err := cmd.Output()
		if err != nil {
			t.Fatalf("cli %v: %v %s", args, err, &stderr)
		}
		var reply control.Reply
		if err := json.Unmarshal(raw, &reply); err != nil || !reply.OK {
			t.Fatalf("%s: %v", raw, err)
		}
		return reply
	}
	call("config", "set", "--port", strconv.Itoa(cfg.Port), "--key-file", "-")
	call("health")
	g := call("group", "add", "--category", "all", "--name", "学习")
	x := call("item", "add", "--category", "url", "--group", "default", "--url", site.URL+"/doc?a=1&b=2")
	waitMetadata(t, svc)
	detail := call("item", "get", "--category", "url", "--id", x.ID).Data.(map[string]any)
	if detail["name"] != "示例文章 /doc" || detail["icon"] == nil {
		t.Fatal("CLI item did not receive metadata", detail)
	}
	ref := call("all-view", "add", "--group", g.ID, "--source", "url", "--id", x.ID)
	view, err := svc.readWorkspaceView("all")
	if err != nil || len(view.Items) != 1 || view.Items[0].GroupID != g.ID || view.Items[0].ID != ref.ID {
		t.Fatal(view, err)
	}
	moved := call("item", "move", "--category", "all", "--id", ref.ID, "--group", "default", "--expected-version", ref.Version)
	call("all-view", "remove", "--id", moved.ID, "--expected-version", moved.Version)
	call("item", "get", "--category", "url", "--id", x.ID)

	// New ergonomics: name addressing, direct container add, copy-group into all with container preserved, -f auto-version.
	call("group", "add", "-c", "url", "-n", "资源")
	call("container", "add", "-c", "url", "-g", "资源", "-n", "教程")
	inBox := call("item", "add", "-c", "url", "-g", "资源", "-k", "教程", "-n", "手册", "-u", site.URL+"/guide")
	waitMetadata(t, svc)
	mirrored := call("all-view", "copy-group", "-s", "url", "--source-group", "资源")
	allAfter, err := svc.readWorkspaceView("all")
	if err != nil || len(allAfter.Containers) != 1 || allAfter.Containers[0].Name != "教程" {
		t.Fatalf("copy-group did not preserve container in all: %+v %v", allAfter.Containers, err)
	}
	foundInAll := false
	for _, it := range allAfter.Items {
		if it.SourceItemID == inBox.ID && it.ContainerID == allAfter.Containers[0].ID {
			foundInAll = true
		}
	}
	if !foundInAll {
		t.Fatalf("mirrored item not placed in all-view container: %+v", allAfter.Items)
	}
	call("container", "rename", "-c", "all", "-g", "资源", "-i", "教程", "-n", "全部教程", "-f")
	srcAfter, err := svc.readWorkspaceView("url")
	if err != nil || len(srcAfter.Containers) != 1 || srcAfter.Containers[0].Name != "教程" || mirrored.ID == "" {
		t.Fatalf("source container unexpectedly modified: %+v %v", srcAfter.Containers, err)
	}
}
