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
	category := a["category"]
	if strings.HasPrefix(path, "all-view/") {
		category = "all"
	}
	ws, err := externalWorkspace(doc, category)
	if err != nil {
		return mutationResult{}, err
	}
	switch {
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
	item := collectionItem{
		ID:          uniqueCollectionItemID(ws.Items, time.Now().UnixMilli()),
		Name:        a["name"],
		GroupID:     groupID,
		ContainerID: containerID,
		Target:      collectionTarget{Kind: ws.ID, Path: a["path"], URL: a["url"]},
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
	nextIDs := make([]string, 0, len(ids))
	_, err = svc.updateViewWorkspace(ws.ID, func(work *categoryWorkspace) error {
		now, nowStr := time.Now().UnixMilli(), nowText()
		for _, id := range ids {
			for i := range work.Items {
				if work.Items[i].ID != id {
					continue
				}
				if work.Items[i].GroupID != groupID {
					work.Items[i].GroupID = groupID
					work.Items[i].PageOrder = nextPageOrder(workspaceDoc(*work), groupID)
					work.Items[i].Layout = nil
					work.Items[i].ContainerLayout = nil
				}
				work.Items[i].ContainerID = containerID
				if containerID == "" {
					work.Items[i].ContainerLayout = nil
				}
				work.Items[i].UpdatedAtMS, work.Items[i].UpdatedAt = now, nowStr
				nextID := id
				if ws.ID == "all" {
					nextID = allViewItemID(allViewItemReference{CategoryID: work.Items[i].SourceCategoryID, ItemID: work.Items[i].SourceItemID, GroupID: groupID})
				}
				nextIDs = append(nextIDs, nextID)
				break
			}
		}
		return nil
	})
	if err != nil {
		return mutationResult{}, err
	}
	if len(nextIDs) == 1 {
		return mutationResult{ID: nextIDs[0], Data: map[string]string{"status": "saved"}}, nil
	}
	return batchResult(nextIDs, nil), nil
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
	startCount := len(ws.Items)
	view, err := svc.updateViewWorkspace(ws.ID, func(work *categoryWorkspace) error {
		now, nowStr := time.Now().UnixMilli(), nowText()
		for _, id := range ids {
			item, err := workspaceItemByID(*work, id)
			if err != nil {
				return err
			}
			if item.GroupID == groupID {
				return fmt.Errorf("target group must be different")
			}
			clone := item
			clone.ID = uniqueCollectionItemID(work.Items, now)
			clone.GroupID = groupID
			clone.ContainerID = containerID
			clone.ContainerLayout = nil
			clone.Layout = nil
			clone.PageOrder = nextPageOrder(workspaceDoc(*work), groupID)
			clone.CreatedAtMS, clone.UpdatedAtMS = now, now
			clone.CreatedAt, clone.UpdatedAt = nowStr, nowStr
			work.Items = append(work.Items, clone)
		}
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
	startCount := len(allWs.Items)
	view, err := svc.updateViewWorkspace("all", func(work *categoryWorkspace) error {
		order := nextPageOrder(workspaceDoc(*work), groupID)
		for _, srcID := range srcIDs {
			work.Items = append(work.Items, collectionItem{
				GroupID: groupID, SourceCategoryID: srcWs.ID, SourceItemID: srcID,
				ContainerID: containerID, PageOrder: order,
			})
			order++
		}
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
	res, err := svc.copyGroupToAllView(srcWs.ID, srcGroupID, targetGroupID, a["name"])
	if err != nil {
		return mutationResult{}, err
	}
	return mutationResult{ID: res.Group.ID, Data: res}, nil
}

func (svc *service) externalContainerMutation(ws categoryWorkspace, path string, a control.Args) (mutationResult, error) {
	if path == "container/add" {
		groupID, err := resolveGroupID(ws.Groups, a["group"])
		if err != nil {
			return mutationResult{}, err
		}
		view, err := svc.addCollectionContainer(ws.ID, desktopContainer{Name: a["name"], GroupID: groupID})
		if err != nil {
			return mutationResult{}, err
		}
		c := view.Containers[len(view.Containers)-1]
		return mutationResult{c.ID, enrichViewContainer(view, c)}, nil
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
		return svc.externalContainerMembership(ws, container, path, a["item"])
	case "container/move":
		targetGroup, e := resolveGroupID(ws.Groups, a["group"])
		if e != nil {
			return mutationResult{}, e
		}
		_, err = svc.moveCollectionContainerToGroup(ws.ID, container.ID, targetGroup)
	case "container/copy":
		targetGroup, e := resolveGroupID(ws.Groups, a["group"])
		if e != nil {
			return mutationResult{}, e
		}
		view, created, e := svc.copyCollectionContainerToGroup(ws.ID, container.ID, targetGroup)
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

func (svc *service) externalContainerMembership(ws categoryWorkspace, container desktopContainer, path, rawItems string) (mutationResult, error) {
	ids, err := resolveItemIDs(ws, "", rawItems)
	if err != nil {
		return mutationResult{}, err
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
	if _, err := svc.saveCollectionItemContainer(ws.ID, ids, dest); err != nil {
		return mutationResult{}, err
	}
	if len(ids) == 1 {
		return mutationResult{ID: container.ID, Data: map[string]string{"status": "saved"}}, nil
	}
	return mutationResult{ID: container.ID, Data: map[string]any{"status": "saved", "count": len(ids), "ids": ids}}, nil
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
