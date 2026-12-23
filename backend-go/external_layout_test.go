package main

import (
	"encoding/json"
	"strings"
	"testing"

	control "fast-window-folders-control"
)

func TestExternalLayoutSingleBatchSwapAndConflicts(t *testing.T) {
	svc := readyService(t)
	cfg := testSettings(t)
	if err := svc.configureExternal(cfg, false); err != nil {
		t.Fatal(err)
	}
	defer svc.external.stop()

	// Create items and container across folder, url, file, and all.
	folderA := invokeExternal(t, cfg, "item/add", control.Args{"category": "folder", "group": "default", "name": "目录甲", "path": "E:/A", "x": "0", "y": "0"}, 200)
	folderB := invokeExternal(t, cfg, "item/add", control.Args{"category": "folder", "group": "default", "name": "目录乙", "path": "E:/B", "x": "2", "y": "0"}, 200)
	folderC := invokeExternal(t, cfg, "item/add", control.Args{"category": "folder", "group": "default", "name": "目录丙", "path": "E:/C"}, 200)
	fileA := invokeExternal(t, cfg, "item/add", control.Args{"category": "file", "group": "default", "name": "文件甲", "path": "E:/f.txt", "x": "1", "y": "2"}, 200)
	box := invokeExternal(t, cfg, "container/add", control.Args{"category": "folder", "group": "default", "name": "工具夹", "x": "4", "y": "1"}, 200)
	inBox1 := invokeExternal(t, cfg, "item/add", control.Args{"category": "folder", "group": "default", "container": box.ID, "name": "夹内甲", "path": "E:/in1", "x": "0", "y": "0"}, 200)
	inBox2 := invokeExternal(t, cfg, "item/add", control.Args{"category": "folder", "group": "default", "container": box.ID, "name": "夹内乙", "path": "E:/in2", "x": "2", "y": "1"}, 200)

	// Verify item/add and container/add reject occupied slots with default on-conflict=error.
	invokeExternal(t, cfg, "item/add", control.Args{"category": "folder", "group": "default", "name": "冲突项", "path": "E:/dup", "x": "0", "y": "0"}, 400)
	invokeExternal(t, cfg, "container/add", control.Args{"category": "folder", "group": "default", "name": "冲突夹", "x": "4", "y": "1"}, 400)

	// Coordinate query: occupied vs empty.
	occ := invokeExternal(t, cfg, "layout/get?category=folder&group=default&x=4&y=1", nil, 200).Data.(map[string]any)
	if occ["occupied"] != true || occ["entry"].(map[string]any)["id"] != box.ID {
		t.Fatalf("expected container at (4,1), got %+v", occ)
	}
	empty := invokeExternal(t, cfg, "layout/get?category=folder&group=default&x=3&y=3", nil, 200).Data.(map[string]any)
	if empty["occupied"] != false || empty["entry"] != nil {
		t.Fatalf("expected empty slot at (3,3), got %+v", empty)
	}
	// Cross-category single-ID coordinate query without --category.
	fileLoc := invokeExternal(t, cfg, "layout/get?id="+fileA.ID, nil, 200).Data.(map[string]any)
	if fileLoc["categoryId"] != "file" || fileLoc["layout"].(map[string]any)["y"].(float64) != 2 {
		t.Fatalf("unexpected file coord lookup: %+v", fileLoc)
	}

	// Single positioning on container member (auto-resolves container by item ID) + bounds check.
	ver := inBox2.Version
	invokeExternal(t, cfg, "layout/set", control.Args{"category": "folder", "id": inBox2.ID, "x": "-1", "y": "0", "expected-version": ver}, 400)
	invokeExternal(t, cfg, "layout/set", control.Args{"category": "folder", "id": inBox2.ID, "x": "0", "y": "2001", "expected-version": ver}, 400)
	// Occupancy conflict inside container rejected by default.
	invokeExternal(t, cfg, "layout/set", control.Args{"category": "folder", "id": inBox2.ID, "x": "0", "y": "0", "expected-version": ver}, 400)
	// Swap conflict inside container works atomically!
	swappedInBox := invokeExternal(t, cfg, "layout/set", control.Args{"category": "folder", "id": inBox2.ID, "x": "0", "y": "0", "on-conflict": "swap", "expected-version": ver}, 200)
	ver = swappedInBox.Version
	view, err := svc.readWorkspaceView("folder")
	if err != nil {
		t.Fatal(err)
	}
	if cl := containerLayoutByItem(view, inBox2.ID); cl == nil || cl.X != 0 || cl.Y != 0 {
		t.Fatalf("inBox2 not moved to (0,0): %+v", cl)
	}
	if cl := containerLayoutByItem(view, inBox1.ID); cl == nil || cl.X != 2 || cl.Y != 1 {
		t.Fatalf("inBox1 not swapped to (2,1): %+v", cl)
	}

	// Batch positioning: atomic rejection when second entry collides or is out-of-bounds -> first entry MUST NOT change!
	invokeExternal(t, cfg, "layout/set", control.Args{
		"category": "folder", "group": "default",
		"items":            folderA.ID + "=5:5," + folderB.ID + "=4:1", // (4,1) occupied by box
		"expected-version": ver,
	}, 400)
	invokeExternal(t, cfg, "layout/set", control.Args{
		"category": "folder", "group": "default",
		"items":            folderA.ID + "=5:5," + folderB.ID + "=5:5", // internal duplicate coord
		"expected-version": ver,
	}, 400)
	invokeExternal(t, cfg, "layout/set", control.Args{
		"category": "folder", "group": "default",
		"items":            folderA.ID + "=5:5," + folderB.ID + "=9999:0", // out-of-bounds
		"expected-version": ver,
	}, 400)
	view, _ = svc.readWorkspaceView("folder")
	if l := itemByID(view, folderA.ID).Layout; l == nil || l.X != 0 || l.Y != 0 {
		t.Fatalf("atomic rollback failed, folderA mutated: %+v", l)
	}

	// Batch positioning: simultaneous permutation (A <-> B) + container move, leaving folderC unpositioned!
	batchReply := invokeExternal(t, cfg, "layout/set", control.Args{
		"category": "folder", "group": "default",
		"items":            folderA.ID + "=2:0," + folderB.ID + "=0:0,container:" + box.ID + "=3:2",
		"expected-version": ver,
	}, 200)
	ver = batchReply.Version
	view, _ = svc.readWorkspaceView("folder")
	if l := itemByID(view, folderA.ID).Layout; l == nil || l.X != 2 || l.Y != 0 {
		t.Fatalf("batch folderA wrong: %+v", l)
	}
	if l := itemByID(view, folderB.ID).Layout; l == nil || l.X != 0 || l.Y != 0 {
		t.Fatalf("batch folderB wrong: %+v", l)
	}
	if l := itemByID(view, folderC.ID).Layout; l != nil {
		t.Fatalf("unmentioned folderC unexpectedly positioned: %+v", l)
	}
	if view.Containers[0].Layout == nil || view.Containers[0].Layout.X != 3 || view.Containers[0].Layout.Y != 2 {
		t.Fatalf("batch container wrong: %+v", view.Containers[0].Layout)
	}

	// layout/swap between desktop item and desktop container; reject cross-surface swap (desktop vs inside container).
	invokeExternal(t, cfg, "layout/swap", control.Args{"category": "folder", "a": folderA.ID, "b": inBox1.ID, "expected-version": ver}, 400)
	swapReply := invokeExternal(t, cfg, "layout/swap", control.Args{"category": "folder", "group": "default", "a": folderA.ID, "b": box.ID, "expected-version": ver}, 200)
	ver = swapReply.Version
	view, _ = svc.readWorkspaceView("folder")
	if l := itemByID(view, folderA.ID).Layout; l == nil || l.X != 3 || l.Y != 2 {
		t.Fatalf("swapped folderA wrong: %+v", l)
	}
	if view.Containers[0].Layout == nil || view.Containers[0].Layout.X != 2 || view.Containers[0].Layout.Y != 0 {
		t.Fatalf("swapped box wrong: %+v", view.Containers[0].Layout)
	}

	// Container put/extract with explicit coordinates.
	putReply := invokeExternal(t, cfg, "container/put", control.Args{"category": "folder", "id": box.ID, "item": folderC.ID, "x": "3", "y": "0", "expected-version": ver}, 200)
	ver = putReply.Version
	view, _ = svc.readWorkspaceView("folder")
	if cl := containerLayoutByItem(view, folderC.ID); cl == nil || cl.X != 3 || cl.Y != 0 || itemByID(view, folderC.ID).Layout != nil {
		t.Fatalf("container/put coord failed: %+v", itemByID(view, folderC.ID))
	}
	extReply := invokeExternal(t, cfg, "container/extract", control.Args{"category": "folder", "id": box.ID, "item": folderC.ID, "x": "6", "y": "2", "expected-version": ver}, 200)
	view, _ = svc.readWorkspaceView("folder")
	if l := itemByID(view, folderC.ID).Layout; l == nil || l.X != 6 || l.Y != 2 || itemByID(view, folderC.ID).ContainerLayout != nil {
		t.Fatalf("container/extract coord failed: %+v", itemByID(view, folderC.ID))
	}
	_ = extReply
}

