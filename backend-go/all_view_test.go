package main

import (
	"encoding/json"
	"path/filepath"
	"testing"
)

func legacyV11PayloadWithAllView(t *testing.T, version int, allActiveGroup string, extraAllView func(all map[string]any)) string {
	t.Helper()
	wallpaperAsset := wallpaperAssetsDir + "/0123456789abcdef0123456789abcdef01234567.png"
	allView := map[string]any{
		"groups": []map[string]any{
			{"id": "default", "name": "全部"},
			{"id": "work", "name": "工作"},
		},
		"items": []map[string]any{
			{
				"id":              "all-url-1",
				"categoryId":      "url",
				"itemId":          "src-url-1",
				"groupId":         "default",
				"containerId":     "all-box",
				"pageOrder":       0,
				"containerLayout": map[string]any{"x": 1, "y": 2},
			},
			{
				"id":         "all-dir-1",
				"categoryId": "folder",
				"itemId":     "src-dir-1",
				"groupId":    "default",
				"pageOrder":  1,
				"layout":     map[string]any{"x": 3, "y": 7},
			},
			{
				"id":         "all-url-work",
				"categoryId": "url",
				"itemId":     "src-url-1",
				"groupId":    "work",
				"pageOrder":  0,
				"layout":     map[string]any{"x": 5, "y": 6},
			},
		},
		"containers": []map[string]any{
			{
				"id":          "all-box",
				"name":        "全部夹",
				"groupId":     "default",
				"pageOrder":   0,
				"createdAt":   "2026-06-01T00:00:00Z",
				"updatedAt":   "2026-06-01T00:00:00Z",
				"createdAtMs": 100,
				"updatedAtMs": 200,
				"layout":      map[string]any{"x": 2, "y": 1},
			},
		},
		"desktop": map[string]any{
			"iconLayout": map[string]any{"rowGap": 24, "columnGap": 28, "iconScale": 0.9},
			"wallpaper": map[string]any{
				"activeId": "wp-all",
				"presets": []map[string]any{
					{"id": "wp-all", "name": "全部壁纸", "assetId": wallpaperAsset, "view": map[string]any{"x": 45, "y": 55, "scale": 1.1}},
				},
			},
		},
	}
	if extraAllView != nil {
		extraAllView(allView)
	}
	doc := map[string]any{
		"schemaVersion":    1,
		"dataVersion":      version,
		"activeCategoryId": "folder",
		"categoryOrder":    []string{"url", "all", "folder", "file"},
		"uiState": map[string]any{
			"activeCategoryId":  "all",
			"groupIdByCategory": map[string]string{"all": allActiveGroup, "folder": "default", "url": "default", "file": "default"},
			"keyboardNavOrigin": "bottom-right",
		},
		"categories": []map[string]any{
			{
				"id":     "folder",
				"groups": []map[string]any{{"id": "default", "name": "默认"}},
				"items": []map[string]any{
					{
						"id":          "src-dir-1",
						"name":        "代码目录",
						"target":      map[string]any{"kind": "folder", "path": `E:\Projects\App`},
						"groupId":     "default",
						"pageOrder":   0,
						"createdAt":   "2026-06-01T00:00:00Z",
						"updatedAt":   "2026-06-01T00:00:00Z",
						"createdAtMs": 100,
						"updatedAtMs": 200,
						"icon":        map[string]any{"kind": "color", "color": "#8FA6B8"},
					},
				},
				"containers": []map[string]any{},
				"desktop":    map[string]any{"iconLayout": map[string]any{"rowGap": 0, "columnGap": 0, "iconScale": 0.75}},
			},
			{
				"id":     "url",
				"groups": []map[string]any{{"id": "default", "name": "默认"}},
				"items": []map[string]any{
					{
						"id":            "src-url-1",
						"name":          "文档",
						"target":        map[string]any{"kind": "url", "url": "https://example.com/docs"},
						"groupId":       "default",
						"pageOrder":     0,
						"createdAt":     "2026-06-01T00:00:00Z",
						"updatedAt":     "2026-06-01T00:00:00Z",
						"createdAtMs":   100,
						"updatedAtMs":   200,
						"webNameSource": "manual",
					},
				},
				"containers": []map[string]any{},
				"desktop":    map[string]any{"iconLayout": map[string]any{"rowGap": 0, "columnGap": 0, "iconScale": 0.75}},
			},
			{
				"id":         "file",
				"groups":     []map[string]any{{"id": "default", "name": "默认"}},
				"items":      []map[string]any{},
				"containers": []map[string]any{},
				"desktop":    map[string]any{"iconLayout": map[string]any{"rowGap": 0, "columnGap": 0, "iconScale": 0.75}},
			},
		},
		"allView":   allView,
		"updatedAt": "2026-06-01T00:00:00Z",
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestV11ToV12IsomorphicAllMigration(t *testing.T) {
	svc := newTestService(t)
	writeRawData(t, svc, legacyV11PayloadWithAllView(t, 11, "work", nil))
	if err := svc.ensureReady(); err != nil {
		t.Fatal(err)
	}
	assertRecoveryPackageCount(t, svc, 1)

	rawDoc := readJSONMap(t, filepath.Join(svc.dataDir, dataFile))
	if _, hasAllView := rawDoc["allView"]; hasAllView {
		t.Fatalf("v12 data.json must not contain legacy allView field: %#v", rawDoc["allView"])
	}
	doc, err := svc.readCollections()
	if err != nil {
		t.Fatal(err)
	}
	if doc.DataVersion != dataVersion || len(doc.Categories) != 4 {
		t.Fatalf("unexpected v12 doc header: version=%d categories=%d", doc.DataVersion, len(doc.Categories))
	}
	if doc.UIState.ActiveCategoryID != "all" || doc.UIState.GroupIDByCategory["all"] != "work" || doc.UIState.KeyboardNavOrigin != "bottom-right" {
		t.Fatalf("uiState lost during v11->v12 migration: %+v", doc.UIState)
	}

	allView, err := svc.readWorkspaceView("all")
	if err != nil {
		t.Fatal(err)
	}
	if len(allView.Groups) != 2 || len(allView.Containers) != 1 || len(allView.Items) != 3 {
		t.Fatalf("unexpected migrated all workspace: %+v", allView)
	}
	if allView.Desktop.IconLayout.RowGap != 24 || allView.Desktop.IconLayout.ColumnGap != 28 || allView.Desktop.Wallpaper == nil || allView.Desktop.Wallpaper.ActiveID != "wp-all" {
		t.Fatalf("all desktop settings lost during migration: %+v", allView.Desktop)
	}
	if allView.Containers[0].ID != "all-box" || allView.Containers[0].Layout == nil || allView.Containers[0].Layout.X != 2 || allView.Containers[0].Layout.Y != 1 {
		t.Fatalf("all container lost during migration: %+v", allView.Containers[0])
	}
	urlInBox := itemByID(allView, legacyAllViewItemID(allViewItemReference{GroupID: "default", CategoryID: "url", ItemID: "src-url-1"}))
	dirDesktop := itemByID(allView, legacyAllViewItemID(allViewItemReference{GroupID: "default", CategoryID: "folder", ItemID: "src-dir-1"}))
	urlInWork := itemByID(allView, legacyAllViewItemID(allViewItemReference{GroupID: "work", CategoryID: "url", ItemID: "src-url-1"}))
	if urlInBox == nil || urlInBox.Target.Kind != "url" || urlInBox.Target.URL != "https://example.com/docs" || urlInBox.ContainerID != "all-box" || urlInBox.ContainerLayout == nil || urlInBox.ContainerLayout.X != 1 || urlInBox.ContainerLayout.Y != 2 {
		t.Fatalf("migrated container url item wrong: %+v", urlInBox)
	}
	if dirDesktop == nil || dirDesktop.Target.Kind != "folder" || dirDesktop.Target.Path != `E:\Projects\App` || dirDesktop.Icon == nil || dirDesktop.Icon.Color != "#8FA6B8" || dirDesktop.Layout == nil || dirDesktop.Layout.X != 3 || dirDesktop.Layout.Y != 7 {
		t.Fatalf("migrated desktop folder item wrong: %+v", dirDesktop)
	}
	if urlInWork == nil || urlInWork.GroupID != "work" || urlInWork.Target.URL != "https://example.com/docs" || urlInWork.Layout == nil || urlInWork.Layout.X != 5 || urlInWork.Layout.Y != 6 {
		t.Fatalf("migrated work-group url item wrong: %+v", urlInWork)
	}

	// Deleting the original item in "url" must NOT affect the materialized independent items in "all".
	if _, err := svc.removeItem("url", "src-url-1"); err != nil {
		t.Fatal(err)
	}
	allAfter, err := svc.readWorkspaceView("all")
	if err != nil {
		t.Fatal(err)
	}
	if len(allAfter.Items) != 3 {
		t.Fatalf("deleting source url item must not affect independent all items: %+v", allAfter.Items)
	}
}

func TestAllViewMigrationPreservesSelection(t *testing.T) {
	svc := newTestService(t)
	rawV9 := legacyV11PayloadWithAllView(t, 9, "default", func(all map[string]any) {
		delete(all, "groups")
		delete(all, "containers")
		all["items"] = []map[string]any{
			{
				"id":         "all-url-1",
				"categoryId": "url",
				"itemId":     "src-url-1",
				"pageOrder":  0,
				"layout":     map[string]any{"x": 3, "y": 7},
			},
		}
	})
	writeRawData(t, svc, rawV9)
	if err := svc.ensureReady(); err != nil {
		t.Fatal(err)
	}
	view, err := svc.readWorkspaceView("all")
	if err != nil {
		t.Fatal(err)
	}
	if len(view.Groups) != 1 || len(view.Items) != 1 || len(view.Containers) != 0 ||
		view.Items[0].GroupID != defaultGroupID || view.Items[0].Target.Kind != "url" ||
		view.Items[0].Target.URL != "https://example.com/docs" || view.Items[0].Layout == nil || view.Items[0].Layout.Y != 7 {
		t.Fatalf("lost selection across v9->v12 migration: %+v", view)
	}
	assertRecoveryPackageCount(t, svc, 3)
}

func TestAllViewV10ToV12MigrationAndContainers(t *testing.T) {
	svc := newTestService(t)
	rawV10 := legacyV11PayloadWithAllView(t, 10, "default", func(all map[string]any) {
		delete(all, "containers")
		all["groups"] = []map[string]any{{"id": "default", "name": "全部"}}
		all["items"] = []map[string]any{
			{
				"id":         "all-url-1",
				"categoryId": "url",
				"itemId":     "src-url-1",
				"groupId":    "default",
				"pageOrder":  0,
				"layout":     map[string]any{"x": 3, "y": 7},
			},
		}
	})
	writeRawData(t, svc, rawV10)
	if err := svc.ensureReady(); err != nil {
		t.Fatal(err)
	}
	assertRecoveryPackageCount(t, svc, 2)

	// Container lifecycle inside isomorphic "all" category.
	view, err := svc.addCollectionContainer("all", desktopContainer{Name: "教程", GroupID: defaultGroupID})
	if err != nil || len(view.Containers) != 1 {
		t.Fatalf("add all container: %+v %v", view.Containers, err)
	}
	cid := view.Containers[0].ID
	itemID := view.Items[0].ID
	view, err = svc.saveCollectionItemContainer("all", []string{itemID}, cid)
	if err != nil || view.Items[0].ContainerID != cid {
		t.Fatalf("put in all container: %+v %v", view.Items, err)
	}
	view, err = svc.placeCollectionContainerItems(categoryContainerItemsPlacement{
		CategoryID: "all", ContainerID: cid, Items: []containerLayoutPatch{{ID: itemID, Layout: folderGridLayout{X: 1, Y: 2}}},
	})
	if err != nil || view.Items[0].ContainerLayout == nil || view.Items[0].ContainerLayout.Y != 2 {
		t.Fatalf("place in all container: %+v %v", view.Items, err)
	}
	// Move container to another group in all.
	if _, err := svc.addCollectionGroup("all", collectionGroup{ID: "res", Name: "资源"}); err != nil {
		t.Fatal(err)
	}
	view, err = svc.moveCollectionContainerToGroup("all", cid, "res")
	if err != nil || view.Containers[0].GroupID != "res" || view.Items[0].GroupID != "res" || view.Items[0].ContainerID != cid {
		t.Fatalf("move container in all: %+v %v", view, err)
	}
	// Copy container back to default group.
	view, copied, err := svc.copyCollectionContainerToGroup("all", cid, defaultGroupID)
	if err != nil || len(view.Containers) != 2 || copied.GroupID != defaultGroupID || len(view.Items) != 2 {
		t.Fatalf("copy container in all: %+v %v", view, err)
	}
	// Source url workspace must remain untouched.
	src, err := svc.readWorkspaceView("url")
	if err != nil || len(src.Containers) != 0 || len(src.Items) != 1 || src.Items[0].ContainerID != "" {
		t.Fatalf("source workspace modified: %+v %v", src, err)
	}
}

func TestAllCategoryFullIsomorphicCRUDImportAndIndependence(t *testing.T) {
	svc := readyService(t)
	// Seed items in concrete categories.
	urlAdded, err := svc.addItem("url", collectionItem{
		ID:      "src-url-1",
		Name:    "原始站点",
		GroupID: defaultGroupID,
		Target:  collectionTarget{Kind: "url", URL: "https://example.com/old"},
	})
	if err != nil {
		t.Fatal(err)
	}
	folderAdded, err := svc.addItem("folder", collectionItem{
		ID:      "src-dir-1",
		Name:    "代码目录",
		GroupID: defaultGroupID,
		Target:  collectionTarget{Kind: "folder", Path: `E:\Projects\App`},
		Icon:    &desktopIcon{Kind: "color", Color: "#8FA6B8"},
	})
	if err != nil {
		t.Fatal(err)
	}

	// Read import candidates from concrete categories.
	candidates, err := svc.readImportCandidates()
	if err != nil {
		t.Fatal(err)
	}
	if len(candidates) != 2 {
		t.Fatalf("expected 2 import candidates, got %+v", candidates)
	}

	// Create mixed-kind items directly in "all".
	view, err := svc.addItem("all", collectionItem{
		ID:      "all-native-file",
		Name:    "本地说明",
		GroupID: defaultGroupID,
		Target:  collectionTarget{Kind: "file", Path: `E:\Docs\readme.txt`},
	})
	if err != nil || len(view.Items) != 1 {
		t.Fatalf("direct add in all failed: %+v %v", view, err)
	}

	// Import items from url and folder as independent copies into "all".
	view, imported, err := svc.importCollectionItems("all", defaultGroupID, "", []importItemRef{
		{CategoryID: "url", ItemID: urlAdded.Items[0].ID},
		{CategoryID: "folder", ItemID: folderAdded.Items[0].ID},
	}, layoutTransferOptions{})
	if err != nil || len(imported) != 2 || len(view.Items) != 3 {
		t.Fatalf("import into all failed: count=%d total=%d err=%v", len(imported), len(view.Items), err)
	}

	// Edit imported url item inside "all" (rename + change target + move to new group).
	if _, err := svc.addCollectionGroup("all", collectionGroup{ID: "study", Name: "学习"}); err != nil {
		t.Fatal(err)
	}
	editedView, err := svc.updateItemInput("all", collectionItemInput{
		ID:      imported[0].ID,
		Name:    "全部独立改名",
		NameSet: true,
		Target:  collectionTarget{Kind: "url", URL: "https://example.com/independent"},
		GroupID: "study",
		Icon:    &desktopIcon{Kind: "color", Color: "#8FA99B"},
		IconSet: true,
	})
	if err != nil {
		t.Fatalf("edit in all failed: %v", err)
	}
	edited := itemByID(editedView, imported[0].ID)
	if edited == nil || edited.Name != "全部独立改名" || edited.GroupID != "study" || edited.Target.URL != "https://example.com/independent" {
		t.Fatalf("unexpected edited item in all: %+v", edited)
	}
	// Source url item MUST remain completely unchanged!
	srcURL, err := svc.readWorkspaceView("url")
	if err != nil {
		t.Fatal(err)
	}
	if len(srcURL.Items) != 1 || srcURL.Items[0].Name != "原始站点" || srcURL.Items[0].Target.URL != "https://example.com/old" || srcURL.Items[0].Icon != nil {
		t.Fatalf("source url item mutated after editing independent copy in all: %+v", srcURL.Items)
	}

	// Delete imported folder copy in "all" -> source folder item MUST remain intact!
	if _, err := svc.removeItem("all", imported[1].ID); err != nil {
		t.Fatal(err)
	}
	srcFolder, err := svc.readWorkspaceView("folder")
	if err != nil {
		t.Fatal(err)
	}
	if len(srcFolder.Items) != 1 || srcFolder.Items[0].ID != "src-dir-1" {
		t.Fatalf("source folder item deleted when removing copy in all: %+v", srcFolder.Items)
	}
}

func TestCopyGroupToCategoryPreservesContainersAndSource(t *testing.T) {
	svc := readyService(t)
	if _, err := svc.addCollectionGroup("url", collectionGroup{ID: "res", Name: "资源"}); err != nil {
		t.Fatal(err)
	}
	a1, err := svc.addItem("url", collectionItem{Name: "首页", GroupID: "res", Target: collectionTarget{Kind: "url", URL: "https://example.com/1"}})
	if err != nil {
		t.Fatal(err)
	}
	a2, err := svc.addItem("url", collectionItem{Name: "教程A", GroupID: "res", Target: collectionTarget{Kind: "url", URL: "https://example.com/2"}})
	if err != nil {
		t.Fatal(err)
	}
	boxView, err := svc.addCollectionContainer("url", desktopContainer{Name: "教程", GroupID: "res"})
	if err != nil {
		t.Fatal(err)
	}
	boxID := boxView.Containers[0].ID
	if _, err := svc.saveCollectionItemContainer("url", []string{a2.Items[1].ID}, boxID); err != nil {
		t.Fatal(err)
	}

	res, err := svc.copyGroupToCategoryWithOptions("url", "res", "all", "", "", true, "auto")
	if err != nil {
		t.Fatal(err)
	}
	if !res.CreatedGroup || res.Group.Name != "资源" || res.ContainersCreated != 1 || res.ItemsAdded != 2 || res.ItemsSkipped != 0 {
		t.Fatalf("unexpected copy-group result: %+v", res)
	}
	allView, err := svc.readWorkspaceView("all")
	if err != nil {
		t.Fatal(err)
	}
	if len(allView.Containers) != 1 || allView.Containers[0].Name != "教程" || allView.Containers[0].GroupID != res.Group.ID {
		t.Fatalf("missing copied container: %+v", allView.Containers)
	}
	inBox := 0
	for _, it := range allView.Items {
		if it.Target.URL == "https://example.com/2" && it.ContainerID == allView.Containers[0].ID {
			inBox++
		}
		if it.Target.URL == "https://example.com/1" && it.ContainerID != "" {
			t.Fatalf("desktop item unexpectedly in container: %+v", it)
		}
	}
	if inBox != 1 {
		t.Fatalf("expected tutorial item in copied container: %+v", allView.Items)
	}
	// Second run copies into the existing group and reuses the container.
	res2, err := svc.copyGroupToCategoryWithOptions("url", "res", "all", "", "", true, "auto")
	if err != nil || res2.CreatedGroup || res2.ContainersReused != 1 || res2.ItemsAdded != 2 {
		t.Fatalf("expected second copy-group to reuse group and container: %+v %v", res2, err)
	}
	// Source untouched.
	srcAfter, err := svc.readWorkspaceView("url")
	if err != nil || len(srcAfter.Groups) != 2 || len(srcAfter.Containers) != 1 || len(srcAfter.Items) != 2 || a1.ID == "" {
		t.Fatalf("source modified: %+v %v", srcAfter, err)
	}
}
