package main

import (
	"encoding/json"
	"testing"
)

func seedAllView(t *testing.T, svc *service) allViewSelectionItem {
	t.Helper()
	added, err := svc.addItem("url", collectionItem{Name: "文档", GroupID: defaultGroupID, Target: collectionTarget{Kind: "url", URL: "https://example.com/docs"}})
	if err != nil {
		t.Fatal(err)
	}
	ref := allViewSelectionItem{CategoryID: "url", ItemID: added.Items[0].ID}
	view, err := svc.saveAllViewSelection(defaultGroupID, []allViewSelectionItem{ref})
	if err != nil {
		t.Fatal(err)
	}
	_, err = svc.saveCollectionDesktopLayouts(categoryDesktopLayoutSavePayload{CategoryID: "all", GroupID: defaultGroupID, Items: []desktopLayoutPatch{{Kind: "item", ID: view.Items[0].ID, Layout: folderGridLayout{X: 3, Y: 7}}}})
	if err != nil {
		t.Fatal(err)
	}
	return ref
}

func TestAllViewMigrationPreservesSelection(t *testing.T) {
	svc := readyService(t)
	ref := seedAllView(t, svc)
	doc, err := svc.readCollections()
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	var legacy map[string]any
	if err := json.Unmarshal(data, &legacy); err != nil {
		t.Fatal(err)
	}
	legacy["dataVersion"] = 9
	all := legacy["allView"].(map[string]any)
	delete(all, "groups")
	delete(all, "containers")
	delete(all["items"].([]any)[0].(map[string]any), "groupId")
	data, err = json.Marshal(legacy)
	if err != nil {
		t.Fatal(err)
	}
	writeRawData(t, svc, string(data))
	if err := svc.ensureReady(); err != nil {
		t.Fatal(err)
	}
	view, err := svc.readWorkspaceView("all")
	if err != nil {
		t.Fatal(err)
	}
	if len(view.Groups) != 1 || len(view.Items) != 1 || len(view.Containers) != 0 || view.Items[0].GroupID != defaultGroupID || view.Items[0].SourceItemID != ref.ItemID || view.Items[0].Layout.Y != 7 {
		t.Fatalf("lost selection: %+v", view)
	}
	assertRecoveryPackageCount(t, svc, 2)
}

func TestAllGroupsIndependentSelectionAndLayout(t *testing.T) {
	svc := readyService(t)
	ref := seedAllView(t, svc)
	view, err := svc.addCollectionGroup("all", collectionGroup{ID: "study", Name: "学习"})
	if err != nil {
		t.Fatal(err)
	}
	state := view.UIState
	state.GroupIDByCategory["all"] = "study"
	if _, err = svc.saveUIState(state); err != nil {
		t.Fatal(err)
	}
	if _, err = svc.saveCollectionGroupOrder("all", []string{"study", defaultGroupID}); err != nil {
		t.Fatal(err)
	}
	original := view.Items[0].ID
	view, err = svc.copyItemToGroup(itemGroupTransferPayload{CategoryID: "all", ID: original, GroupID: "study"})
	if err != nil {
		t.Fatal(err)
	}
	if len(view.Items) != 2 || view.Items[1].ID == original || view.Items[1].Layout != nil || view.Groups[0].ID != "study" || view.UIState.GroupIDByCategory["all"] != "study" {
		t.Fatalf("copy: %+v", view)
	}
	if _, err = svc.saveCollectionDesktopLayouts(categoryDesktopLayoutSavePayload{CategoryID: "all", GroupID: "study", Items: []desktopLayoutPatch{{Kind: "item", ID: original}}}); err == nil {
		t.Fatal("layout crossed groups")
	}
	view, err = svc.saveAllViewSelection("study", []allViewSelectionItem{})
	if err != nil || len(view.Items) != 1 || view.Items[0].Layout.X != 3 {
		t.Fatalf("other group changed: %+v %v", view, err)
	}
	if _, err = svc.saveAllViewSelection("study", []allViewSelectionItem{ref, ref}); err == nil {
		t.Fatal("duplicate accepted")
	}
	if _, err = svc.saveAllViewSelection("study", []allViewSelectionItem{ref}); err != nil {
		t.Fatal(err)
	}
	view, err = svc.removeCollectionGroup("all", "study")
	if err != nil || len(view.Items) != 1 || view.Items[0].Layout.Y != 7 || view.UIState.GroupIDByCategory["all"] != defaultGroupID {
		t.Fatalf("merge: %+v %v", view, err)
	}
	source, err := svc.readWorkspaceView("url")
	if err != nil || len(source.Items) != 1 || source.Items[0].GroupID != defaultGroupID {
		t.Fatal("source changed")
	}
	if _, err = svc.removeItem("url", ref.ItemID); err != nil {
		t.Fatal(err)
	}
	view, err = svc.readWorkspaceView("all")
	if err != nil || len(view.Items) != 0 {
		t.Fatal("orphan reference")
	}
}

func TestAllViewV10ToV11MigrationAndContainers(t *testing.T) {
	svc := readyService(t)
	ref := seedAllView(t, svc)
	doc, err := svc.readCollections()
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	var v10 map[string]any
	if err := json.Unmarshal(data, &v10); err != nil {
		t.Fatal(err)
	}
	v10["dataVersion"] = 10
	delete(v10["allView"].(map[string]any), "containers")
	rawV10, err := json.Marshal(v10)
	if err != nil {
		t.Fatal(err)
	}
	writeRawData(t, svc, string(rawV10))
	if err := svc.ensureReady(); err != nil {
		t.Fatal(err)
	}
	assertRecoveryPackageCount(t, svc, 1)

	// Container lifecycle inside all-view.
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
	// Selection save keeps container membership intact.
	view, err = svc.saveAllViewSelection(defaultGroupID, []allViewSelectionItem{ref})
	if err != nil || view.Items[0].ContainerID != cid || view.Items[0].ContainerLayout.Y != 2 {
		t.Fatalf("selection lost container: %+v %v", view.Items, err)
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

func TestCopyGroupToAllViewPreservesContainersAndSource(t *testing.T) {
	svc := readyService(t)
	urlView, err := svc.addCollectionGroup("url", collectionGroup{ID: "res", Name: "资源"})
	if err != nil {
		t.Fatal(err)
	}
	_ = urlView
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

	res, err := svc.copyGroupToAllView("url", "res", "", "")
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
		t.Fatalf("missing mirrored container: %+v", allView.Containers)
	}
	inBox := 0
	for _, it := range allView.Items {
		if it.SourceItemID == a2.Items[1].ID && it.ContainerID == allView.Containers[0].ID {
			inBox++
		}
		if it.SourceItemID == a1.Items[0].ID && it.ContainerID != "" {
			t.Fatalf("desktop item unexpectedly in container: %+v", it)
		}
	}
	if inBox != 1 {
		t.Fatalf("expected tutorial item in mirrored container: %+v", allView.Items)
	}
	// Idempotent second run.
	res2, err := svc.copyGroupToAllView("url", "res", "", "")
	if err != nil || res2.CreatedGroup || res2.ContainersReused != 1 || res2.ItemsAdded != 0 || res2.ItemsSkipped != 2 {
		t.Fatalf("expected idempotent copy-group: %+v %v", res2, err)
	}
	// Source untouched.
	srcAfter, err := svc.readWorkspaceView("url")
	if err != nil || len(srcAfter.Groups) != 2 || len(srcAfter.Containers) != 1 || len(srcAfter.Items) != 2 {
		t.Fatalf("source modified: %+v %v", srcAfter, err)
	}
}
