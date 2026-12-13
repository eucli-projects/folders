package main

import (
	"fmt"
	"slices"
	"strings"
	"time"

	control "fast-window-folders-control"
)

type mutationResult struct {
	ID   string
	Data any
}

func (svc *service) externalMutation(doc collectionsDoc, path string, a control.Args) (mutationResult, error) {
	if path == "category/reorder" {
		order, err := splitCSV(a["order"])
		if err != nil {
			return mutationResult{}, err
		}
		view, err := svc.saveCategoryOrder(order)
		return mutationResult{Data: view.CategoryOrder}, err
	}
	if path == "all-view/copy-group" {
		return svc.externalCopyGroupToAll(doc, a)
	}
	if path == "layout/import" {
		return svc.externalLayoutApplySnapshot(doc, a, false)
	}
	if path == "layout/restore" {
		return svc.externalLayoutApplySnapshot(doc, a, true)
	}
	category := a["category"]
	if strings.HasPrefix(path, "all-view/") {
		category = "all"
	}
	ws, err := externalWorkspace(doc, category)
	if err != nil {
		return mutationResult{}, err
	}
	switch {
	case path == "layout/set":
		return svc.externalLayoutSet(ws, a)
	case path == "layout/swap":
		return svc.externalLayoutSwap(ws, a)
	case strings.HasPrefix(path, "group/"):
		return svc.externalGroupMutation(ws, path, a)
	case strings.HasPrefix(path, "container/"):
		return svc.externalContainerMutation(ws, path, a)
	case path == "all-view/add":
		return svc.externalAllViewAdd(doc, ws, a)
	case path == "all-view/move":
		return svc.externalItemMove(ws, a)
	case path == "all-view/copy":
		return svc.externalItemCopy(ws, a)
	case path == "all-view/remove":
		return svc.externalItemRemove(ws, a)
	default:
		return svc.externalItemMutation(ws, path, a)
	}
}

func (svc *service) externalGroupMutation(ws categoryWorkspace, path string, a control.Args) (mutationResult, error) {
	var (
		view categoryWorkspaceView
		id   string
		err  error
	)
	switch path {
	case "group/add":
		view, err = svc.addCollectionGroup(ws.ID, collectionGroup{Name: a["name"]})
		if err == nil {
			g := view.Groups[len(view.Groups)-1]
			return mutationResult{g.ID, g}, nil
		}
	case "group/rename":
		id, err = resolveGroupID(ws.Groups, a["id"])
		if err == nil {
			view, err = svc.updateCollectionGroup(ws.ID, collectionGroup{ID: id, Name: a["name"]})
		}
	case "group/remove":
		id, err = resolveGroupID(ws.Groups, a["id"])
		if err == nil {
			view, err = svc.removeCollectionGroup(ws.ID, id)
		}
	case "group/reorder":
		order, e := resolveGroupOrder(ws.Groups, a["order"])
		if e != nil {
			return mutationResult{}, e
		}
		view, err = svc.saveCollectionGroupOrder(ws.ID, order)
		if err == nil {
			return mutationResult{Data: view.Groups}, nil
		}
	default:
		return mutationResult{}, fmt.Errorf("未定义的写操作: %s", path)
	}
	if err != nil {
		return mutationResult{}, err
	}
	return mutationResult{ID: id, Data: map[string]string{"status": "saved"}}, nil
}

func resolveGroupOrder(groups []collectionGroup, raw string) ([]string, error) {
	tokens, err := splitCSV(raw)
	if err != nil {
		return nil, err
	}
	order := make([]string, 0, len(tokens))
	for _, token := range tokens {
		gid, err := resolveGroupID(groups, token)
		if err != nil {
			return nil, err
		}
		order = append(order, gid)
	}
	return order, nil
}

