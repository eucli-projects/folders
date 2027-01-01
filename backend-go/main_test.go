package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestServiceCreatesCollectionsDataFiles(t *testing.T) {
	svc := readyService(t)

	for _, name := range []string{dataFile, metaFile, migrationStateFile} {
		if _, err := os.Stat(filepath.Join(svc.dataDir, name)); err != nil {
			t.Fatalf("expected %s to exist: %v", name, err)
		}
	}
}

func TestHealthReportsCurrentData(t *testing.T) {
	svc := readyService(t)
	health := svc.health()
	if !health.OK || !health.Data.OK || health.Data.DataVersion != dataVersion || health.Data.SchemaVersion != dataSchemaVersion {
		t.Fatalf("unexpected health: %#v", health)
	}
}

func TestEnsureReadyMigratesLegacyFlatWorkspaceToCategories(t *testing.T) {
	svc := newTestService(t)
	legacy := `{"schemaVersion":1,"dataVersion":4,"groups":[{"id":"default","name":"默认"},{"id":"work","name":"工作"}],"items":[{"id":"one","name":"Projects","path":"E:\\Projects","groupId":"work","pageOrder":3,"createdAt":"2026-01-01T00:00:00Z","updatedAt":"2026-01-01T00:00:00Z","createdAtMs":1,"updatedAtMs":2,"layout":{"x":2,"y":1}}],"containers":[{"id":"box","name":"Box","groupId":"work","pageOrder":4,"createdAt":"2026-01-01T00:00:00Z","updatedAt":"2026-01-01T00:00:00Z","createdAtMs":1,"updatedAtMs":2,"layout":{"x":4,"y":1}}],"desktop":{"iconLayout":{"rowGap":38,"columnGap":40}},"updatedAt":"2026-01-01T00:00:00Z"}`
	writeRawData(t, svc, legacy)
	if err := svc.ensureReady(); err != nil {
		t.Fatal(err)
	}

	doc, err := svc.readCollections()
	if err != nil {
		t.Fatal(err)
	}
	if doc.SchemaVersion != dataSchemaVersion || doc.DataVersion != dataVersion || doc.ActiveCategoryID != defaultCategoryID || len(doc.Categories) != 4 || !sameStrings(doc.CategoryOrder, defaultCategoryOrder()) {
		t.Fatalf("unexpected migrated doc metadata: %#v", doc)
	}
	folder, _, err := workspaceByID(doc, "folder")
	if err != nil {
		t.Fatal(err)
	}
	if len(folder.Groups) != 2 || folder.Groups[1].ID != "work" || len(folder.Items) != 1 || len(folder.Containers) != 1 {
		t.Fatalf("legacy folder workspace was not preserved: %#v", folder)
	}
	if folder.Items[0].Target.Kind != "folder" || folder.Items[0].Target.Path != `E:\Projects` || folder.Items[0].GroupID != "work" {
		t.Fatalf("legacy item was not migrated as folder target: %#v", folder.Items[0])
	}
	if folder.Desktop.IconLayout.IconScale != defaultDesktopIconScale || folder.Desktop.IconLayout.RowGap != 38 || folder.Desktop.IconLayout.ColumnGap != 40 {
		t.Fatalf("legacy icon layout was not normalized: %#v", folder.Desktop.IconLayout)
	}
	for _, id := range []string{"all", "url", "file"} {
		workspace, _, err := workspaceByID(doc, id)
		if err != nil {
			t.Fatal(err)
		}
		if len(workspace.Groups) != 1 || workspace.Groups[0].ID != defaultGroupID || len(workspace.Items) != 0 || len(workspace.Containers) != 0 {
			t.Fatalf("expected empty %s workspace after migration: %#v", id, workspace)
		}
	}

	state := readJSONMap(t, filepath.Join(svc.dataDir, migrationStateFile))
	applied := state["applied"].([]any)
	if len(applied) != 8 {
		t.Fatalf("expected eight migration records, got %#v", applied)
	}
	entry := applied[0].(map[string]any)
	if entry["id"] != "2026-05-12-folders-data-v4-to-v5" || int(entry["fromVersion"].(float64)) != 4 || int(entry["toVersion"].(float64)) != 5 {
		t.Fatalf("unexpected migration entry: %#v", entry)
	}
	entry = applied[1].(map[string]any)
	if entry["id"] != "2026-05-15-folders-data-v5-to-v6-category-order" || int(entry["fromVersion"].(float64)) != 5 || int(entry["toVersion"].(float64)) != 6 {
		t.Fatalf("unexpected category order migration entry: %#v", entry)
	}
	entry = applied[2].(map[string]any)
	if entry["id"] != "2026-05-16-folders-data-v6-to-v7-all-view" || int(entry["fromVersion"].(float64)) != 6 || int(entry["toVersion"].(float64)) != 7 {
		t.Fatalf("unexpected all view migration entry: %#v", entry)
	}
	entry = applied[3].(map[string]any)
	if entry["id"] != "2026-05-16-folders-data-v7-to-v8-view-category-order" || int(entry["fromVersion"].(float64)) != 7 || int(entry["toVersion"].(float64)) != 8 {
		t.Fatalf("unexpected view category order migration entry: %#v", entry)
	}
	entry = applied[4].(map[string]any)
	if entry["id"] != "2026-05-22-folders-data-v8-to-v9-ui-state" || int(entry["fromVersion"].(float64)) != 8 || int(entry["toVersion"].(float64)) != 9 {
		t.Fatalf("unexpected ui state migration entry: %#v", entry)
	}
	entry = applied[5].(map[string]any)
	if entry["id"] != allViewGroupsMigration().ID || int(entry["fromVersion"].(float64)) != 9 || int(entry["toVersion"].(float64)) != 10 {
		t.Fatalf("unexpected all view group migration entry: %#v", entry)
	}
	entry = applied[6].(map[string]any)
	if entry["id"] != allViewContainersMigration().ID || int(entry["fromVersion"].(float64)) != 10 || int(entry["toVersion"].(float64)) != 11 {
		t.Fatalf("unexpected all view container migration entry: %#v", entry)
	}
	entry = applied[7].(map[string]any)
	if entry["id"] != isomorphicAllCategoryMigration().ID || int(entry["fromVersion"].(float64)) != 11 || int(entry["toVersion"].(float64)) != 12 {
		t.Fatalf("unexpected isomorphic all category migration entry: %#v", entry)
	}
	if doc.UIState.ActiveCategoryID != "all" || doc.UIState.GroupIDByCategory["folder"] != defaultGroupID || doc.UIState.GroupIDByCategory["all"] != defaultGroupID {
		t.Fatalf("unexpected migrated ui state: %#v", doc.UIState)
	}
	assertRecoveryPackageCount(t, svc, 8)
	if health := svc.health(); !health.Data.OK {
		t.Fatalf("expected healthy migrated data: %#v", health)
	}
}

func TestRunMigrationsIsIdempotent(t *testing.T) {
	svc := newTestService(t)
	legacy := `{"schemaVersion":1,"dataVersion":2,"groups":[{"id":"default","name":"默认"}],"items":[],"containers":[],"desktop":{"iconLayout":{"rowGap":38,"columnGap":38}},"updatedAt":"2026-01-01T00:00:00Z"}`
	writeRawData(t, svc, legacy)
	if err := svc.ensureReady(); err != nil {
		t.Fatal(err)
	}
	if err := svc.ensureReady(); err != nil {
		t.Fatal(err)
	}
	state := readJSONMap(t, filepath.Join(svc.dataDir, migrationStateFile))
	if applied := state["applied"].([]any); len(applied) != 8 {
		t.Fatalf("migration should apply once, got %#v", applied)
	}
	assertRecoveryPackageCount(t, svc, 8)
}

func TestEnsureReadyRejectsNewerDataVersion(t *testing.T) {
	svc := newTestService(t)
	writeRawData(t, svc, `{"schemaVersion":1,"dataVersion":999,"activeCategoryId":"folder","categories":[],"updatedAt":"2026-01-01T00:00:00Z"}`)
	if err := svc.ensureReady(); err == nil || !strings.Contains(err.Error(), "newer than supported") {
		t.Fatalf("expected newer version error, got %v", err)
	}
}

