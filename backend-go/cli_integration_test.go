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

	// Layout coordinates end-to-end via real CLI process: single, batch, swap, coord query, copy-group whitespace preservation, export -o, restore --file.
	deskItem := call("item", "add", "-c", "url", "-g", "资源", "-n", "桌面站", "-u", site.URL+"/desk", "-x", "3", "-y", "2")
	waitMetadata(t, svc)
	call("layout", "set", "-c", "url", "-g", "资源", "-i", "教程", "-x", "1", "-y", "1", "-f")
	call("layout", "set", "-c", "url", "-i", inBox.ID, "-x", "2", "-y", "0", "-f")
	// Re-copy into a fresh all-view group and verify sparse coords & whitespace are preserved!
	call("all-view", "copy-group", "-s", "url", "--source-group", "资源", "--name", "带坐标镜像")
	allMirrored, err := svc.readWorkspaceView("all")
	if err != nil {
		t.Fatal(err)
	}
	var mirroredDeskOK, mirroredBoxOK, mirroredMemberOK bool
	for _, c := range allMirrored.Containers {
		if c.Name == "教程" && c.Layout != nil && c.Layout.X == 1 && c.Layout.Y == 1 {
			mirroredBoxOK = true
		}
	}
	for _, it := range allMirrored.Items {
		if it.SourceItemID == deskItem.ID && it.Layout != nil && it.Layout.X == 3 && it.Layout.Y == 2 {
			mirroredDeskOK = true
		}
		if it.SourceItemID == inBox.ID && it.ContainerLayout != nil && it.ContainerLayout.X == 2 && it.ContainerLayout.Y == 0 {
			mirroredMemberOK = true
		}
	}
	if !mirroredBoxOK || !mirroredDeskOK || !mirroredMemberOK {
		t.Fatalf("copy-group did not preserve all coords via CLI: box=%v desk=%v member=%v", mirroredBoxOK, mirroredDeskOK, mirroredMemberOK)
	}
	// Coordinate occupancy lookup & swap.
	occ := call("layout", "get", "-c", "url", "-g", "资源", "-x", "3", "-y", "2").Data.(map[string]any)
	if occ["occupied"] != true || occ["entry"].(map[string]any)["id"] != deskItem.ID {
		t.Fatalf("unexpected CLI coord lookup: %+v", occ)
	}
	snapshotPath := filepath.Join(t.TempDir(), "layout-backup.json")
	call("layout", "export", "-c", "url", "-g", "资源", "-o", snapshotPath)
	call("layout", "swap", "-c", "url", "-g", "资源", "--a", deskItem.ID, "--b", "教程", "-f")
	keepItem := call("item", "add", "-c", "url", "-g", "资源", "-n", "未提及项", "-u", site.URL+"/keep", "-x", "7", "-y", "0")
	waitMetadata(t, svc)
	call("layout", "restore", "--file", snapshotPath, "-f")
	urlFinal, err := svc.readWorkspaceView("url")
	if err != nil {
		t.Fatal(err)
	}
	if l := itemByID(urlFinal, deskItem.ID).Layout; l == nil || l.X != 3 || l.Y != 2 {
		t.Fatalf("CLI layout restore did not restore deskItem to (3,2): %+v", l)
	}
	if l := itemByID(urlFinal, keepItem.ID).Layout; l == nil || l.X != 7 || l.Y != 0 {
		t.Fatalf("CLI layout restore moved unmentioned item: %+v", l)
	}
}