func (svc *service) externalItemMutation(ws categoryWorkspace, path string, a control.Args) (mutationResult, error) {
	switch path {
	case "item/add":
		return svc.externalItemAdd(ws, a)
	case "item/update":
		return svc.externalItemUpdate(ws, a)
	case "item/remove":
		return svc.externalItemRemove(ws, a)
	case "item/move":
		return svc.externalItemMove(ws, a)
	case "item/copy":
		return svc.externalItemCopy(ws, a)
	case "item/reorder":
		return svc.externalItemReorder(ws, a)
	default:
		return mutationResult{}, fmt.Errorf("未定义的写操作: %s", path)
	}
}

func (svc *service) externalItemAdd(ws categoryWorkspace, a control.Args) (mutationResult, error) {
	groupID, err := resolveGroupID(ws.Groups, a["group"])
	if err != nil {
		return mutationResult{}, err
	}
	containerID := ""
	if rawC := a["container"]; rawC != "" {
		c, err := resolveContainer(ws.Containers, groupID, rawC)
		if err != nil {
			return mutationResult{}, err
		}
		containerID = c.ID
	}
	explicitCoord, err := parseOptionalExplicitCoord(a)
	if err != nil {
		return mutationResult{}, err
	}
	policy := firstNonEmpty(strings.TrimSpace(a["on-conflict"]), "error")
	if explicitCoord != nil {
		surface := gridSurfaceKey{categoryID: ws.ID, groupID: groupID, containerID: containerID}
		if err := resolveSingleCreateSlot(ws, surface, &explicitCoord, policy); err != nil {
			return mutationResult{}, err
		}
	}
	item := collectionItem{
		ID:          uniqueCollectionItemID(ws.Items, time.Now().UnixMilli()),
		Name:        a["name"],
		GroupID:     groupID,
		ContainerID: containerID,
		Target:      collectionTarget{Kind: ws.ID, Path: a["path"], URL: a["url"]},
	}
	if explicitCoord != nil {
		if containerID != "" {
			item.ContainerLayout = cloneLayoutPtr(explicitCoord)
		} else {
			item.Layout = cloneLayoutPtr(explicitCoord)
		}
	}
	view, err := svc.addItem(ws.ID, item)
	if err != nil {
		return mutationResult{}, err
	}
	added := view.Items[len(view.Items)-1]
	return mutationResult{added.ID, enrichViewItem(view, added)}, nil
}

func (svc *service) externalItemUpdate(ws categoryWorkspace, a control.Args) (mutationResult, error) {
	item, err := resolveItem(ws, "", a["id"])
	if err != nil {
		return mutationResult{}, err
	}
	if name, ok := a["name"]; ok {
		item.Name = name
	}
	if p, ok := a["path"]; ok {
		item.Target.Path = p
	}
	if u, ok := a["url"]; ok {
		item.Target.URL = u
	}
	item.UpdatedAtMS = 0
	item.UpdatedAt = ""
	_, nameSet := a["name"]
	if _, err := svc.saveItemEdit(ws.ID, item, nameSet, false); err != nil {
		return mutationResult{}, err
	}
	return mutationResult{ID: item.ID, Data: map[string]string{"status": "saved"}}, nil
}

func (svc *service) externalItemRemove(ws categoryWorkspace, a control.Args) (mutationResult, error) {
	ids, err := resolveItemIDs(ws, "", a["id"])
	if err != nil {
		return mutationResult{}, err
	}
	if len(ids) == 1 {
		if _, err := svc.removeItem(ws.ID, ids[0]); err != nil {
			return mutationResult{}, err
		}
		return mutationResult{ID: ids[0], Data: map[string]string{"status": "saved"}}, nil
	}
	removeSet := map[string]bool{}
	for _, id := range ids {
		removeSet[id] = true
	}
	_, err = svc.updateViewWorkspace(ws.ID, func(work *categoryWorkspace) error {
		work.Items = slices.DeleteFunc(work.Items, func(item collectionItem) bool { return removeSet[item.ID] })
		return nil
	})
	if err != nil {
		return mutationResult{}, err
	}
	if ws.ID == "url" {
		for _, id := range ids {
			svc.forgetMetadata(id)
		}
	}
	return batchResult(ids, nil), nil
}