func TestExternalLayoutPreservationExportImportAndRestore(t *testing.T) {
	svc := readyService(t)
	cfg := testSettings(t)
	if err := svc.configureExternal(cfg, false); err != nil {
		t.Fatal(err)
	}
	defer svc.external.stop()

	// Build a sparse layout with intentional whitespace in url/资源.
	invokeExternal(t, cfg, "group/add", control.Args{"category": "url", "name": "资源"}, 200)
	invokeExternal(t, cfg, "group/add", control.Args{"category": "url", "name": "备份组"}, 200)
	item1 := invokeExternal(t, cfg, "item/add", control.Args{"category": "url", "group": "资源", "name": "站点一", "url": "https://a.example.com", "x": "0", "y": "0"}, 200)
	item2 := invokeExternal(t, cfg, "item/add", control.Args{"category": "url", "group": "资源", "name": "站点二", "url": "https://b.example.com", "x": "4", "y": "2"}, 200)
	box := invokeExternal(t, cfg, "container/add", control.Args{"category": "url", "group": "资源", "name": "教程", "x": "2", "y": "1"}, 200)
	inBox := invokeExternal(t, cfg, "item/add", control.Args{"category": "url", "group": "资源", "container": "教程", "name": "手册", "url": "https://doc.example.com", "x": "3", "y": "1"}, 200)

	// 1. group/copy preserves desktop item coords, container desktop coord, member containerLayout, AND whitespace!
	cg := invokeExternal(t, cfg, "group/copy", control.Args{"source": "url", "source-group": "资源", "category": "all"}, 200)
	allView, err := svc.readWorkspaceView("all")
	if err != nil {
		t.Fatal(err)
	}
	if len(allView.Containers) != 1 || allView.Containers[0].Layout == nil || allView.Containers[0].Layout.X != 2 || allView.Containers[0].Layout.Y != 1 {
		t.Fatalf("copy-group did not preserve container layout: %+v", allView.Containers)
	}
	allCoords := map[string]folderGridLayout{}
	for _, it := range allView.Items {
		if it.ContainerID != "" && it.ContainerLayout != nil {
			allCoords["in:"+it.Target.URL] = *it.ContainerLayout
		} else if it.Layout != nil {
			allCoords[it.Target.URL] = *it.Layout
		}
	}
	if allCoords["https://a.example.com"] != (folderGridLayout{X: 0, Y: 0}) ||
		allCoords["https://b.example.com"] != (folderGridLayout{X: 4, Y: 2}) ||
		allCoords["in:https://doc.example.com"] != (folderGridLayout{X: 3, Y: 1}) {
		t.Fatalf("copy-group did not preserve sparse item coords: %+v", allCoords)
	}
	_ = inBox

	// Verify all-view supports layout/set on both references and containers!
	allBoxID := allView.Containers[0].ID
	invokeExternal(t, cfg, "layout/set", control.Args{"category": "all", "group": "资源", "id": allBoxID, "x": "5", "y": "3", "expected-version": cg.Version}, 200)
	allView, _ = svc.readWorkspaceView("all")
	if allView.Containers[0].Layout == nil || allView.Containers[0].Layout.X != 5 || allView.Containers[0].Layout.Y != 3 {
		t.Fatalf("all-view container layout/set failed: %+v", allView.Containers[0].Layout)
	}

	// 2. item/copy & container/copy with --keep-layout preserve exact coordinates and whitespace in target group!
	copiedItems := invokeExternal(t, cfg, "item/copy", control.Args{
		"category": "url", "id": item1.ID + "," + item2.ID, "group": "备份组", "keep-layout": "true",
	}, 200)
	copiedBox := invokeExternal(t, cfg, "container/copy", control.Args{
		"category": "url", "id": box.ID, "group": "备份组", "keep-layout": "true",
	}, 200)
	urlView, _ := svc.readWorkspaceView("url")
	var backupBox *desktopContainer
	for i := range urlView.Containers {
		if urlView.Containers[i].ID == copiedBox.ID {
			backupBox = &urlView.Containers[i]
		}
	}
	if backupBox == nil || backupBox.Layout == nil || backupBox.Layout.X != 2 || backupBox.Layout.Y != 1 {
		t.Fatalf("container/copy keep-layout failed: %+v", backupBox)
	}
	copiedList := copiedItems.Data.(map[string]any)["items"].([]any)
	if len(copiedList) != 2 {
		t.Fatalf("expected 2 copied items, got %d", len(copiedList))
	}
	if copiedList[1].(map[string]any)["layout"].(map[string]any)["x"].(float64) != 4 {
		t.Fatalf("item/copy keep-layout did not preserve sparse x=4: %+v", copiedList[1])
	}

	// 3. Export full multi-category snapshot (including url + all), scramble layouts, add an unmentioned icon, then restore!
	exported := invokeExternal(t, cfg, "layout/export", nil, 200)
	wrappedJSON, err := json.Marshal(exported)
	if err != nil {
		t.Fatal(err)
	}
	// Scramble url/资源 desktop + inside-container + all/资源 container.
	s1 := invokeExternal(t, cfg, "layout/set", control.Args{
		"category": "url", "group": "资源",
		"items":            item1.ID + "=9:9," + item2.ID + "=8:8,container:" + box.ID + "=7:7",
		"expected-version": exported.Version,
	}, 200)
	s2 := invokeExternal(t, cfg, "layout/set", control.Args{
		"category": "all", "group": "资源", "id": allBoxID, "x": "1", "y": "9", "expected-version": s1.Version,
	}, 200)
	// Add a brand-new icon not in the snapshot at an unconflicting spot (10,10) — it MUST stay at (10,10)!
	extra := invokeExternal(t, cfg, "item/add", control.Args{
		"category": "url", "group": "资源", "name": "新增保留原位", "url": "https://extra.example.com", "x": "10", "y": "10",
	}, 200)
	// Also test partial layout/import with JSON array (only updates item1, leaves item2 at 8,8 and extra at 10,10).
	imp := invokeExternal(t, cfg, "layout/import", control.Args{
		"category":         "url",
		"data":             `[{"id":"` + item1.ID + `","x":6,"y":6}]`,
		"expected-version": extra.Version,
	}, 200)
	urlView, _ = svc.readWorkspaceView("url")
	if l := itemByID(urlView, item1.ID).Layout; l == nil || l.X != 6 || l.Y != 6 {
		t.Fatalf("partial import failed: %+v", l)
	}
	if l := itemByID(urlView, item2.ID).Layout; l == nil || l.X != 8 || l.Y != 8 {
		t.Fatalf("unmentioned item2 moved during partial import: %+v", l)
	}
	if l := itemByID(urlView, extra.ID).Layout; l == nil || l.X != 10 || l.Y != 10 {
		t.Fatalf("unmentioned extra moved during partial import: %+v", l)
	}

	// Restore using the full wrapped CLI reply JSON directly (atomic across url + all)!
	restored := invokeExternal(t, cfg, "layout/restore", control.Args{
		"data":             string(wrappedJSON),
		"expected-version": imp.Version,
	}, 200)
	if restored.Data.(map[string]any)["restored"].(float64) < 5 {
		t.Fatalf("unexpected restored count: %+v", restored.Data)
	}
	urlView, _ = svc.readWorkspaceView("url")
	allView, _ = svc.readWorkspaceView("all")
	if l := itemByID(urlView, item1.ID).Layout; l == nil || l.X != 0 || l.Y != 0 {
		t.Fatalf("restore item1 failed: %+v", l)
	}
	if l := itemByID(urlView, item2.ID).Layout; l == nil || l.X != 4 || l.Y != 2 {
		t.Fatalf("restore item2 failed: %+v", l)
	}
	if l := itemByID(urlView, extra.ID).Layout; l == nil || l.X != 10 || l.Y != 10 {
		t.Fatalf("unmentioned extra icon did not stay in place after restore: %+v", l)
	}
	if allView.Containers[0].Layout == nil || allView.Containers[0].Layout.X != 5 || allView.Containers[0].Layout.Y != 3 {
		t.Fatalf("multi-category restore failed on all view: %+v", allView.Containers[0].Layout)
	}

	// Verify restore conflict detection when an unmentioned icon sits on a restored slot, and displace resolves it cleanly.
	occupier := invokeExternal(t, cfg, "item/add", control.Args{
		"category": "url", "group": "资源", "name": "占位新项", "url": "https://occ.example.com", "x": "12", "y": "12",
	}, 200)
	// Move item1 away from (0,0), move occupier onto (0,0).
	m1 := invokeExternal(t, cfg, "layout/set", control.Args{"category": "url", "id": item1.ID, "x": "15", "y": "15", "expected-version": occupier.Version}, 200)
	m2 := invokeExternal(t, cfg, "layout/set", control.Args{"category": "url", "id": occupier.ID, "x": "0", "y": "0", "expected-version": m1.Version}, 200)
	// Default restore rejects occupancy conflict atomically.
	errReply := invokeExternal(t, cfg, "layout/restore", control.Args{"category": "url", "data": string(wrappedJSON), "expected-version": m2.Version}, 400)
	if !strings.Contains(errReply.Error, "已被") {
		t.Fatalf("expected occupancy error, got: %s", errReply.Error)
	}
	// Restore with on-conflict=displace restores item1 to (0,0), clears occupier's coord, and STILL keeps extra at (10,10)!
	disp := invokeExternal(t, cfg, "layout/restore", control.Args{"category": "url", "data": string(wrappedJSON), "on-conflict": "displace", "expected-version": m2.Version}, 200)
	if disp.Data.(map[string]any)["displaced"].(float64) != 1 {
		t.Fatalf("expected 1 displaced entry: %+v", disp.Data)
	}
	urlView, _ = svc.readWorkspaceView("url")
	if l := itemByID(urlView, item1.ID).Layout; l == nil || l.X != 0 || l.Y != 0 {
		t.Fatalf("displace restore item1 failed: %+v", l)
	}
	if l := itemByID(urlView, occupier.ID).Layout; l != nil {
		t.Fatalf("occupier should be displaced to auto-layout, got: %+v", l)
	}
	if l := itemByID(urlView, extra.ID).Layout; l == nil || l.X != 10 || l.Y != 10 {
		t.Fatalf("non-conflicting extra should remain at (10,10), got: %+v", l)
	}
	_ = s2
}