func TestRunMigrationsRejectsLedgerAppliedWithOldData(t *testing.T) {
	svc := newTestService(t)
	legacy := `{"schemaVersion":1,"dataVersion":4,"groups":[{"id":"default","name":"默认"}],"items":[],"containers":[],"desktop":{"iconLayout":{"rowGap":38,"columnGap":38}},"updatedAt":"2026-01-01T00:00:00Z"}`
	writeRawData(t, svc, legacy)
	if err := writeJSON(filepath.Join(svc.dataDir, migrationStateFile), map[string]any{
		"schemaVersion": 1,
		"updatedAt":     nowMS(),
		"applied": []migrationStateRecord{{
			ID:          "2026-05-12-folders-data-v4-to-v5",
			FromVersion: 4,
			ToVersion:   5,
			Description: "already applied on paper only",
			AppliedAt:   nowMS(),
		}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := svc.ensureReady(); err == nil || !strings.Contains(err.Error(), "ledger says") {
		t.Fatalf("expected ledger/data mismatch error, got %v", err)
	}
}

func TestEnsureReadyNormalizesLegacyMigrationLedgerTimestamps(t *testing.T) {
	svc := newTestService(t)
	writeRawData(t, svc, `{"schemaVersion":1,"dataVersion":5,"activeCategoryId":"folder","categories":[{"id":"folder","groups":[],"items":[],"containers":[],"desktop":{"iconLayout":{"rowGap":0,"columnGap":0,"iconScale":0.75}}},{"id":"url","groups":[],"items":[],"containers":[],"desktop":{"iconLayout":{"rowGap":0,"columnGap":0,"iconScale":0.75}}},{"id":"file","groups":[],"items":[],"containers":[],"desktop":{"iconLayout":{"rowGap":0,"columnGap":0,"iconScale":0.75}}}],"updatedAt":"2026-05-12T14:56:25Z"}`)
	legacyLedger := `{
  "schemaVersion": 1,
  "updatedAt": "2026-05-09T16:57:30Z",
  "applied": [
    {
      "id": "legacy-folders-json-to-data-json",
      "fromVersion": 0,
      "toVersion": 1,
      "description": "migrate folders app data into data.json",
      "appliedAt": "2026-05-08T06:54:04Z"
    }
  ]
}`
	if err := os.WriteFile(filepath.Join(svc.dataDir, migrationStateFile), []byte(legacyLedger), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := svc.ensureReady(); err != nil {
		t.Fatal(err)
	}
	state := readJSONMap(t, filepath.Join(svc.dataDir, migrationStateFile))
	if _, ok := state["updatedAt"].(float64); !ok {
		t.Fatalf("expected normalized numeric updatedAt, got %#v", state["updatedAt"])
	}
	applied := state["applied"].([]any)
	record := applied[0].(map[string]any)
	if _, ok := record["appliedAt"].(float64); !ok {
		t.Fatalf("expected normalized numeric appliedAt, got %#v", record["appliedAt"])
	}
}

func TestMigrationRecoveryCopiesDirectoryContents(t *testing.T) {
	svc := newTestService(t)
	iconDir := filepath.Join(svc.dataDir, assetsDir, iconAssetsDir)
	if err := os.MkdirAll(iconDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(iconDir, "one.txt"), []byte("icon"), 0o644); err != nil {
		t.Fatal(err)
	}
	migration := dataMigration{
		ID:          "test recovery directory copy",
		FromVersion: 1,
		ToVersion:   dataVersion,
		Description: "test recovery directory copy",
		Recovery:    migrationRecoverySpec{AffectedPaths: []string{assetsDir}},
	}
	recoveryDir, err := svc.prepareMigrationRecovery(&migration)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(recoveryDir, "files", assetsDir, iconAssetsDir, "one.txt")); err != nil {
		t.Fatalf("expected nested recovery file copy: %v", err)
	}
	plan := readJSONMap(t, filepath.Join(recoveryDir, "plan.json"))
	copied := jsonStringList(t, plan["copiedPaths"])
	for _, wanted := range []string{assetsDir + "/", assetsDir + "/" + iconAssetsDir + "/", assetsDir + "/" + iconAssetsDir + "/one.txt"} {
		if !stringListContains(copied, wanted) {
			t.Fatalf("expected copiedPaths to contain %s, got %#v", wanted, copied)
		}
	}
}

func TestDefaultCollectionsDocHasIndependentWorkspaces(t *testing.T) {
	svc := readyService(t)
	doc, err := svc.readCollections()
	if err != nil {
		t.Fatal(err)
	}
	if doc.ActiveCategoryID != defaultCategoryID || len(doc.Categories) != 4 || !sameStrings(doc.CategoryOrder, defaultCategoryOrder()) {
		t.Fatalf("unexpected default collections doc: %#v", doc)
	}
	for _, id := range []string{"all", "folder", "url", "file"} {
		workspace, _, err := workspaceByID(doc, id)
		if err != nil {
			t.Fatal(err)
		}
		if len(workspace.Groups) != 1 || workspace.Groups[0].ID != defaultGroupID || len(workspace.Items) != 0 || len(workspace.Containers) != 0 {
			t.Fatalf("unexpected default workspace %s: %#v", id, workspace)
		}
	}
}

func TestCollectionsItemsRoundTripAndCategoryIsolation(t *testing.T) {
	svc := readyService(t)

	folderDoc := addCollectionItem(t, svc, "folder", collectionItem{ID: "one", Name: "Projects", Target: folderTarget(`E:\Projects`), GroupID: defaultGroupID})
	if len(folderDoc.Items) != 1 || folderDoc.Items[0].Name != "Projects" || folderDoc.Items[0].Target.Path != `E:\Projects` {
		t.Fatalf("unexpected folder add result: %#v", folderDoc.Items)
	}

	urlDoc := addCollectionItem(t, svc, "url", collectionItem{ID: "site", Name: "Example", Target: urlTarget("https://example.com"), GroupID: defaultGroupID})
	if len(urlDoc.Items) != 1 || urlDoc.Items[0].Target.URL != "https://example.com" {
		t.Fatalf("unexpected url add result: %#v", urlDoc.Items)
	}

	folderDoc = updateCollectionItem(t, svc, "folder", collectionItem{ID: "one", Name: "Code", Target: folderTarget(`E:\Code`), GroupID: defaultGroupID})
	if folderDoc.Items[0].Name != "Code" || folderDoc.Items[0].Target.Path != `E:\Code` {
		t.Fatalf("unexpected update result: %#v", folderDoc.Items[0])
	}

	urlDoc, err := svc.readWorkspaceView("url")
	if err != nil {
		t.Fatal(err)
	}
	if len(urlDoc.Items) != 1 || urlDoc.Items[0].ID != "site" {
		t.Fatalf("url workspace should be isolated from folder updates: %#v", urlDoc.Items)
	}

	folderDoc, err = svc.removeItem("folder", "one")
	if err != nil {
		t.Fatal(err)
	}
	if len(folderDoc.Items) != 0 {
		t.Fatalf("expected empty folder items, got %#v", folderDoc.Items)
	}
}

func TestDesktopLayoutRoundTrip(t *testing.T) {
	svc := readyService(t)
	addCollectionItem(t, svc, "folder", collectionItem{ID: "one", Name: "One", Target: folderTarget(`E:\One`), GroupID: defaultGroupID})
	addCollectionContainer(t, svc, "folder", desktopContainer{ID: "box", Name: "Box", GroupID: defaultGroupID})

	doc, err := svc.saveCollectionDesktopLayouts(categoryDesktopLayoutSavePayload{CategoryID: "folder", GroupID: defaultGroupID, Items: []desktopLayoutPatch{
		{Kind: "item", ID: "one", Layout: folderGridLayout{X: 2, Y: 1}},
		{Kind: "container", ID: "box", Layout: folderGridLayout{X: -2, Y: 3000}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if itemByID(doc, "one").Layout == nil || itemByID(doc, "one").Layout.X != 2 || itemByID(doc, "one").Layout.Y != 1 {
		t.Fatalf("unexpected item layout: %#v", itemByID(doc, "one").Layout)
	}
	if doc.Containers[0].Layout == nil || doc.Containers[0].Layout.X != 0 || doc.Containers[0].Layout.Y != maxLayoutCoord {
		t.Fatalf("unexpected container layout: %#v", doc.Containers[0].Layout)
	}
	doc = updateCollectionItem(t, svc, "folder", collectionItem{ID: "one", Name: "One Renamed", Target: folderTarget(`E:\One`), GroupID: defaultGroupID})
	if itemByID(doc, "one").Layout == nil || itemByID(doc, "one").Layout.X != 2 || itemByID(doc, "one").Layout.Y != 1 {
		t.Fatalf("item update should preserve desktop layout: %#v", itemByID(doc, "one").Layout)
	}
}

func TestDesktopContainerRoundTrip(t *testing.T) {
	svc := readyService(t)
	addCollectionItem(t, svc, "folder", collectionItem{ID: "one", Name: "One", Target: folderTarget(`E:\One`), GroupID: defaultGroupID})
	addCollectionItem(t, svc, "folder", collectionItem{ID: "two", Name: "Two", Target: folderTarget(`E:\Two`), GroupID: defaultGroupID})
	doc := addCollectionContainer(t, svc, "folder", desktopContainer{ID: "box", Name: "Box", GroupID: defaultGroupID})
	if len(doc.Containers) != 1 || doc.Containers[0].ID != "box" {
		t.Fatalf("unexpected container add: %#v", doc.Containers)
	}
	doc = saveCollectionItemContainer(t, svc, "folder", []string{"one"}, "box")
	if containerIDByItem(doc, "one") != "box" || containerIDByItem(doc, "two") != "" {
		t.Fatalf("unexpected item containers: %#v", doc.Items)
	}
	doc, err := svc.removeCollectionContainer("folder", "box")
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Containers) != 0 || containerIDByItem(doc, "one") != "" {
		t.Fatalf("expected removed container to release items: %#v", doc)
	}
}

func TestCreateContainerFromItemsRoundTrip(t *testing.T) {
	svc := readyService(t)
	addCollectionItem(t, svc, "folder", collectionItem{ID: "one", Name: "One", Target: folderTarget(`E:\One`), GroupID: defaultGroupID, Layout: &folderGridLayout{X: 2, Y: 0}})
	addCollectionItem(t, svc, "folder", collectionItem{ID: "two", Name: "Two", Target: folderTarget(`E:\Two`), GroupID: defaultGroupID, Layout: &folderGridLayout{X: 4, Y: 0}})

	doc, err := svc.createCollectionContainerFromItems(categoryCreateContainerFromItemsPayload{CategoryID: "folder", SourceItemID: "one", TargetItemID: "two", Layout: folderGridLayout{X: 4, Y: 0}})
	if err != nil {
		t.Fatal(err)
	}
	assertCreatedContainerFromItems(t, doc, "one", "two", 4)
	if _, err := svc.createCollectionContainerFromItems(categoryCreateContainerFromItemsPayload{CategoryID: "folder", SourceItemID: "one", TargetItemID: "two", Layout: folderGridLayout{}}); err == nil {
		t.Fatal("expected contained target item to be rejected")
	}
}

func TestCreateContainerFromExtractedSourceItem(t *testing.T) {
	svc := readyService(t)
	addCollectionItem(t, svc, "folder", collectionItem{ID: "one", Name: "One", Target: folderTarget(`E:\One`), GroupID: defaultGroupID})
	addCollectionItem(t, svc, "folder", collectionItem{ID: "two", Name: "Two", Target: folderTarget(`E:\Two`), GroupID: defaultGroupID, Layout: &folderGridLayout{X: 3, Y: 0}})
	addCollectionContainer(t, svc, "folder", desktopContainer{ID: "box", Name: "Box", GroupID: defaultGroupID})
	saveCollectionItemContainer(t, svc, "folder", []string{"one"}, "box")
	placeCollectionContainerItems(t, svc, "folder", categoryContainerItemsPlacement{ContainerID: "box", Items: []containerLayoutPatch{{ID: "one", Layout: folderGridLayout{X: 0, Y: 0}}}})

	doc, err := svc.createCollectionContainerFromItems(categoryCreateContainerFromItemsPayload{CategoryID: "folder", SourceItemID: "one", TargetItemID: "two", Layout: folderGridLayout{X: 3, Y: 0}})
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Containers) != 2 || doc.Containers[0].Name != "新建收纳夹（1）" {
		t.Fatalf("unexpected created container: %#v", doc.Containers)
	}
	if containerIDByItem(doc, "one") != doc.Containers[0].ID || containerIDByItem(doc, "two") != doc.Containers[0].ID {
		t.Fatalf("expected source and target in new container: %#v", doc.Items)
	}
	if itemByID(doc, "one").Layout != nil || itemByID(doc, "two").Layout != nil {
		t.Fatalf("expected desktop layouts cleared: %#v", doc.Items)
	}
	if containerLayoutByItem(doc, "one") == nil || containerLayoutByItem(doc, "one").X != 1 || containerLayoutByItem(doc, "two") == nil || containerLayoutByItem(doc, "two").X != 0 {
		t.Fatalf("unexpected container layouts: %#v", doc.Items)
	}
}

func TestCreateContainerFromItemsUsesNextName(t *testing.T) {
	svc := readyService(t)
	addCollectionItem(t, svc, "folder", collectionItem{ID: "one", Name: "One", Target: folderTarget(`E:\One`), GroupID: defaultGroupID})
	addCollectionItem(t, svc, "folder", collectionItem{ID: "two", Name: "Two", Target: folderTarget(`E:\Two`), GroupID: defaultGroupID})
	addCollectionContainer(t, svc, "folder", desktopContainer{ID: "box", Name: "新建收纳夹（1）", GroupID: defaultGroupID})
	doc, err := svc.createCollectionContainerFromItems(categoryCreateContainerFromItemsPayload{CategoryID: "folder", SourceItemID: "one", TargetItemID: "two", Layout: folderGridLayout{X: 1, Y: 1}})
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Containers) != 2 || doc.Containers[0].Name != "新建收纳夹（2）" {
		t.Fatalf("expected next container name, got %#v", doc.Containers)
	}
}

func TestContainerItemsPlacementRoundTrip(t *testing.T) {
	svc := readyService(t)
	addCollectionItem(t, svc, "folder", collectionItem{ID: "one", Name: "One", Target: folderTarget(`E:\One`), GroupID: defaultGroupID})
	addCollectionItem(t, svc, "folder", collectionItem{ID: "two", Name: "Two", Target: folderTarget(`E:\Two`), GroupID: defaultGroupID})
	addCollectionContainer(t, svc, "folder", desktopContainer{ID: "box", Name: "Box", GroupID: defaultGroupID})
	saveCollectionItemContainer(t, svc, "folder", []string{"one"}, "box")

	doc := placeCollectionContainerItems(t, svc, "folder", categoryContainerItemsPlacement{ContainerID: "box", Items: []containerLayoutPatch{{ID: "one", Layout: folderGridLayout{X: 2, Y: 1}}}})
	if containerLayoutByItem(doc, "one") == nil || containerLayoutByItem(doc, "one").X != 2 || containerLayoutByItem(doc, "one").Y != 1 {
		t.Fatalf("unexpected container layout: %#v", itemByID(doc, "one"))
	}

	doc = placeCollectionContainerItems(t, svc, "folder", categoryContainerItemsPlacement{ContainerID: "box", MovedID: "two", Items: []containerLayoutPatch{{ID: "one", Layout: folderGridLayout{X: 0, Y: 0}}, {ID: "two", Layout: folderGridLayout{X: 1, Y: 0}}}})
	if containerIDByItem(doc, "two") != "box" || containerLayoutByItem(doc, "two") == nil || containerLayoutByItem(doc, "two").X != 1 {
		t.Fatalf("expected moved item to be placed atomically: %#v", itemByID(doc, "two"))
	}
	if _, err := svc.placeCollectionContainerItems(categoryContainerItemsPlacement{CategoryID: "folder", ContainerID: "box", Items: []containerLayoutPatch{{ID: "missing", Layout: folderGridLayout{}}}}); err == nil {
		t.Fatal("expected missing item placement to fail")
	}
	doc = saveCollectionItemContainer(t, svc, "folder", []string{"one"}, "")
	if containerLayoutByItem(doc, "one") != nil {
		t.Fatalf("expected moving out to clear container layout: %#v", itemByID(doc, "one"))
	}
}

func TestExtractContainerItemToDesktopRoundTrip(t *testing.T) {
	svc := readyService(t)
	addCollectionItem(t, svc, "folder", collectionItem{ID: "one", Name: "One", Target: folderTarget(`E:\One`), GroupID: defaultGroupID})
	addCollectionItem(t, svc, "folder", collectionItem{ID: "two", Name: "Two", Target: folderTarget(`E:\Two`), GroupID: defaultGroupID, Layout: &folderGridLayout{X: 1, Y: 0}})
	addCollectionContainer(t, svc, "folder", desktopContainer{ID: "box", Name: "Box", GroupID: defaultGroupID, Layout: &folderGridLayout{X: 0, Y: 0}})
	saveCollectionItemContainer(t, svc, "folder", []string{"one"}, "box")
	placeCollectionContainerItems(t, svc, "folder", categoryContainerItemsPlacement{ContainerID: "box", Items: []containerLayoutPatch{{ID: "one", Layout: folderGridLayout{X: 0, Y: 0}}}})

	doc, err := svc.extractCollectionContainerItemToDesktop(categoryExtractContainerItemToDesktopPayload{CategoryID: "folder", ContainerID: "box", ItemID: "one", Items: []desktopLayoutPatch{{Kind: "item", ID: "one", Layout: folderGridLayout{X: 2, Y: 1}}, {Kind: "item", ID: "two", Layout: folderGridLayout{X: 3, Y: 1}}, {Kind: "container", ID: "box", Layout: folderGridLayout{X: 0, Y: 2}}}})
	if err != nil {
		t.Fatal(err)
	}
	if containerIDByItem(doc, "one") != "" || containerLayoutByItem(doc, "one") != nil {
		t.Fatalf("expected extracted item on desktop: %#v", itemByID(doc, "one"))
	}
	if itemByID(doc, "one").Layout == nil || itemByID(doc, "one").Layout.X != 2 || itemByID(doc, "one").Layout.Y != 1 {
		t.Fatalf("unexpected extracted layout: %#v", itemByID(doc, "one"))
	}
	if itemByID(doc, "two").Layout == nil || itemByID(doc, "two").Layout.X != 3 || itemByID(doc, "two").Layout.Y != 1 {
		t.Fatalf("unexpected desktop sibling layout: %#v", itemByID(doc, "two"))
	}
	if doc.Containers[0].Layout == nil || doc.Containers[0].Layout.Y != 2 {
		t.Fatalf("unexpected container layout: %#v", doc.Containers[0].Layout)
	}
}

func TestExtractContainerItemToDesktopRejectsInvalidPatches(t *testing.T) {
	svc := readyService(t)
	addCollectionItem(t, svc, "folder", collectionItem{ID: "one", Name: "One", Target: folderTarget(`E:\One`), GroupID: defaultGroupID})
	addCollectionItem(t, svc, "folder", collectionItem{ID: "two", Name: "Two", Target: folderTarget(`E:\Two`), GroupID: defaultGroupID})
	addCollectionContainer(t, svc, "folder", desktopContainer{ID: "box", Name: "Box", GroupID: defaultGroupID})
	saveCollectionItemContainer(t, svc, "folder", []string{"one", "two"}, "box")

	if _, err := svc.extractCollectionContainerItemToDesktop(categoryExtractContainerItemToDesktopPayload{CategoryID: "folder", ContainerID: "box", ItemID: "one", Items: []desktopLayoutPatch{{Kind: "item", ID: "two", Layout: folderGridLayout{X: 1, Y: 0}}}}); err == nil {
		t.Fatal("expected missing moved item layout to fail")
	}
	if _, err := svc.extractCollectionContainerItemToDesktop(categoryExtractContainerItemToDesktopPayload{CategoryID: "folder", ContainerID: "box", ItemID: "one", Items: []desktopLayoutPatch{{Kind: "item", ID: "one", Layout: folderGridLayout{X: 1, Y: 0}}, {Kind: "item", ID: "two", Layout: folderGridLayout{X: 2, Y: 0}}}}); err == nil || !strings.Contains(err.Error(), "item is not on desktop") {
		t.Fatalf("expected contained sibling desktop layout to fail, got %v", err)
	}
	if _, err := svc.extractCollectionContainerItemToDesktop(categoryExtractContainerItemToDesktopPayload{CategoryID: "folder", ContainerID: "box", ItemID: "missing", Items: []desktopLayoutPatch{{Kind: "item", ID: "missing", Layout: folderGridLayout{X: 1, Y: 0}}}}); err == nil || !strings.Contains(err.Error(), "item not found") {
		t.Fatalf("expected missing item to fail, got %v", err)
	}
}

func TestDesktopIconRoundTrip(t *testing.T) {
	svc := readyService(t)
	addCollectionItem(t, svc, "folder", collectionItem{ID: "one", Name: "One", Target: folderTarget(`E:\One`), GroupID: defaultGroupID})
	doc, err := svc.saveCollectionItemIcon("folder", "one", &desktopIcon{Kind: "color", Color: "#8fa99b"})
	if err != nil {
		t.Fatal(err)
	}
	if doc.Items[0].Icon == nil || doc.Items[0].Icon.Color != "#8FA99B" {
		t.Fatalf("unexpected item icon: %#v", doc.Items[0].Icon)
	}
	if _, err := svc.saveCollectionItemIcon("folder", "missing", &desktopIcon{Kind: "color", Color: "#8FA6B8"}); err == nil {
		t.Fatal("expected missing item icon customization to fail")
	}
	if _, err := svc.saveCollectionItemIcon("folder", "one", &desktopIcon{Kind: "color", Color: "#FF0000"}); err == nil {
		t.Fatal("expected unsupported icon color to fail")
	}
}

func TestItemUpdateInputClearsIconWhenIconIsExplicitNull(t *testing.T) {
	svc := readyService(t)
	addCollectionItem(t, svc, "folder", collectionItem{ID: "one", Name: "One", Target: folderTarget(`E:\One`), GroupID: defaultGroupID, Icon: &desktopIcon{Kind: "color", Color: "#8FA99B"}})

	payload := []byte(`{"id":"one","name":"One","target":{"kind":"folder","path":"E:\\One"},"groupId":"default","pageOrder":0,"createdAt":"","updatedAt":"","createdAtMs":1,"updatedAtMs":1,"icon":null}`)
	var input collectionItemInput
	if err := json.Unmarshal(payload, &input); err != nil {
		t.Fatal(err)
	}
	if !input.IconSet || input.Icon != nil {
		t.Fatalf("expected explicit null icon to be tracked, got iconSet=%v icon=%#v", input.IconSet, input.Icon)
	}
	doc, err := svc.updateItemInput("folder", input)
	if err != nil {
		t.Fatal(err)
	}
	if doc.Items[0].Icon != nil {
		t.Fatalf("expected icon to be cleared, got %#v", doc.Items[0].Icon)
	}
}

func TestDesktopWallpaperRoundTrip(t *testing.T) {
	svc := readyService(t)
	wallpaperAsset := wallpaperAssetsDir + "/0123456789abcdef0123456789abcdef01234567.png"
	iconAsset := iconAssetsDir + "/0123456789abcdef0123456789abcdef01234567.png"

	doc, err := svc.saveCollectionDesktopWallpaper("folder", wallpaperWithPreset("main", wallpaperAsset, desktopWallpaperView{X: 40.123, Y: 60.456, Scale: 1.234}))
	if err != nil {
		t.Fatal(err)
	}
	if doc.Desktop.Wallpaper == nil || doc.Desktop.Wallpaper.ActiveID != "main" || len(doc.Desktop.Wallpaper.Presets) != 1 {
		t.Fatalf("unexpected wallpaper: %#v", doc.Desktop.Wallpaper)
	}
	if doc.Desktop.Wallpaper.Presets[0].AssetID != wallpaperAsset || doc.Desktop.Wallpaper.Presets[0].View.Scale != 1.23 {
		t.Fatalf("unexpected wallpaper preset normalization: %#v", doc.Desktop.Wallpaper.Presets[0])
	}
	if _, err := svc.saveCollectionDesktopWallpaper("folder", wallpaperWithPreset("bad", iconAsset, desktopWallpaperView{X: 50, Y: 50, Scale: 1})); err == nil {
		t.Fatal("expected icon asset id to fail for wallpaper")
	}
	missingActive := wallpaperWithPreset("main", wallpaperAsset, desktopWallpaperView{X: 50, Y: 50, Scale: 1})
	missingActive.ActiveID = "missing"
	if _, err := svc.saveCollectionDesktopWallpaper("folder", missingActive); err == nil {
		t.Fatal("expected missing active wallpaper preset to fail")
	}
	if _, err := svc.saveCollectionDesktopWallpaper("folder", wallpaperWithPreset("main", wallpaperAsset, desktopWallpaperView{X: -1, Y: 50, Scale: 1})); err == nil {
		t.Fatal("expected invalid wallpaper view to fail")
	}
	doc, err = svc.saveCollectionDesktopWallpaper("folder", nil)
	if err != nil {
		t.Fatal(err)
	}
	if doc.Desktop.Wallpaper != nil {
		t.Fatalf("expected wallpaper to be cleared: %#v", doc.Desktop.Wallpaper)
	}
}

func TestDesktopWallpaperSaveSupportsAllView(t *testing.T) {
	svc := readyService(t)
	wallpaperAsset := wallpaperAssetsDir + "/0123456789abcdef0123456789abcdef01234567.png"

	doc := dispatchWallpaperSave(t, svc, "all", wallpaperWithPreset("all-main", wallpaperAsset, desktopWallpaperView{X: 35.678, Y: 64.321, Scale: 1.456}))
	if doc.ID != "all" || doc.Desktop.Wallpaper == nil || doc.Desktop.Wallpaper.ActiveID != "all-main" {
		t.Fatalf("unexpected all view wallpaper: %#v", doc)
	}
	if doc.Desktop.Wallpaper.Presets[0].View.Scale != 1.46 {
		t.Fatalf("unexpected all view wallpaper normalization: %#v", doc.Desktop.Wallpaper.Presets[0].View)
	}

	deck, err := svc.readDesktopWallpaperDeck()
	if err != nil {
		t.Fatal(err)
	}
	wallpapers := map[string]*desktopWallpaper{}
	for _, category := range deck.Categories {
		wallpapers[category.CategoryID] = category.Wallpaper
	}
	if wallpapers["all"] == nil || wallpapers["all"].ActiveID != "all-main" {
		t.Fatalf("expected all view wallpaper in deck: %#v", wallpapers["all"])
	}

	doc = dispatchWallpaperSave(t, svc, "all", nil)
	if doc.ID != "all" || doc.Desktop.Wallpaper != nil {
		t.Fatalf("expected all view wallpaper to be cleared: %#v", doc.Desktop.Wallpaper)
	}
}

func TestDesktopWallpaperDeckIncludesAllCategories(t *testing.T) {
	svc := readyService(t)
	folderAsset := wallpaperAssetsDir + "/0123456789abcdef0123456789abcdef01234567.png"
	urlAsset := wallpaperAssetsDir + "/fedcba9876543210fedcba9876543210fedcba98.png"

	if _, err := svc.saveCollectionDesktopWallpaper("folder", wallpaperWithPreset("folder-main", folderAsset, desktopWallpaperView{X: 50, Y: 50, Scale: 1})); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.saveCollectionDesktopWallpaper("url", wallpaperWithPreset("url-main", urlAsset, desktopWallpaperView{X: 40, Y: 60, Scale: 1.2})); err != nil {
		t.Fatal(err)
	}

	deck, err := svc.readDesktopWallpaperDeck()
	if err != nil {
		t.Fatal(err)
	}
	if deck.SchemaVersion != dataSchemaVersion || deck.DataVersion != dataVersion || len(deck.Categories) != 4 {
		t.Fatalf("unexpected wallpaper deck metadata: %#v", deck)
	}
	wallpapers := map[string]*desktopWallpaper{}
	for _, category := range deck.Categories {
		wallpapers[category.CategoryID] = category.Wallpaper
	}
	if wallpapers["folder"] == nil || wallpapers["folder"].ActiveID != "folder-main" {
		t.Fatalf("expected folder wallpaper in deck: %#v", wallpapers["folder"])
	}
	if wallpapers["url"] == nil || wallpapers["url"].ActiveID != "url-main" {
		t.Fatalf("expected url wallpaper in deck: %#v", wallpapers["url"])
	}
	if wallpapers["file"] != nil {
		t.Fatalf("expected empty file wallpaper: %#v", wallpapers["file"])
	}
}

func TestDesktopIconLayoutRoundTrip(t *testing.T) {
	svc := readyService(t)
	doc, err := svc.readWorkspaceView("folder")
	if err != nil {
		t.Fatal(err)
	}
	if doc.Desktop.IconLayout.RowGap != defaultDesktopIconGap || doc.Desktop.IconLayout.ColumnGap != defaultDesktopIconGap || doc.Desktop.IconLayout.IconScale != defaultDesktopIconScale {
		t.Fatalf("expected default desktop icon layout: %#v", doc.Desktop.IconLayout)
	}

	doc, err = svc.saveCollectionDesktopIconLayout("folder", desktopIconLayout{RowGap: 52, ColumnGap: 64, IconScale: 1.2})
	if err != nil {
		t.Fatal(err)
	}
	if doc.Desktop.IconLayout.RowGap != 52 || doc.Desktop.IconLayout.ColumnGap != 64 || doc.Desktop.IconLayout.IconScale != 1.2 {
		t.Fatalf("unexpected desktop icon layout: %#v", doc.Desktop.IconLayout)
	}
	if _, err := svc.saveCollectionDesktopIconLayout("folder", desktopIconLayout{RowGap: -2, ColumnGap: 38, IconScale: 1}); err == nil {
		t.Fatal("expected negative row gap to fail")
	}
	if _, err := svc.saveCollectionDesktopIconLayout("folder", desktopIconLayout{RowGap: 38, ColumnGap: 80, IconScale: 1}); err == nil {
		t.Fatal("expected too large column gap to fail")
	}
	if _, err := svc.saveCollectionDesktopIconLayout("folder", desktopIconLayout{RowGap: 38, ColumnGap: 38, IconScale: 2}); err == nil {
		t.Fatal("expected too large icon scale to fail")
	}
}

func TestInvalidPersistedDataIsDiagnosedAfterStartup(t *testing.T) {
	svc := newTestService(t)
	doc := defaultCollectionsDoc()
	doc.Categories[0].Desktop.IconLayout.RowGap = -2
	writeRawDoc(t, svc, doc)
	if err := svc.ensureReady(); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.readCollections(); err == nil || !strings.Contains(err.Error(), "desktop icon row gap") {
		t.Fatalf("expected row gap read error, got %v", err)
	}
	if health := svc.health(); health.Data.OK || !strings.Contains(health.Data.Error, "desktop icon row gap") {
		t.Fatalf("expected row gap health error, got %#v", health)
	}
}

func TestMissingCurrentBaselineFieldIsDiagnosedAfterStartup(t *testing.T) {
	svc := newTestService(t)
	missingAllView := `{"schemaVersion":1,"dataVersion":8,"activeCategoryId":"folder","categoryOrder":["all","folder","url","file"],"categories":[{"id":"folder","groups":[{"id":"default","name":"默认"}],"items":[],"containers":[],"desktop":{"iconLayout":{"rowGap":0,"columnGap":0,"iconScale":0.75}}},{"id":"url","groups":[{"id":"default","name":"默认"}],"items":[],"containers":[],"desktop":{"iconLayout":{"rowGap":0,"columnGap":0,"iconScale":0.75}}},{"id":"file","groups":[{"id":"default","name":"默认"}],"items":[],"containers":[],"desktop":{"iconLayout":{"rowGap":0,"columnGap":0,"iconScale":0.75}}}],"updatedAt":"2026-01-01T00:00:00Z"}`
	writeRawData(t, svc, missingAllView)
	if err := svc.ensureReady(); err == nil || !strings.Contains(err.Error(), "allView") {
		t.Fatalf("expected missing all view migration error, got %v", err)
	}
}

func TestCategoryOrderSavePersistsAndOrdersWorkspaces(t *testing.T) {
	svc := readyService(t)

	doc, err := svc.saveCategoryOrder([]string{"url", "all", "file", "folder"})
	if err != nil {
		t.Fatal(err)
	}
	if !sameStrings(doc.CategoryOrder, []string{"url", "all", "file", "folder"}) {
		t.Fatalf("unexpected workspace view category order: %#v", doc.CategoryOrder)
	}
	persisted, err := svc.readCollections()
	if err != nil {
		t.Fatal(err)
	}
	if !sameStrings(persisted.CategoryOrder, []string{"url", "all", "file", "folder"}) {
		t.Fatalf("unexpected persisted category order: %#v", persisted.CategoryOrder)
	}
	if got := []string{persisted.Categories[0].ID, persisted.Categories[1].ID, persisted.Categories[2].ID, persisted.Categories[3].ID}; !sameStrings(got, []string{"url", "all", "file", "folder"}) {
		t.Fatalf("expected categories to follow categoryOrder, got categories=%#v order=%#v", got, persisted.CategoryOrder)
	}
	if _, err := svc.saveUIState(foldersUIState{ActiveCategoryID: "folder", GroupIDByCategory: map[string]string{"all": defaultGroupID, "folder": defaultGroupID, "url": defaultGroupID, "file": defaultGroupID}}); err != nil {
		t.Fatal(err)
	}
	folderDoc, err := svc.saveCategoryOrder([]string{"all", "url", "file", "folder"})
	if err != nil {
		t.Fatal(err)
	}
	persisted, err = svc.readCollections()
	if err != nil {
		t.Fatal(err)
	}
	if folderDoc.ID != "folder" || persisted.ActiveCategoryID != "folder" {
		t.Fatalf("expected explicit active category to control returned view, got doc=%#v persisted=%#v", folderDoc.ID, persisted.ActiveCategoryID)
	}
	if _, err := svc.saveCategoryOrder([]string{"url", "url", "file", "folder"}); err == nil || !strings.Contains(err.Error(), "duplicate") {
		t.Fatalf("expected duplicate category order error, got %v", err)
	}
}

func TestUIStateKeyboardNavOriginPersistsAndValidates(t *testing.T) {
	svc := readyService(t)
	initial, err := svc.readCollections()
	if err != nil {
		t.Fatal(err)
	}
	if initial.UIState.KeyboardNavOrigin != defaultKeyboardNavOrigin {
		t.Fatalf("expected default keyboardNavOrigin %q, got %q", defaultKeyboardNavOrigin, initial.UIState.KeyboardNavOrigin)
	}

	for _, origin := range []string{"top-right", "bottom-left", "bottom-right", "top-left"} {
		saved, err := svc.saveUIState(foldersUIState{
			ActiveCategoryID:  "all",
			GroupIDByCategory: initial.UIState.GroupIDByCategory,
			KeyboardNavOrigin: origin,
		})
		if err != nil {
			t.Fatalf("save origin %q: %v", origin, err)
		}
		if saved.KeyboardNavOrigin != origin {
			t.Fatalf("expected saved origin %q, got %q", origin, saved.KeyboardNavOrigin)
		}
	}

	if _, err := svc.saveUIState(foldersUIState{
		ActiveCategoryID:  "folder",
		GroupIDByCategory: initial.UIState.GroupIDByCategory,
		KeyboardNavOrigin: "bottom-right",
	}); err != nil {
		t.Fatal(err)
	}
	// Saving UI state without specifying keyboardNavOrigin preserves existing value.
	preserved, err := svc.saveUIState(foldersUIState{
		ActiveCategoryID:  "url",
		GroupIDByCategory: initial.UIState.GroupIDByCategory,
	})
	if err != nil {
		t.Fatal(err)
	}
	if preserved.KeyboardNavOrigin != "bottom-right" {
		t.Fatalf("expected omitted keyboardNavOrigin to be preserved, got %q", preserved.KeyboardNavOrigin)
	}
	// Workspace mutations preserve keyboardNavOrigin.
	view, err := svc.addCollectionGroup("folder", collectionGroup{ID: "work", Name: "工作"})
	if err != nil {
		t.Fatal(err)
	}
	if view.UIState.KeyboardNavOrigin != "bottom-right" {
		t.Fatalf("expected workspace write to preserve keyboardNavOrigin, got %q", view.UIState.KeyboardNavOrigin)
	}
	// Invalid corner is rejected.
	if _, err := svc.saveUIState(foldersUIState{
		ActiveCategoryID:  "all",
		GroupIDByCategory: initial.UIState.GroupIDByCategory,
		KeyboardNavOrigin: "center",
	}); err == nil || !strings.Contains(err.Error(), "keyboardNavOrigin") {
		t.Fatalf("expected invalid keyboardNavOrigin error, got %v", err)
	}
}

func TestUIStateTargetKindOrderPersistsAndValidates(t *testing.T) {
	svc := readyService(t)
	initial, err := svc.readCollections()
	if err != nil {
		t.Fatal(err)
	}
	expectedDefault := []string{"url", "folder", "file"}
	if strings.Join(initial.UIState.TargetKindOrder, ",") != strings.Join(expectedDefault, ",") {
		t.Fatalf("expected default targetKindOrder %v, got %v", expectedDefault, initial.UIState.TargetKindOrder)
	}

	customOrder := []string{"file", "url", "folder"}
	saved, err := svc.saveUIState(foldersUIState{
		ActiveCategoryID:  "all",
		GroupIDByCategory: initial.UIState.GroupIDByCategory,
		TargetKindOrder:   customOrder,
	})
	if err != nil {
		t.Fatalf("save custom targetKindOrder: %v", err)
	}
	if strings.Join(saved.TargetKindOrder, ",") != strings.Join(customOrder, ",") {
		t.Fatalf("expected saved targetKindOrder %v, got %v", customOrder, saved.TargetKindOrder)
	}

	// Saving UI state without targetKindOrder preserves the persisted order.
	preserved, err := svc.saveUIState(foldersUIState{
		ActiveCategoryID:  "folder",
		GroupIDByCategory: initial.UIState.GroupIDByCategory,
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(preserved.TargetKindOrder, ",") != strings.Join(customOrder, ",") {
		t.Fatalf("expected omitted targetKindOrder to be preserved, got %v", preserved.TargetKindOrder)
	}

	// Workspace writes preserve targetKindOrder.
	view, err := svc.addCollectionGroup("all", collectionGroup{ID: "work-order", Name: "排序测试组"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(view.UIState.TargetKindOrder, ",") != strings.Join(customOrder, ",") {
		t.Fatalf("expected workspace write to preserve targetKindOrder, got %v", view.UIState.TargetKindOrder)
	}

	// Invalid permutations are rejected.
	for _, invalid := range [][]string{
		{"url", "folder"},
		{"url", "url", "file"},
		{"url", "folder", "unknown"},
	} {
		if _, err := svc.saveUIState(foldersUIState{
			ActiveCategoryID:  "all",
			GroupIDByCategory: initial.UIState.GroupIDByCategory,
			TargetKindOrder:   invalid,
		}); err == nil || !strings.Contains(err.Error(), "targetKindOrder") {
			t.Fatalf("expected invalid targetKindOrder error for %v, got %v", invalid, err)
		}
	}
}

func TestUIStateSaveReconcilesStaleGroupsAndPersistsAllCategories(t *testing.T) {
	svc := readyService(t)
	if _, err := svc.addCollectionGroup("folder", collectionGroup{ID: "temp", Name: "临时"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.saveUIState(foldersUIState{
		ActiveCategoryID:  "url",
		GroupIDByCategory: map[string]string{"all": defaultGroupID, "folder": "temp", "url": defaultGroupID, "file": defaultGroupID},
	}); err != nil {
		t.Fatal(err)
	}
	// Simulate another client/CLI removing folder's previously remembered group.
	if _, err := svc.removeCollectionGroup("folder", "temp"); err != nil {
		t.Fatal(err)
	}

	// Switching category with a stale other-category group ID must still persist activeCategoryId and heal the stale slot.
	saved, err := svc.saveUIState(foldersUIState{
		ActiveCategoryID:  "all",
		GroupIDByCategory: map[string]string{"all": defaultGroupID, "folder": "temp", "url": defaultGroupID, "file": defaultGroupID},
	})
	if err != nil {
		t.Fatalf("expected saveUIState with stale non-active group to succeed, got %v", err)
	}
	if saved.ActiveCategoryID != "all" || saved.GroupIDByCategory["folder"] != defaultGroupID {
		t.Fatalf("unexpected reconciled ui state: %#v", saved)
	}

	// Empty category (0 groups) must reconcile cleanly to "".
	if _, err := svc.removeCollectionGroup("file", defaultGroupID); err != nil {
		t.Fatal(err)
	}
	for _, cat := range []string{"folder", "url", "file", "all"} {
		next, err := svc.saveUIState(foldersUIState{ActiveCategoryID: cat})
		if err != nil {
			t.Fatalf("save active category %q failed: %v", cat, err)
		}
		if next.ActiveCategoryID != cat || next.GroupIDByCategory["file"] != "" {
			t.Fatalf("unexpected ui state for %q: %#v", cat, next)
		}
		persisted, err := svc.readCollections()
		if err != nil {
			t.Fatal(err)
		}
		if persisted.UIState.ActiveCategoryID != cat {
			t.Fatalf("expected persisted activeCategoryId %q, got %q", cat, persisted.UIState.ActiveCategoryID)
		}
	}

	// Invalid category ID or invalid group map key is still rejected.
	if _, err := svc.saveUIState(foldersUIState{ActiveCategoryID: "invalid"}); err == nil {
		t.Fatal("expected invalid activeCategoryId to fail")
	}
	if _, err := svc.saveUIState(foldersUIState{ActiveCategoryID: "all", GroupIDByCategory: map[string]string{"bogus": defaultGroupID}}); err == nil {
		t.Fatal("expected invalid group category key to fail")
	}

	// Category order save honors explicit requested view category.
	if _, err := svc.saveUIState(foldersUIState{ActiveCategoryID: "folder"}); err != nil {
		t.Fatal(err)
	}
	allView, err := svc.saveCategoryOrderForView([]string{"url", "all", "folder", "file"}, "all")
	if err != nil {
		t.Fatal(err)
	}
	if allView.ID != "all" {
		t.Fatalf("expected saveCategoryOrderForView to return requested category all, got %q", allView.ID)
	}
}

func TestCurrentBaselineRejectsInvalidReferencesAndDuplicates(t *testing.T) {
	svc := readyService(t)

	invalidContainerRef := defaultCollectionsDoc()
	invalidContainerRef.Categories[0].Items = []collectionItem{{ID: "one", Name: "One", Target: folderTarget("E:/One"), GroupID: defaultGroupID, ContainerID: "missing", CreatedAtMS: 1, UpdatedAtMS: 1}}
	writeRawDoc(t, svc, invalidContainerRef)
	if _, err := svc.readCollections(); err == nil || !strings.Contains(err.Error(), "container not found") {
		t.Fatalf("expected missing container error, got %v", err)
	}

	duplicateItem := defaultCollectionsDoc()
	duplicateItem.Categories[0].Items = []collectionItem{{ID: "one", Name: "One", Target: folderTarget("E:/One"), GroupID: defaultGroupID, CreatedAtMS: 1, UpdatedAtMS: 1}, {ID: "one", Name: "Two", Target: folderTarget("E:/Two"), GroupID: defaultGroupID, CreatedAtMS: 2, UpdatedAtMS: 2}}
	writeRawDoc(t, svc, duplicateItem)
	if _, err := svc.readCollections(); err == nil || !strings.Contains(err.Error(), "duplicate item id") {
		t.Fatalf("expected duplicate item error, got %v", err)
	}

	invalidLayout := defaultCollectionsDoc()
	invalidLayout.Categories[0].Items = []collectionItem{{ID: "one", Name: "One", Target: folderTarget("E:/One"), GroupID: defaultGroupID, CreatedAtMS: 1, UpdatedAtMS: 1, Layout: &folderGridLayout{X: -1, Y: 0}}}
	writeRawDoc(t, svc, invalidLayout)
	if _, err := svc.readCollections(); err == nil || !strings.Contains(err.Error(), "layout x") {
		t.Fatalf("expected invalid layout error, got %v", err)
	}
}

func TestCollectionItemValidationRequiresTargetAndValidGroup(t *testing.T) {
	svc := readyService(t)
	if _, err := svc.addItem("folder", collectionItem{ID: "one", Name: "Projects", Target: collectionTarget{Kind: "folder"}, GroupID: defaultGroupID}); err == nil {
		t.Fatal("expected missing folder path to fail")
	}
	if _, err := svc.addItem("folder", collectionItem{ID: "one", Name: "Projects", Target: folderTarget(`E:\Projects`), GroupID: "missing"}); err == nil {
		t.Fatal("expected missing group to fail")
	}
	if _, err := svc.addItem("url", collectionItem{ID: "site", Name: "Bad", Target: collectionTarget{Kind: "url", URL: "ftp://example.com"}, GroupID: defaultGroupID}); err == nil {
		t.Fatal("expected unsupported url protocol to fail")
	}
	if _, err := svc.addItem("folder", collectionItem{ID: "site", Name: "Wrong", Target: urlTarget("https://example.com"), GroupID: defaultGroupID}); err == nil {
		t.Fatal("expected category and target mismatch to fail")
	}
	// The "all" category accepts folder, url, and file targets natively.
	allView, err := svc.addItem("all", collectionItem{ID: "all-folder", Name: "AllFolder", Target: folderTarget(`E:\Projects`), GroupID: defaultGroupID})
	if err != nil {
		t.Fatalf("expected all category to accept folder target: %v", err)
	}
	allView, err = svc.addItem("all", collectionItem{ID: "all-url", Name: "AllURL", Target: urlTarget("https://example.com"), GroupID: defaultGroupID})
	if err != nil {
		t.Fatalf("expected all category to accept url target: %v", err)
	}
	allView, err = svc.addItem("all", collectionItem{ID: "all-file", Name: "AllFile", Target: collectionTarget{Kind: "file", Path: `E:\Notes\readme.md`}, GroupID: defaultGroupID})
	if err != nil {
		t.Fatalf("expected all category to accept file target: %v", err)
	}
	if len(allView.Items) != 3 {
		t.Fatalf("expected 3 mixed-kind items in all category, got %#v", allView.Items)
	}
}

func TestGroupsRoundTripAndDeleteMovesItemsToRemainingGroup(t *testing.T) {
	svc := readyService(t)
	doc, err := svc.addCollectionGroup("folder", collectionGroup{ID: "work", Name: "工作"})
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Groups) != 2 {
		t.Fatalf("expected group added: %#v", doc.Groups)
	}
	doc = addCollectionItem(t, svc, "folder", collectionItem{ID: "one", Name: "Projects", Target: folderTarget(`E:\Projects`), GroupID: "work"})
	doc, err = svc.updateCollectionGroup("folder", collectionGroup{ID: "work", Name: "项目"})
	if err != nil {
		t.Fatal(err)
	}
	if doc.Groups[1].Name != "项目" {
		t.Fatalf("expected group rename: %#v", doc.Groups[1])
	}
	doc, err = svc.removeCollectionGroup("folder", "work")
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Groups) != 1 || itemByID(doc, "one").GroupID != defaultGroupID {
		t.Fatalf("expected item moved to default: %#v", doc)
	}
	doc, err = svc.addCollectionGroup("folder", collectionGroup{ID: "archive", Name: "归档"})
	if err != nil {
		t.Fatal(err)
	}
	doc, err = svc.removeCollectionGroup("folder", defaultGroupID)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Groups) != 1 || doc.Groups[0].ID != "archive" || itemByID(doc, "one").GroupID != "archive" {
		t.Fatalf("expected default group to be removable and item moved to remaining group: %#v", doc)
	}
}

func TestRemovingLastGroupAllowsOnlyEmptyWorkspace(t *testing.T) {
	svc := readyService(t)

	if _, err := svc.removeCollectionGroup("folder", defaultGroupID); err != nil {
		t.Fatal(err)
	}
	doc, err := svc.readWorkspaceView("folder")
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Groups) != 0 {
		t.Fatalf("expected empty workspace to allow removing the last group: %#v", doc.Groups)
	}

	doc, err = svc.addCollectionGroup("folder", collectionGroup{ID: "work", Name: "工作"})
	if err != nil {
		t.Fatal(err)
	}
	doc = addCollectionItem(t, svc, "folder", collectionItem{ID: "one", Name: "Projects", Target: folderTarget(`E:\Projects`), GroupID: "work"})
	if _, err := svc.removeCollectionGroup("folder", "work"); err == nil {
		t.Fatal("expected removing the last non-empty group to fail")
	}
}

func TestGroupIDGenerationDoesNotDependOnDisplayName(t *testing.T) {
	svc := readyService(t)
	doc, err := svc.addCollectionGroup("folder", collectionGroup{Name: "项目资料"})
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Groups) != 2 || doc.Groups[1].Name != "项目资料" || doc.Groups[1].ID == "" {
		t.Fatalf("expected generated group id with preserved display name: %#v", doc.Groups)
	}
	if strings.Contains(doc.Groups[1].ID, "项目") || len(doc.Groups[1].ID) > 32 {
		t.Fatalf("expected safe generated group id, got %q", doc.Groups[1].ID)
	}
	doc, err = svc.addCollectionGroup("folder", collectionGroup{ID: "another-project", Name: "项目资料"})
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Groups) != 3 || doc.Groups[1].Name != doc.Groups[2].Name || doc.Groups[1].ID == doc.Groups[2].ID {
		t.Fatalf("expected group identity to be independent from display name: %#v", doc.Groups)
	}
}

func TestGroupOrderSavePersistsExactWorkspaceOrder(t *testing.T) {
	svc := readyService(t)
	if _, err := svc.addCollectionGroup("folder", collectionGroup{ID: "work", Name: "工作"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.addCollectionGroup("folder", collectionGroup{ID: "design", Name: "设计"}); err != nil {
		t.Fatal(err)
	}

	doc, err := svc.saveCollectionGroupOrder("folder", []string{"design", defaultGroupID, "work"})
	if err != nil {
		t.Fatal(err)
	}
	if got := []string{doc.Groups[0].ID, doc.Groups[1].ID, doc.Groups[2].ID}; !sameStrings(got, []string{"design", defaultGroupID, "work"}) {
		t.Fatalf("unexpected workspace view group order: %#v", got)
	}
	persisted, err := svc.readCollections()
	if err != nil {
		t.Fatal(err)
	}
	workspace, _, err := workspaceByID(persisted, "folder")
	if err != nil {
		t.Fatal(err)
	}
	if got := []string{workspace.Groups[0].ID, workspace.Groups[1].ID, workspace.Groups[2].ID}; !sameStrings(got, []string{"design", defaultGroupID, "work"}) {
		t.Fatalf("unexpected persisted group order: %#v", got)
	}
	if _, err := svc.saveCollectionGroupOrder("folder", []string{"design", "design", "work"}); err == nil || !strings.Contains(err.Error(), "duplicate") {
		t.Fatalf("expected duplicate group order error, got %v", err)
	}
	if _, err := svc.saveCollectionGroupOrder("folder", []string{"design", defaultGroupID}); err == nil || !strings.Contains(err.Error(), "every group") {
		t.Fatalf("expected missing group order error, got %v", err)
	}
}

func TestItemGroupTransferUsesSingleOwnership(t *testing.T) {
	svc := readyService(t)
	if _, err := svc.addCollectionGroup("folder", collectionGroup{ID: "work", Name: "工作"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.addCollectionGroup("folder", collectionGroup{ID: "design", Name: "设计"}); err != nil {
		t.Fatal(err)
	}
	addCollectionItem(t, svc, "folder", collectionItem{ID: "one", Name: "Projects", Target: folderTarget(`E:\Projects`), GroupID: defaultGroupID, Layout: &folderGridLayout{X: 2, Y: 0}})
	doc, err := svc.moveItemToGroup(itemGroupTransferPayload{CategoryID: "folder", ID: "one", GroupID: "work"})
	if err != nil {
		t.Fatal(err)
	}
	if itemByID(doc, "one").GroupID != "work" || itemByID(doc, "one").Layout != nil {
		t.Fatalf("expected moved item to have single work ownership and cleared desktop layout: %#v", itemByID(doc, "one"))
	}
	doc, err = svc.copyItemToGroup(itemGroupTransferPayload{CategoryID: "folder", ID: "one", GroupID: "design"})
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Items) != 2 {
		t.Fatalf("expected copied item to create an independent item: %#v", doc.Items)
	}
	var copied *collectionItem
	for i := range doc.Items {
		if doc.Items[i].ID != "one" {
			copied = &doc.Items[i]
		}
	}
	if copied == nil || copied.GroupID != "design" || copied.ContainerID != "" || copied.Layout != nil || copied.ContainerLayout != nil {
		t.Fatalf("expected copied item to have isolated design ownership: %#v", copied)
	}
	if _, err := svc.copyItemToGroup(itemGroupTransferPayload{CategoryID: "folder", ID: "one", GroupID: "work"}); err == nil {
		t.Fatal("expected copying to the same group to fail")
	}
}

func TestRemovingGroupMovesDesktopObjectsToFirstRemainingGroup(t *testing.T) {
	svc := readyService(t)
	if _, err := svc.addCollectionGroup("folder", collectionGroup{ID: "work", Name: "工作"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.addCollectionGroup("folder", collectionGroup{ID: "design", Name: "设计"}); err != nil {
		t.Fatal(err)
	}
	addCollectionItem(t, svc, "folder", collectionItem{ID: "one", Name: "Projects", Target: folderTarget(`E:\Projects`), GroupID: "work", Layout: &folderGridLayout{X: 1, Y: 0}})
	addCollectionContainer(t, svc, "folder", desktopContainer{ID: "box", Name: "Box", GroupID: "work", Layout: &folderGridLayout{X: 2, Y: 0}})
	saveCollectionItemContainer(t, svc, "folder", []string{"one"}, "box")
	placeCollectionContainerItems(t, svc, "folder", categoryContainerItemsPlacement{ContainerID: "box", Items: []containerLayoutPatch{{ID: "one", Layout: folderGridLayout{X: 0, Y: 0}}}})
	doc, err := svc.removeCollectionGroup("folder", "work")
	if err != nil {
		t.Fatal(err)
	}
	if itemByID(doc, "one").GroupID != defaultGroupID || itemByID(doc, "one").ContainerID != "" || itemByID(doc, "one").ContainerLayout != nil || itemByID(doc, "one").Layout != nil {
		t.Fatalf("expected removed group item to return to first remaining desktop cleanly: %#v", itemByID(doc, "one"))
	}
	if doc.Containers[0].GroupID != defaultGroupID || doc.Containers[0].Layout != nil {
		t.Fatalf("expected removed group container to return to first remaining desktop cleanly: %#v", doc.Containers[0])
	}
}

func newTestService(t *testing.T) *service {
	t.Helper()
	t.Setenv("FW_APP_DATA_DIR", t.TempDir())
	svc, err := newService()
	if err != nil {
		t.Fatal(err)
	}
	return svc
}

func readyService(t *testing.T) *service {
	t.Helper()
	svc := newTestService(t)
	if err := svc.ensureReady(); err != nil {
		t.Fatal(err)
	}
	return svc
}

func assertCreatedContainerFromItems(t *testing.T, doc categoryWorkspaceView, sourceID string, targetID string, layoutX int) {
	t.Helper()
	if len(doc.Containers) != 1 || doc.Containers[0].Name != "新建收纳夹（1）" {
		t.Fatalf("unexpected created container: %#v", doc.Containers)
	}
	if doc.Containers[0].Layout == nil || doc.Containers[0].Layout.X != layoutX || doc.Containers[0].Layout.Y != 0 {
		t.Fatalf("unexpected created container layout: %#v", doc.Containers[0].Layout)
	}
	if containerIDByItem(doc, sourceID) != doc.Containers[0].ID || containerIDByItem(doc, targetID) != doc.Containers[0].ID {
		t.Fatalf("expected both items in new container: %#v", doc.Items)
	}
	if itemByID(doc, sourceID).Layout != nil || itemByID(doc, targetID).Layout != nil {
		t.Fatalf("expected desktop layouts cleared: %#v", doc.Items)
	}
	if containerLayoutByItem(doc, targetID) == nil || containerLayoutByItem(doc, targetID).X != 0 || containerLayoutByItem(doc, sourceID) == nil || containerLayoutByItem(doc, sourceID).X != 1 {
		t.Fatalf("unexpected container item layouts: %#v", doc.Items)
	}
}

func addCollectionItem(t *testing.T, svc *service, categoryID string, item collectionItem) categoryWorkspaceView {
	t.Helper()
	doc, err := svc.addItem(categoryID, item)
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

func updateCollectionItem(t *testing.T, svc *service, categoryID string, item collectionItem) categoryWorkspaceView {
	t.Helper()
	doc, err := svc.updateItem(categoryID, item)
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

func addCollectionContainer(t *testing.T, svc *service, categoryID string, container desktopContainer) categoryWorkspaceView {
	t.Helper()
	doc, err := svc.addCollectionContainer(categoryID, container)
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

func saveCollectionItemContainer(t *testing.T, svc *service, categoryID string, ids []string, containerID string) categoryWorkspaceView {
	t.Helper()
	doc, err := svc.saveCollectionItemContainer(categoryID, ids, containerID)
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

func placeCollectionContainerItems(t *testing.T, svc *service, categoryID string, payload categoryContainerItemsPlacement) categoryWorkspaceView {
	t.Helper()
	payload.CategoryID = categoryID
	doc, err := svc.placeCollectionContainerItems(payload)
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

func folderTarget(path string) collectionTarget {
	return collectionTarget{Kind: "folder", Path: path}
}

func urlTarget(rawURL string) collectionTarget {
	return collectionTarget{Kind: "url", URL: rawURL}
}

func wallpaperWithPreset(id string, assetID string, view desktopWallpaperView) *desktopWallpaper {
	return &desktopWallpaper{
		ActiveID: id,
		Presets: []desktopWallpaperPreset{{
			ID:      id,
			Name:    "主壁纸",
			AssetID: assetID,
			View:    view,
		}},
	}
}

func dispatchWallpaperSave(t *testing.T, svc *service, categoryID string, wallpaper *desktopWallpaper) categoryWorkspaceView {
	t.Helper()
	payload, err := json.Marshal(categoryWallpaperPayload{CategoryID: categoryID, Wallpaper: wallpaper})
	if err != nil {
		t.Fatal(err)
	}
	result, err := svc.dispatch(context.Background(), "collections.desktop.wallpaper.save", payload, nil)
	if err != nil {
		t.Fatal(err)
	}
	doc, ok := result.(categoryWorkspaceView)
	if !ok {
		t.Fatalf("unexpected wallpaper save result: %#v", result)
	}
	return doc
}

func writeRawData(t *testing.T, svc *service, data string) {
	t.Helper()
	if err := os.MkdirAll(svc.dataDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(svc.dataDir, dataFile), []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

func writeRawDoc(t *testing.T, svc *service, doc collectionsDoc) {
	t.Helper()
	payload, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	writeRawData(t, svc, string(payload))
}

func readJSONMap(t *testing.T, path string) map[string]any {
	t.Helper()
	payload, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var value map[string]any
	if err := json.Unmarshal(payload, &value); err != nil {
		t.Fatal(err)
	}
	return value
}

func jsonStringList(t *testing.T, value any) []string {
	t.Helper()
	items, ok := value.([]any)
	if !ok {
		t.Fatalf("expected JSON array of strings, got %#v", value)
	}
	out := make([]string, 0, len(items))
	for _, item := range items {
		text, ok := item.(string)
		if !ok {
			t.Fatalf("expected JSON string item, got %#v", item)
		}
		out = append(out, text)
	}
	return out
}

func stringListContains(items []string, wanted string) bool {
	for _, item := range items {
		if item == wanted {
			return true
		}
	}
	return false
}

func sameStrings(left []string, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	for i := range left {
		if left[i] != right[i] {
			return false
		}
	}
	return true
}

func assertRecoveryPackageCount(t *testing.T, svc *service, count int) {
	t.Helper()
	packageDirs := recoveryPackageDirs(t, svc)
	if len(packageDirs) != count {
		t.Fatalf("expected %d recovery packages, got %d", count, len(packageDirs))
	}
}

func recoveryPackageDirs(t *testing.T, svc *service) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(svc.dataDir, recoveryDirName))
	if err != nil {
		t.Fatalf("expected recovery packages: %v", err)
	}
	dirs := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			dirs = append(dirs, filepath.Join(svc.dataDir, recoveryDirName, entry.Name()))
		}
	}
	return dirs
}

func containerIDByItem(doc categoryWorkspaceView, id string) string {
	item := itemByID(doc, id)
	if item == nil {
		return ""
	}
	return item.ContainerID
}

func containerLayoutByItem(doc categoryWorkspaceView, id string) *folderGridLayout {
	item := itemByID(doc, id)
	if item == nil {
		return nil
	}
	return item.ContainerLayout
}

func itemByID(doc categoryWorkspaceView, id string) *collectionItem {
	for i := range doc.Items {
		if doc.Items[i].ID == id {
			return &doc.Items[i]
		}
	}
	return nil
}

func mustTinyPNG(t *testing.T) []byte {
	t.Helper()
	bytes, err := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAFgwJ/l5aC5QAAAABJRU5ErkJggg==")
	if err != nil {
		t.Fatal(err)
	}
	return bytes
}