func (svc *service) externalItemMove(ws categoryWorkspace, a control.Args) (mutationResult, error) {
	groupID, err := resolveGroupID(ws.Groups, a["group"])
	if err != nil {
		return mutationResult{}, err
	}
	containerID := ""
	if rawC := a["container"]; rawC != "" {
		c, err := resolveContainer(ws.Containers, groupID, rawC)
		if err != nil {
			return mutationResult{}, err
		}
		containerID = c.ID
	}
	ids, err := resolveItemIDs(ws, "", a["id"])
	if err != nil {
		return mutationResult{}, err
	}
	explicitCoord, err := parseOptionalExplicitCoord(a)
	if err != nil {
		return mutationResult{}, err
	}
	if explicitCoord != nil && len(ids) > 1 {
		return mutationResult{}, fmt.Errorf("批量移动多个收藏时不能指定单一 --x/--y，请使用 --keep-layout 或 layout set --items")
	}
	keepLayout := parseOptionalKeepLayout(a, false)
	policy := firstNonEmpty(strings.TrimSpace(a["on-conflict"]), "error")
	nextIDs := make([]string, 0, len(ids))
	_, err = svc.updateViewWorkspace(ws.ID, func(work *categoryWorkspace) error {
		return applyExternalItemMove(work, ids, groupID, containerID, keepLayout, explicitCoord, policy, &nextIDs)
	})
	if err != nil {
		return mutationResult{}, err
	}
	if len(nextIDs) == 1 {
		return mutationResult{ID: nextIDs[0], Data: map[string]string{"status": "saved"}}, nil
	}
	return batchResult(nextIDs, nil), nil
}

func applyExternalItemMove(work *categoryWorkspace, ids []string, groupID, containerID string, keepLayout bool, explicitCoord *folderGridLayout, policy string, nextIDs *[]string) error {
	targetSurface := gridSurfaceKey{categoryID: work.ID, groupID: groupID, containerID: containerID}
	movingKeys := make(map[gridObjectKey]bool, len(ids))
	planned := make(map[string]*folderGridLayout, len(ids))
	allSameSurface := true
	for _, id := range ids {
		item, err := workspaceItemByID(*work, id)
		if err != nil {
			return err
		}
		sameSurface := item.GroupID == groupID && item.ContainerID == containerID
		if !sameSurface {
			allSameSurface = false
		}
		movingKeys[gridObjectKey{categoryID: work.ID, kind: "item", id: id}] = true
		planned[id] = desiredMovedItemLayout(item, containerID, sameSurface, keepLayout, explicitCoord)
	}
	swappedUpdates, err := validateMoveBatchSlots(*work, targetSurface, ids, movingKeys, planned, allSameSurface, policy)
	if err != nil {
		return err
	}
	now, nowStr := time.Now().UnixMilli(), nowText()
	for _, id := range ids {
		for i := range work.Items {
			if work.Items[i].ID != id {
				continue
			}
			if work.Items[i].GroupID != groupID {
				work.Items[i].GroupID = groupID
				work.Items[i].PageOrder = nextPageOrder(workspaceDoc(*work), groupID)
			}
			work.Items[i].ContainerID = containerID
			if containerID != "" {
				work.Items[i].Layout = nil
				work.Items[i].ContainerLayout = cloneLayoutPtr(planned[id])
			} else {
				work.Items[i].ContainerLayout = nil
				work.Items[i].Layout = cloneLayoutPtr(planned[id])
			}
			work.Items[i].UpdatedAtMS, work.Items[i].UpdatedAt = now, nowStr
			nextID := id
			if work.ID == "all" {
				nextID = allViewItemID(allViewItemReference{CategoryID: work.Items[i].SourceCategoryID, ItemID: work.Items[i].SourceItemID, GroupID: groupID})
			}
			*nextIDs = append(*nextIDs, nextID)
			break
		}
	}
	for obj, nextLayout := range swappedUpdates {
		applyObjectLayoutUpdate(work, containerID, obj, true, nextLayout, false, 0, now, nowStr)
	}
	return nil
}

