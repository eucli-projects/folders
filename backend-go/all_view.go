package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"slices"
	"strings"
)

func defaultAllGroups() []collectionGroup {
	return []collectionGroup{{ID: defaultGroupID, Name: "全部"}}
}

func allWorkspaceView(doc collectionsDoc) (categoryWorkspaceView, error) {
	workspace, err := buildAllCategoryWorkspace(doc)
	if err != nil {
		return categoryWorkspaceView{}, err
	}
	return workspaceView(doc, workspace), nil
}

func buildAllCategoryWorkspace(doc collectionsDoc) (categoryWorkspace, error) {
	itemByRef := sourceItemByAllViewRef(doc.Categories)
	items := make([]collectionItem, 0, len(doc.AllView.Items))
	for _, ref := range doc.AllView.Items {
		item, ok := itemByRef[allViewRefKey(ref.CategoryID, ref.ItemID)]
		if !ok {
			return categoryWorkspace{}, fmt.Errorf("all view source item not found: %s", allViewRefKey(ref.CategoryID, ref.ItemID))
		}
		item.ID = allViewItemID(ref)
		item.SourceCategoryID = ref.CategoryID
		item.SourceItemID = ref.ItemID
		item.GroupID = ref.GroupID
		item.ContainerID = ""
		item.ContainerLayout = nil
		item.Layout = ref.Layout
		item.PageOrder = ref.PageOrder
		items = append(items, item)
	}
	return categoryWorkspace{ID: "all", Groups: doc.AllView.Groups, Items: items, Containers: []desktopContainer{}, Desktop: doc.AllView.Desktop}, nil
}

func sourceItemByAllViewRef(categories []categoryWorkspace) map[string]collectionItem {
	items := map[string]collectionItem{}
	for _, workspace := range categories {
		for _, item := range workspace.Items {
			items[allViewRefKey(workspace.ID, item.ID)] = item
		}
	}
	return items
}

func allViewRefKey(categoryID string, itemID string) string {
	return normalizeCategoryID(categoryID) + ":" + strings.TrimSpace(itemID)
}

func allViewItemID(ref allViewItemReference) string {
	sum := sha256.Sum256([]byte(ref.GroupID + ":" + allViewRefKey(ref.CategoryID, ref.ItemID)))
	return fmt.Sprintf("all-%x", sum[:12])
}

func normalizeAllCategoryView(raw allCategoryView, categories []categoryWorkspace) (allCategoryView, error) {
	groups, err := normalizeGroups(raw.Groups)
	if err != nil {
		return allCategoryView{}, fmt.Errorf("allView: %w", err)
	}
	itemByRef := sourceItemByAllViewRef(categories)
	items := make([]allViewItemReference, 0, len(raw.Items))
	seen := map[string]bool{}
	for index, item := range raw.Items {
		categoryID := normalizeCategoryID(item.CategoryID)
		itemID := strings.TrimSpace(item.ItemID)
		key := allViewRefKey(categoryID, itemID)
		if categoryID == "" || itemID == "" {
			return allCategoryView{}, fmt.Errorf("allView.items[%d]: categoryId and itemId are required", index)
		}
		group, err := normalizeGroupID(item.GroupID, groups)
		if err != nil {
			return allCategoryView{}, fmt.Errorf("allView.items[%d]: %w", index, err)
		}
		membership := group + ":" + key
		if seen[membership] {
			return allCategoryView{}, fmt.Errorf("allView.items[%d]: duplicate source item: %s", index, key)
		}
		if _, ok := itemByRef[key]; !ok {
			return allCategoryView{}, fmt.Errorf("allView.items[%d]: source item not found: %s", index, key)
		}
		if item.PageOrder < 0 {
			return allCategoryView{}, fmt.Errorf("allView.items[%d]: pageOrder must be non-negative", index)
		}
		var layout *folderGridLayout
		if item.Layout != nil {
			normalizedLayout, err := validateGridLayout(*item.Layout)
			if err != nil {
				return allCategoryView{}, fmt.Errorf("allView.items[%d]: %w", index, err)
			}
			layout = &normalizedLayout
		}
		items = append(items, allViewItemReference{GroupID: group, CategoryID: categoryID, ItemID: itemID, PageOrder: item.PageOrder, Layout: layout})
		seen[membership] = true
	}
	desktop, err := normalizeDesktopState(raw.Desktop)
	if err != nil {
		return allCategoryView{}, fmt.Errorf("allView.desktop: %w", err)
	}
	return allCategoryView{Groups: groups, Items: items, Desktop: desktop}, nil
}

