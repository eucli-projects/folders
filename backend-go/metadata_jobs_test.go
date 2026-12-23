package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func metadataFixture(t *testing.T, gate <-chan struct{}, calls *atomic.Int32) *httptest.Server {
	t.Helper()
	png := mustTinyPNG(t)
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/doc", "/slow", "/next":
			if calls != nil {
				calls.Add(1)
			}
			if r.URL.Path == "/slow" {
				select {
				case <-gate:
				case <-r.Context().Done():
					return
				}
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			fmt.Fprintf(w, `<title>示例文章 %s</title><link rel="icon" href="/tab.png">`, r.URL.Path)
		case "/tab.png":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(png)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(site.Close)
	return site
}

func metadataService(t *testing.T) *service {
	t.Helper()
	svc := readyService(t)
	t.Cleanup(svc.startMetadata())
	return svc
}

func metadataCall(svc *service, method string, input any) (any, error) {
	b, err := json.Marshal(input)
	if err != nil {
		return nil, err
	}
	return svc.dispatch(context.Background(), method, b, nil)
}

func addWeb(t *testing.T, svc *service, id, raw, name string, icon *desktopIcon) collectionItem {
	t.Helper()
	v, err := metadataCall(svc, "collections.items.add", map[string]any{"categoryId": "url", "item": collectionItem{ID: id, Name: name, GroupID: defaultGroupID, Target: urlTarget(raw), Icon: icon}})
	if err != nil {
		t.Fatal(err)
	}
	return *itemByID(v.(categoryWorkspaceView), id)
}
func waitMetadata(t *testing.T, svc *service) categoryWorkspaceView {
	t.Helper()
	done := make(chan struct{})
	go func() { svc.metadata.wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(6 * time.Second):
		t.Fatal("metadata tasks did not finish")
	}
	svc.mu.Lock()
	defer svc.mu.Unlock()
	view, err := svc.readWorkspaceView("url")
	if err != nil {
		t.Fatal(err)
	}
	return view
}

func TestMetadataDoesNotBlockOrOverwrite(t *testing.T) {
	gate := make(chan struct{})
	release := sync.OnceFunc(func() { close(gate) })
	defer release()
	var calls atomic.Int32
	site := metadataFixture(t, gate, &calls)
	svc := metadataService(t)
	addWeb(t, svc, "custom", site.URL+"/doc", "自选", &desktopIcon{Kind: "color", Color: "#8FA99B"})
	if calls.Load() != 0 {
		t.Fatal("manual fields should not trigger a request")
	}
	original := addWeb(t, svc, "article", site.URL+"/slow", "", nil)
	if original.Name == "" || original.Icon != nil {
		t.Fatal("missing initial record")
	}
	edit := map[string]any{"id": "article", "target": original.Target, "groupId": "default", "name": "保留我"}
	if _, err := metadataCall(svc, "collections.items.update", map[string]any{"categoryId": "url", "item": edit}); err != nil {
		t.Fatal(err)
	}
	addWeb(t, svc, "picked", site.URL+"/slow", "", nil)
	if _, err := metadataCall(svc, "collections.icon.save", map[string]any{"categoryId": "url", "id": "picked", "icon": desktopIcon{Kind: "color", Color: "#8FA99B"}}); err != nil {
		t.Fatal(err)
	}
	addWeb(t, svc, "gone", site.URL+"/slow", "", nil)
	if _, err := metadataCall(svc, "collections.items.remove", map[string]any{"categoryId": "url", "id": "gone"}); err != nil {
		t.Fatal(err)
	}
	addWeb(t, svc, "moved", site.URL+"/slow", "", nil)
	if _, err := metadataCall(svc, "collections.items.update", map[string]any{"categoryId": "url", "item": map[string]any{"id": "moved", "groupId": "default", "target": urlTarget(site.URL + "/next")}}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 5; i++ {
		addWeb(t, svc, fmt.Sprintf("fast-%d", i), site.URL+"/doc", "", nil)
	}
	release()
	view := waitMetadata(t, svc)
	if len(view.Items) != 9 {
		t.Fatalf("lost or resurrected items: %d", len(view.Items))
	}
	a := itemByID(view, "article")
	b := itemByID(view, "picked")
	c := itemByID(view, "moved")
	d := itemByID(view, "custom")
	if a.Name != "保留我" || a.Icon == nil || b.Name != "示例文章 /slow" || b.Icon == nil || b.Icon.Kind != "color" || c.Name != "示例文章 /next" || d.Name != "自选" || d.Icon.Kind != "color" {
		t.Fatal(a, b, c, d)
	}
	for i := 0; i < 5; i++ {
		it := itemByID(view, fmt.Sprintf("fast-%d", i))
		if it.Icon == nil || it.Name != "示例文章 /doc" {
			t.Fatal(it)
		}
	}
}

func TestHostAddsCompleteURL(t *testing.T) {
	site := metadataFixture(t, nil, nil)
	svc := metadataService(t)
	_, err := executeTextSelectionAddCollection(context.Background(), svc, map[string]any{
		"target":     site.URL + "/doc",
		"categoryId": "url",
		"groupId":    defaultGroupID,
	})
	if err != nil {
		t.Fatal(err)
	}
	v := waitMetadata(t, svc)
	if len(v.Items) != 1 || v.Items[0].Name != "示例文章 /doc" || v.Items[0].Icon == nil || !strings.HasPrefix(v.Items[0].Icon.AssetID, "icons/") {
		t.Fatal(v)
	}
}

func TestHistoryRequiresPreviewAndRespectsCustomFields(t *testing.T) {
	var calls atomic.Int32
	site := metadataFixture(t, nil, &calls)
	svc := readyService(t)
	legacy := addWeb(t, svc, "old", site.URL+"/doc", "", nil)
	addWeb(t, svc, "protected", site.URL+"/doc", legacy.Name, &desktopIcon{Kind: "color", Color: "#8FA99B"})
	addWeb(t, svc, "custom", site.URL+"/doc", "不要改名", nil)
	doc, err := svc.readCollections()
	if err != nil {
		t.Fatal(err)
	}
	ws, _, err := workspaceByID(doc, "url")
	if err != nil {
		t.Fatal(err)
	}
	ws.Items[0].WebNameSource = ""
	if err := svc.writeCollections(doc); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(svc.startMetadata())
	raw, err := metadataCall(svc, "collections.metadata.preview", metadataRequest{})
	if err != nil {
		t.Fatal(err)
	}
	plans := raw.([]metadataPlan)
	if len(plans) != 2 || plans[0].ID != "old" || !plans[0].Ambiguous || plans[1].Fields.Title || calls.Load() != 0 {
		t.Fatal(plans)
	}
	start := func(req metadataRequest) error {
		_, e := metadataCall(svc, "collections.metadata.start", req)
		return e
	}
	if start(metadataRequest{Selection: []metadataSelection{{ID: "custom", Version: plans[1].Version, Fields: metadataFields{Title: true}}}}) == nil {
		t.Fatal("batch allowed a custom title")
	}
	req := metadataRequest{Selection: []metadataSelection{{ID: "old", Version: plans[0].Version, Fields: metadataFields{Title: true}}, {ID: "custom", Version: plans[1].Version, Fields: metadataFields{Icon: true}}}}
	if err := start(req); err != nil {
		t.Fatal(err)
	}
	view := waitMetadata(t, svc)
	if itemByID(view, "old").Icon != nil || itemByID(view, "old").Name != "示例文章 /doc" || itemByID(view, "custom").Icon == nil || itemByID(view, "custom").Name != "不要改名" {
		t.Fatal("wrong field modified")
	}
	if start(req) == nil {
		t.Fatal("accepted stale preview")
	}
	single, err := metadataCall(svc, "collections.metadata.preview", metadataRequest{ID: "protected"})
	if err != nil {
		t.Fatal(err)
	}
	plan := single.([]metadataPlan)[0]
	if err := start(metadataRequest{ID: plan.ID, Selection: []metadataSelection{{ID: plan.ID, Version: plan.Version, Fields: metadataFields{Title: true}}}}); err != nil {
		t.Fatal(err)
	}
	updated := itemByID(waitMetadata(t, svc), plan.ID)
	if updated.Name != "示例文章 /doc" || updated.Icon.Kind != "color" {
		t.Fatal(updated)
	}
}

func TestMetadataWorksForAllCategoryURLItems(t *testing.T) {
	site := metadataFixture(t, nil, nil)
	svc := metadataService(t)

	// Adding a URL item directly in "all" auto-fetches title and icon.
	if _, err := metadataCall(svc, "collections.items.add", map[string]any{
		"categoryId": "all",
		"item":       collectionItem{ID: "all-web-1", Name: "", GroupID: defaultGroupID, Target: urlTarget(site.URL + "/doc")},
	}); err != nil {
		t.Fatal(err)
	}
	waitMetadata(t, svc)
	allView, err := svc.readWorkspaceView("all")
	if err != nil {
		t.Fatal(err)
	}
	item := itemByID(allView, "all-web-1")
	if item == nil || item.Name != "示例文章 /doc" || item.Icon == nil || !strings.HasPrefix(item.Icon.AssetID, "icons/") {
		t.Fatalf("expected auto metadata completion in all category, got %+v", item)
	}

	// Manual preview & start for a custom-named URL item in "all".
	if _, err := metadataCall(svc, "collections.items.add", map[string]any{
		"categoryId": "all",
		"item":       collectionItem{ID: "all-web-2", Name: "手动名", GroupID: defaultGroupID, Target: urlTarget(site.URL + "/next"), Icon: &desktopIcon{Kind: "color", Color: "#8FA99B"}},
	}); err != nil {
		t.Fatal(err)
	}
	raw, err := metadataCall(svc, "collections.metadata.preview", metadataRequest{CategoryID: "all", ID: "all-web-2"})
	if err != nil {
		t.Fatal(err)
	}
	plans := raw.([]metadataPlan)
	if len(plans) != 1 || plans[0].ID != "all-web-2" {
		t.Fatalf("unexpected all-category metadata preview: %+v", plans)
	}
	if _, err := metadataCall(svc, "collections.metadata.start", metadataRequest{
		CategoryID: "all",
		ID:         plans[0].ID,
		Selection:  []metadataSelection{{ID: plans[0].ID, Version: plans[0].Version, Fields: metadataFields{Title: true}}},
	}); err != nil {
		t.Fatal(err)
	}
	waitMetadata(t, svc)
	allView, err = svc.readWorkspaceView("all")
	if err != nil {
		t.Fatal(err)
	}
	item2 := itemByID(allView, "all-web-2")
	if item2 == nil || item2.Name != "示例文章 /next" || item2.Icon == nil || item2.Icon.Kind != "color" {
		t.Fatalf("expected manual metadata refresh in all category, got %+v", item2)
	}
}