func desiredMovedItemLayout(item collectionItem, targetContainer string, sameSurface, keepLayout bool, explicitCoord *folderGridLayout) *folderGridLayout {
	if explicitCoord != nil {
		return cloneLayoutPtr(explicitCoord)
	}
	if keepLayout {
		if targetContainer != "" {
			if item.ContainerLayout != nil {
				return cloneLayoutPtr(item.ContainerLayout)
			}
			return cloneLayoutPtr(item.Layout)
		}
		if item.Layout != nil {
			return cloneLayoutPtr(item.Layout)
		}
		return cloneLayoutPtr(item.ContainerLayout)
	}
	if sameSurface {
		return cloneLayoutPtr(activeItemLayout(item))
	}
	return nil
}

func validateMoveBatchSlots(work categoryWorkspace, surface gridSurfaceKey, ids []string, movingKeys map[gridObjectKey]bool, planned map[string]*folderGridLayout, allSameSurface bool, policy string) (map[gridObjectKey]*folderGridLayout, error) {
	currentLayout, names, occupants := snapshotSurfaceState(work, surface)
	claimed := map[gridCoord]string{}
	for _, id := range ids {
		coord := planned[id]
		if coord == nil {
			continue
		}
		c := gridCoord{x: coord.X, y: coord.Y}
		if prev, dup := claimed[c]; dup {
			if policy == "auto" {
				planned[id] = nil
				continue
			}
			return nil, fmt.Errorf("目标坐标冲突：(%d, %d) 同时对应 %s 和 %s", c.x, c.y, prev, id)
		}
		claimed[c] = id
	}
	swaps := map[gridObjectKey]*folderGridLayout{}
	for _, id := range ids {
		coord := planned[id]
		if coord == nil {
			continue
		}
		c := gridCoord{x: coord.X, y: coord.Y}
		occ, occupied := occupants[c]
		if !occupied || movingKeys[occ] {
			continue
		}
		switch policy {
		case "error":
			return nil, fmt.Errorf("坐标 (%d, %d) 已被 %s (%s) 占用", c.x, c.y, names[occ], occ.id)
		case "auto":
			planned[id] = nil
		case "swap":
			if !allSameSurface || len(ids) != 1 {
				return nil, fmt.Errorf("跨组或跨容器移动不支持 --on-conflict swap，请改用 error 或 auto")
			}
			moverKey := gridObjectKey{categoryID: work.ID, kind: "item", id: id}
			swaps[occ] = cloneLayoutPtr(currentLayout[moverKey])
		default:
			return nil, fmt.Errorf("不支持的冲突策略: %s", policy)
		}
	}
	return swaps, nil
}

func (svc *service) externalItemCopy(ws categoryWorkspace, a control.Args) (mutationResult, error) {
	groupID, err := resolveGroupID(ws.Groups, a["group"])
	if err != nil {
		return mutationResult{}, err
	}
	containerID := ""
	if rawC := a["container"]; rawC != "" {
		c, err := resolveContainer(ws.Containers, groupID, rawC)
		if err != nil {
			return mutationResult{}, err
		}
		containerID = c.ID
	}
	ids, err := resolveItemIDs(ws, "", a["id"])
	if err != nil {
		return mutationResult{}, err
	}
	explicitCoord, err := parseOptionalExplicitCoord(a)
	if err != nil {
		return mutationResult{}, err
	}
	if explicitCoord != nil && len(ids) > 1 {
		return mutationResult{}, fmt.Errorf("批量复制多个收藏时不能指定单一 --x/--y，请使用 --keep-layout 或 layout set --items")
	}
	keepLayout := parseOptionalKeepLayout(a, false)
	policy := firstNonEmpty(strings.TrimSpace(a["on-conflict"]), "error")
	startCount := len(ws.Items)
	view, err := svc.updateViewWorkspace(ws.ID, func(work *categoryWorkspace) error {
		return applyExternalItemCopy(work, ids, groupID, containerID, keepLayout, explicitCoord, policy)
	})
	if err != nil {
		return mutationResult{}, err
	}
	created := view.Items[startCount:]
	if len(created) == 1 {
		return mutationResult{created[0].ID, enrichViewItem(view, created[0])}, nil
	}
	return createdItemsBatchResult(view, created), nil
}