// 复用分组和布局操作；全部视图只持久化来源、组内顺序和位置。
func (svc *service) updateViewWorkspace(category string, mutate func(*categoryWorkspace) error) (categoryWorkspaceView, error) {
	if normalizeViewCategoryID(category) != "all" {
		return svc.updateWorkspace(category, mutate)
	}
	doc, err := svc.readCollections()
	if err != nil {
		return categoryWorkspaceView{}, err
	}
	view, err := buildAllCategoryWorkspace(doc)
	if err != nil {
		return categoryWorkspaceView{}, err
	}
	if err := mutate(&view); err != nil {
		return categoryWorkspaceView{}, err
	}
	refs := make([]allViewItemReference, 0, len(view.Items))
	for _, item := range view.Items {
		refs = append(refs, allViewItemReference{GroupID: item.GroupID, CategoryID: item.SourceCategoryID, ItemID: item.SourceItemID, Layout: item.Layout, PageOrder: item.PageOrder})
	}
	doc.AllView.Groups, doc.AllView.Items = view.Groups, refs
	return svc.commitWorkspace(doc, view)
}

func (svc *service) saveAllViewSelection(groupID string, items []allViewSelectionItem) (categoryWorkspaceView, error) {
	if items == nil {
		return categoryWorkspaceView{}, errors.New("all view selection requires items")
	}
	return svc.updateViewWorkspace("all", func(view *categoryWorkspace) error {
		if !hasGroup(view.Groups, groupID) {
			return fmt.Errorf("all view group not found: %s", groupID)
		}
		selected := map[string]allViewSelectionItem{}
		for _, ref := range items {
			key := allViewRefKey(ref.CategoryID, ref.ItemID)
			if _, ok := selected[key]; ok {
				return fmt.Errorf("duplicate selection: %s", key)
			}
			selected[key] = ref
		}
		// 保留留选项的位置，只移除当前分组中取消勾选的引用。
		view.Items = slices.DeleteFunc(view.Items, func(item collectionItem) bool {
			if item.GroupID != groupID {
				return false
			}
			key := allViewRefKey(item.SourceCategoryID, item.SourceItemID)
			_, keep := selected[key]
			delete(selected, key)
			return !keep
		})
		order := nextPageOrder(workspaceDoc(*view), groupID)
		for _, ref := range items {
			if _, ok := selected[allViewRefKey(ref.CategoryID, ref.ItemID)]; ok {
				view.Items = append(view.Items, collectionItem{GroupID: groupID, SourceCategoryID: ref.CategoryID, SourceItemID: ref.ItemID, PageOrder: order})
				order++
			}
		}
		return nil
	})
}

// 原收藏移除时同步清理每个组中的引用，读取既有数据时仍严格拒绝悬空引用。
func pruneMissingSources(doc *collectionsDoc, workspace categoryWorkspace) {
	if len(doc.AllView.Items) == 0 {
		return
	}
	ids := make(map[string]bool, len(workspace.Items))
	for _, item := range workspace.Items {
		ids[item.ID] = true
	}
	doc.AllView.Items = slices.DeleteFunc(doc.AllView.Items, func(ref allViewItemReference) bool { return ref.CategoryID == workspace.ID && !ids[ref.ItemID] })
}

// 组解散时，接收组已有同一图标则保留接收组的布局。
func mergeDuplicateReferences(workspace *categoryWorkspace, removed string) {
	target := ""
	for _, g := range workspace.Groups {
		if g.ID != removed {
			target = g.ID
			break
		}
	}
	if target == "" {
		return
	}
	present := map[string]bool{}
	for _, item := range workspace.Items {
		if item.GroupID == target {
			present[allViewRefKey(item.SourceCategoryID, item.SourceItemID)] = true
		}
	}
	workspace.Items = slices.DeleteFunc(workspace.Items, func(item collectionItem) bool {
		return item.GroupID == removed && present[allViewRefKey(item.SourceCategoryID, item.SourceItemID)]
	})
}
