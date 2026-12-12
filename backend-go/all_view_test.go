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
	if len(view.Groups) != 1 || len(view.Items) != 1 || view.Items[0].GroupID != defaultGroupID || view.Items[0].SourceItemID != ref.ItemID || view.Items[0].Layout.Y != 7 {
		t.Fatalf("lost selection: %+v", view)
	}
	assertRecoveryPackageCount(t, svc, 1)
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