func applyExternalItemCopy(work *categoryWorkspace, ids []string, groupID, containerID string, keepLayout bool, explicitCoord *folderGridLayout, policy string) error {
	targetSurface := gridSurfaceKey{categoryID: work.ID, groupID: groupID, containerID: containerID}
	_, names, occupants := snapshotSurfaceState(*work, targetSurface)
	claimed := map[gridCoord]string{}
	now, nowStr := time.Now().UnixMilli(), nowText()
	clones := make([]collectionItem, 0, len(ids))
	for _, id := range ids {
		item, err := workspaceItemByID(*work, id)
		if err != nil {
			return err
		}
		if item.GroupID == groupID {
			return fmt.Errorf("target group must be different")
		}
		desired := desiredMovedItemLayout(item, containerID, false, keepLayout, explicitCoord)
		if desired != nil {
			if err := reserveCopySlot(id, &desired, occupants, names, claimed, policy); err != nil {
				return err
			}
		}
		clone := item
		clone.GroupID = groupID
		clone.ContainerID = containerID
		if containerID != "" {
			clone.Layout = nil
			clone.ContainerLayout = cloneLayoutPtr(desired)
		} else {
			clone.ContainerLayout = nil
			clone.Layout = cloneLayoutPtr(desired)
		}
		clone.CreatedAtMS, clone.UpdatedAtMS = now, now
		clone.CreatedAt, clone.UpdatedAt = nowStr, nowStr
		clones = append(clones, clone)
	}
	for _, clone := range clones {
		clone.ID = uniqueCollectionItemID(work.Items, now)
		clone.PageOrder = nextPageOrder(workspaceDoc(*work), groupID)
		work.Items = append(work.Items, clone)
	}
	return nil
}

func reserveCopySlot(id string, desired **folderGridLayout, occupants map[gridCoord]gridObjectKey, names map[gridObjectKey]string, claimed map[gridCoord]string, policy string) error {
	c := gridCoord{x: (*desired).X, y: (*desired).Y}
	if prev, dup := claimed[c]; dup {
		if policy == "auto" {
			*desired = nil
			return nil
		}
		return fmt.Errorf("目标坐标冲突：(%d, %d) 同时对应 %s 和 %s", c.x, c.y, prev, id)
	}
	if occ, occupied := occupants[c]; occupied {
		if policy == "auto" {
			*desired = nil
			return nil
		}
		return fmt.Errorf("坐标 (%d, %d) 已被 %s (%s) 占用", c.x, c.y, names[occ], occ.id)
	}
	claimed[c] = id
	return nil
}

func (svc *service) externalItemReorder(ws categoryWorkspace, a control.Args) (mutationResult, error) {
	groupID, err := resolveGroupID(ws.Groups, a["group"])
	if err != nil {
		return mutationResult{}, err
	}
	containerID := ""
	if rawC := a["container"]; rawC != "" {
		c, err := resolveContainer(ws.Containers, groupID, rawC)
		if err != nil {
			return mutationResult{}, err
		}
		containerID = c.ID
	}
	order, err := splitCSV(a["order"])
	if err != nil {
		return mutationResult{}, err
	}
	if _, err := svc.reorderCollectionItems(ws.ID, groupID, containerID, order); err != nil {
		return mutationResult{}, err
	}
	return mutationResult{ID: groupID, Data: map[string]any{"status": "saved", "count": len(order), "order": order}}, nil
}

func (svc *service) externalAllViewAdd(doc collectionsDoc, allWs categoryWorkspace, a control.Args) (mutationResult, error) {
	groupID, err := resolveGroupID(allWs.Groups, a["group"])
	if err != nil {
		return mutationResult{}, err
	}
	containerID := ""
	if rawC := a["container"]; rawC != "" {
		c, err := resolveContainer(allWs.Containers, groupID, rawC)
		if err != nil {
			return mutationResult{}, err
		}
		containerID = c.ID
	}
	srcWs, err := externalWorkspace(doc, a["source"])
	if err != nil {
		return mutationResult{}, err
	}
	srcIDs, err := resolveItemIDs(srcWs, "", a["id"])
	if err != nil {
		return mutationResult{}, err
	}
	explicitCoord, err := parseOptionalExplicitCoord(a)
	if err != nil {
		return mutationResult{}, err
	}
	if explicitCoord != nil && len(srcIDs) > 1 {
		return mutationResult{}, fmt.Errorf("批量添加多个引用时不能指定单一 --x/--y，请使用 --keep-layout 或 layout set --items")
	}
	keepLayout := parseOptionalKeepLayout(a, false)
	policy := firstNonEmpty(strings.TrimSpace(a["on-conflict"]), "error")
	startCount := len(allWs.Items)
	view, err := svc.updateViewWorkspace("all", func(work *categoryWorkspace) error {
		targetSurface := gridSurfaceKey{categoryID: "all", groupID: groupID, containerID: containerID}
		_, names, occupants := snapshotSurfaceState(*work, targetSurface)
		claimed := map[gridCoord]string{}
		order := nextPageOrder(workspaceDoc(*work), groupID)
		additions := make([]collectionItem, 0, len(srcIDs))
		for _, srcID := range srcIDs {
			srcItem, err := workspaceItemByID(srcWs, srcID)
			if err != nil {
				return err
			}
			desired := desiredMovedItemLayout(srcItem, containerID, false, keepLayout, explicitCoord)
			if desired != nil {
				if err := reserveCopySlot(srcID, &desired, occupants, names, claimed, policy); err != nil {
					return err
				}
			}
			added := collectionItem{
				GroupID: groupID, SourceCategoryID: srcWs.ID, SourceItemID: srcID,
				ContainerID: containerID, PageOrder: order,
			}
			if containerID != "" {
				added.ContainerLayout = cloneLayoutPtr(desired)
			} else {
				added.Layout = cloneLayoutPtr(desired)
			}
			additions = append(additions, added)
			order++
		}
		work.Items = append(work.Items, additions...)
		return nil
	})
	if err != nil {
		return mutationResult{}, err
	}
	created := view.Items[startCount:]
	if len(created) == 1 {
		return mutationResult{created[0].ID, enrichViewItem(view, created[0])}, nil
	}
	return createdItemsBatchResult(view, created), nil
}

func (svc *service) externalCopyGroupToAll(doc collectionsDoc, a control.Args) (mutationResult, error) {
	srcWs, err := externalWorkspace(doc, a["source"])
	if err != nil {
		return mutationResult{}, err
	}
	srcGroupID, err := resolveGroupID(srcWs.Groups, a["source-group"])
	if err != nil {
		return mutationResult{}, err
	}
	targetGroupID := ""
	if rawG := a["group"]; rawG != "" {
		allWs, err := buildAllCategoryWorkspace(doc)
		if err != nil {
			return mutationResult{}, err
		}
		targetGroupID, err = resolveGroupID(allWs.Groups, rawG)
		if err != nil {
			return mutationResult{}, err
		}
	}
	keepLayout := parseOptionalKeepLayout(a, true)
	policy := firstNonEmpty(strings.TrimSpace(a["on-conflict"]), "auto")
	res, err := svc.copyGroupToAllViewWithOptions(srcWs.ID, srcGroupID, targetGroupID, a["name"], keepLayout, policy)
	if err != nil {
		return mutationResult{}, err
	}
	return mutationResult{ID: res.Group.ID, Data: res}, nil
}

func (svc *service) externalContainerMutation(ws categoryWorkspace, path string, a control.Args) (mutationResult, error) {
	if path == "container/add" {
		return svc.externalContainerAdd(ws, a)
	}
	scopeGroup := ""
	if path != "container/move" && path != "container/copy" && a["group"] != "" {
		var err error
		scopeGroup, err = resolveGroupID(ws.Groups, a["group"])
		if err != nil {
			return mutationResult{}, err
		}
	}
	container, err := resolveContainer(ws.Containers, scopeGroup, a["id"])
	if err != nil {
		return mutationResult{}, err
	}
	switch path {
	case "container/remove":
		_, err = svc.removeCollectionContainer(ws.ID, container.ID)
	case "container/rename":
		container.Name = a["name"]
		container.UpdatedAtMS, container.UpdatedAt = 0, ""
		_, err = svc.updateCollectionContainer(ws.ID, container)
	case "container/put", "container/extract":
		return svc.externalContainerMembership(ws, container, path, a)
	case "container/move":
		targetGroup, e := resolveGroupID(ws.Groups, a["group"])
		if e != nil {
			return mutationResult{}, e
		}
		opts, e := parseTransferOptions(a)
		if e != nil {
			return mutationResult{}, e
		}
		_, err = svc.moveCollectionContainerToGroupWithLayout(ws.ID, container.ID, targetGroup, opts)
	case "container/copy":
		targetGroup, e := resolveGroupID(ws.Groups, a["group"])
		if e != nil {
			return mutationResult{}, e
		}
		opts, e := parseTransferOptions(a)
		if e != nil {
			return mutationResult{}, e
		}
		view, created, e := svc.copyCollectionContainerToGroupWithLayout(ws.ID, container.ID, targetGroup, opts)
		if e != nil {
			return mutationResult{}, e
		}
		return mutationResult{created.ID, enrichViewContainer(view, created)}, nil
	default:
		return mutationResult{}, fmt.Errorf("未定义的写操作: %s", path)
	}
	if err != nil {
		return mutationResult{}, err
	}
	return mutationResult{ID: container.ID, Data: map[string]string{"status": "saved"}}, nil
}

func (svc *service) externalContainerAdd(ws categoryWorkspace, a control.Args) (mutationResult, error) {
	groupID, err := resolveGroupID(ws.Groups, a["group"])
	if err != nil {
		return mutationResult{}, err
	}
	explicitCoord, err := parseOptionalExplicitCoord(a)
	if err != nil {
		return mutationResult{}, err
	}
	policy := firstNonEmpty(strings.TrimSpace(a["on-conflict"]), "error")
	if explicitCoord != nil {
		surface := gridSurfaceKey{categoryID: ws.ID, groupID: groupID}
		if err := resolveSingleCreateSlot(ws, surface, &explicitCoord, policy); err != nil {
			return mutationResult{}, err
		}
	}
	view, err := svc.addCollectionContainer(ws.ID, desktopContainer{Name: a["name"], GroupID: groupID, Layout: explicitCoord})
	if err != nil {
		return mutationResult{}, err
	}
	c := view.Containers[len(view.Containers)-1]
	return mutationResult{c.ID, enrichViewContainer(view, c)}, nil
}

func parseTransferOptions(a control.Args) (layoutTransferOptions, error) {
	coord, err := parseOptionalExplicitCoord(a)
	if err != nil {
		return layoutTransferOptions{}, err
	}
	return layoutTransferOptions{
		keepLayout: parseOptionalKeepLayout(a, false),
		coord:      coord,
		onConflict: strings.TrimSpace(a["on-conflict"]),
	}, nil
}

func (svc *service) externalContainerMembership(ws categoryWorkspace, container desktopContainer, path string, a control.Args) (mutationResult, error) {
	ids, err := resolveItemIDs(ws, "", a["item"])
	if err != nil {
		return mutationResult{}, err
	}
	explicitCoord, err := parseOptionalExplicitCoord(a)
	if err != nil {
		return mutationResult{}, err
	}
	if explicitCoord != nil && len(ids) > 1 {
		return mutationResult{}, fmt.Errorf("批量移入/移出多个收藏时不能指定单一 --x/--y，请先操作后再用 layout set --items 批量定位")
	}
	dest := container.ID
	if path == "container/extract" {
		for _, id := range ids {
			item, err := workspaceItemByID(ws, id)
			if err != nil {
				return mutationResult{}, err
			}
			if item.ContainerID != container.ID {
				return mutationResult{}, fmt.Errorf("收藏 %s 不在收纳夹 %s", item.ID, container.ID)
			}
		}
		dest = ""
	}
	if explicitCoord != nil {
		if err := svc.applySingleContainerMembershipWithCoord(ws.ID, container, ids[0], dest, explicitCoord, firstNonEmpty(strings.TrimSpace(a["on-conflict"]), "error")); err != nil {
			return mutationResult{}, err
		}
		return mutationResult{ID: container.ID, Data: map[string]string{"status": "saved"}}, nil
	}
	if _, err := svc.saveCollectionItemContainer(ws.ID, ids, dest); err != nil {
		return mutationResult{}, err
	}
	if len(ids) == 1 {
		return mutationResult{ID: container.ID, Data: map[string]string{"status": "saved"}}, nil
	}
	return mutationResult{ID: container.ID, Data: map[string]any{"status": "saved", "count": len(ids), "ids": ids}}, nil
}

func (svc *service) applySingleContainerMembershipWithCoord(categoryID string, container desktopContainer, itemID, destContainerID string, coord *folderGridLayout, policy string) error {
	_, err := svc.updateViewWorkspace(categoryID, func(work *categoryWorkspace) error {
		surface := gridSurfaceKey{categoryID: work.ID, groupID: container.GroupID, containerID: destContainerID}
		selfKey := gridObjectKey{categoryID: work.ID, kind: "item", id: itemID}
		desired := cloneLayoutPtr(coord)
		if occ, occName, occupied := checkSingleSlotAvailable(*work, surface, *desired, selfKey); occupied {
			if policy == "auto" {
				desired = nil
			} else {
				return fmt.Errorf("坐标 (%d, %d) 已被 %s (%s) 占用", desired.X, desired.Y, occName, occ.id)
			}
		}
		now, nowStr := time.Now().UnixMilli(), nowText()
		for i := range work.Items {
			if work.Items[i].ID != itemID {
				continue
			}
			if work.Items[i].GroupID != container.GroupID {
				return fmt.Errorf("item group mismatch for container %s: %s", container.ID, itemID)
			}
			work.Items[i].ContainerID = destContainerID
			if destContainerID != "" {
				work.Items[i].Layout = nil
				work.Items[i].ContainerLayout = cloneLayoutPtr(desired)
			} else {
				work.Items[i].ContainerLayout = nil
				work.Items[i].Layout = cloneLayoutPtr(desired)
			}
			work.Items[i].UpdatedAtMS, work.Items[i].UpdatedAt = now, nowStr
			return nil
		}
		return fmt.Errorf("item not found: %s", itemID)
	})
	return err
}

func enrichViewItem(view categoryWorkspaceView, item collectionItem) externalItemView {
	ws := categoryWorkspace{ID: view.ID, Groups: view.Groups, Containers: view.Containers}
	groups, containers := workspaceNameMaps(ws)
	return enrichExternalItem(view.ID, item, groups, containers)
}

func enrichViewContainer(view categoryWorkspaceView, c desktopContainer) externalContainerView {
	ws := categoryWorkspace{ID: view.ID, Groups: view.Groups, Containers: view.Containers}
	groups, _ := workspaceNameMaps(ws)
	counts := containerItemCounts(view.Items)
	return externalContainerView{desktopContainer: c, CategoryID: view.ID, GroupName: groups[c.GroupID], ItemCount: counts[c.ID]}
}

func createdItemsBatchResult(view categoryWorkspaceView, created []collectionItem) mutationResult {
	ids := make([]string, 0, len(created))
	items := make([]externalItemView, 0, len(created))
	for _, item := range created {
		ids = append(ids, item.ID)
		items = append(items, enrichViewItem(view, item))
	}
	return batchResult(ids, items)
}

func batchResult(ids []string, items []externalItemView) mutationResult {
	data := map[string]any{"status": "saved", "count": len(ids), "ids": ids}
	if items != nil {
		data["items"] = items
	}
	return mutationResult{ID: strings.Join(ids, ","), Data: data}
}
