package main

import (
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"
)

type copyGroupToAllResult struct {
	Group             collectionGroup `json:"group"`
	CreatedGroup      bool            `json:"createdGroup"`
	ContainersCreated int             `json:"containersCreated"`
	ContainersReused  int             `json:"containersReused"`
	ItemsAdded        int             `json:"itemsAdded"`
	ItemsSkipped      int             `json:"itemsSkipped"`
}

type layoutTransferOptions struct {
	keepLayout bool
	coord      *folderGridLayout
	onConflict string
}

func (svc *service) moveCollectionContainerToGroup(categoryID, containerID, targetGroupID string) (categoryWorkspaceView, error) {
	return svc.moveCollectionContainerToGroupWithLayout(categoryID, containerID, targetGroupID, layoutTransferOptions{})
}

func (svc *service) moveCollectionContainerToGroupWithLayout(categoryID, containerID, targetGroupID string, opts layoutTransferOptions) (categoryWorkspaceView, error) {
	return svc.updateViewWorkspace(categoryID, func(ws *categoryWorkspace) error {
		containerID = strings.TrimSpace(containerID)
		if containerID == "" {
			return errors.New("container id is required")
		}
		targetGroup, err := normalizeGroupID(targetGroupID, ws.Groups)
		if err != nil {
			return err
		}
		idx := findContainerIndex(ws.Containers, containerID)
		if idx < 0 {
			return fmt.Errorf("container not found: %s", containerID)
		}
		src := ws.Containers[idx]
		sameGroup := src.GroupID == targetGroup
		if sameGroup && opts.coord == nil {
			return nil
		}
		desired := desiredContainerTargetLayout(src.Layout, sameGroup, opts)
		policy := firstNonEmpty(opts.onConflict, "error")
		if desired != nil {
			if err := resolveContainerTargetSlot(ws, targetGroup, src, sameGroup, &desired, policy); err != nil {
				return err
			}
		}
		now, nowStr := time.Now().UnixMilli(), nowText()
		ws.Containers[idx].Layout = cloneLayoutPtr(desired)
		ws.Containers[idx].UpdatedAtMS = now
		ws.Containers[idx].UpdatedAt = nowStr
		if !sameGroup {
			present := allViewGroupKeys(ws, targetGroup)
			ws.Containers[idx].GroupID = targetGroup
			ws.Containers[idx].PageOrder = nextPageOrder(workspaceDoc(*ws), targetGroup)
			ws.Items = moveContainerMembers(ws.Items, ws.ID == "all", containerID, targetGroup, present, now, nowStr)
		}
		return nil
	})
}

func (svc *service) copyCollectionContainerToGroup(categoryID, containerID, targetGroupID string) (categoryWorkspaceView, desktopContainer, error) {
	return svc.copyCollectionContainerToGroupWithLayout(categoryID, containerID, targetGroupID, layoutTransferOptions{})
}

func (svc *service) copyCollectionContainerToGroupWithLayout(categoryID, containerID, targetGroupID string, opts layoutTransferOptions) (categoryWorkspaceView, desktopContainer, error) {
	var created desktopContainer
	view, err := svc.updateViewWorkspace(categoryID, func(ws *categoryWorkspace) error {
		containerID = strings.TrimSpace(containerID)
		if containerID == "" {
			return errors.New("container id is required")
		}
		targetGroup, err := normalizeGroupID(targetGroupID, ws.Groups)
		if err != nil {
			return err
		}
		src, ok := findContainer(ws.Containers, containerID)
		if !ok {
			return fmt.Errorf("container not found: %s", containerID)
		}
		if src.GroupID == targetGroup {
			return errors.New("target group must be different")
		}
		desired := desiredContainerTargetLayout(src.Layout, false, opts)
		policy := firstNonEmpty(opts.onConflict, "error")
		if desired != nil {
			if err := resolveSingleCreateSlot(*ws, gridSurfaceKey{categoryID: ws.ID, groupID: targetGroup}, &desired, policy); err != nil {
				return err
			}
		}
		now, nowStr := time.Now().UnixMilli(), nowText()
		created = desktopContainer{
			ID:          uniqueContainerID(ws.Containers, now),
			Name:        src.Name,
			GroupID:     targetGroup,
			PageOrder:   nextPageOrder(workspaceDoc(*ws), targetGroup),
			Layout:      cloneLayoutPtr(desired),
			CreatedAt:   nowStr,
			UpdatedAt:   nowStr,
			CreatedAtMS: now,
			UpdatedAtMS: now,
		}
		ws.Containers = append(ws.Containers, created)
		present := allViewGroupKeys(ws, targetGroup)
		nextOrder := nextPageOrder(workspaceDoc(*ws), targetGroup)
		for _, item := range ws.Items {
			if item.ContainerID != containerID {
				continue
			}
			if ws.ID == "all" && present[allViewRefKey(item.SourceCategoryID, item.SourceItemID)] {
				continue
			}
			clone := item
			clone.ID = uniqueCollectionItemID(ws.Items, now)
			clone.GroupID = targetGroup
			clone.ContainerID = created.ID
			clone.Layout = nil
			clone.PageOrder = nextOrder
			clone.CreatedAt, clone.UpdatedAt = nowStr, nowStr
			clone.CreatedAtMS, clone.UpdatedAtMS = now, now
			ws.Items = append(ws.Items, clone)
			nextOrder++
		}
		return nil
	})
	return view, created, err
}

func desiredContainerTargetLayout(srcLayout *folderGridLayout, sameGroup bool, opts layoutTransferOptions) *folderGridLayout {
	if opts.coord != nil {
		return cloneLayoutPtr(opts.coord)
	}
	if opts.keepLayout || sameGroup {
		return cloneLayoutPtr(srcLayout)
	}
	return nil
}

func resolveContainerTargetSlot(ws *categoryWorkspace, targetGroup string, src desktopContainer, sameGroup bool, desired **folderGridLayout, policy string) error {
	surface := gridSurfaceKey{categoryID: ws.ID, groupID: targetGroup}
	selfKey := gridObjectKey{categoryID: ws.ID, kind: "container", id: src.ID}
	occ, occName, occupied := checkSingleSlotAvailable(*ws, surface, **desired, selfKey)
	if !occupied {
		return nil
	}
	switch policy {
	case "error":
		return fmt.Errorf("坐标 (%d, %d) 已被 %s (%s) 占用", (*desired).X, (*desired).Y, occName, occ.id)
	case "auto":
		*desired = nil
		return nil
	case "swap":
		if !sameGroup {
			return errors.New("跨组移动不支持 --on-conflict swap，请改用 error 或 auto")
		}
		now, nowStr := time.Now().UnixMilli(), nowText()
		applyObjectLayoutUpdate(ws, "", occ, true, cloneLayoutPtr(src.Layout), false, 0, now, nowStr)
		return nil
	default:
		return fmt.Errorf("不支持的冲突策略: %s", policy)
	}
}

func resolveSingleCreateSlot(ws categoryWorkspace, surface gridSurfaceKey, desired **folderGridLayout, policy string) error {
	if desired == nil || *desired == nil {
		return nil
	}
	occ, occName, occupied := checkSingleSlotAvailable(ws, surface, **desired, gridObjectKey{})
	if !occupied {
		return nil
	}
	if policy == "auto" {
		*desired = nil
		return nil
	}
	return fmt.Errorf("坐标 (%d, %d) 已被 %s (%s) 占用", (*desired).X, (*desired).Y, occName, occ.id)
}

func (svc *service) reorderCollectionItems(categoryID, groupID, containerID string, order []string) (categoryWorkspaceView, error) {
	return svc.updateViewWorkspace(categoryID, func(ws *categoryWorkspace) error {
		group, err := normalizeGroupID(groupID, ws.Groups)
		if err != nil {
			return err
		}
		containerID = strings.TrimSpace(containerID)
		if containerID != "" {
			c, ok := findContainer(ws.Containers, containerID)
			if !ok {
				return fmt.Errorf("container not found: %s", containerID)
			}
			if c.GroupID != group {
				return fmt.Errorf("container group mismatch: %s", containerID)
			}
		}
		rank, err := parseItemOrderRanks(order, ws, group, containerID)
		if err != nil {
			return err
		}
		applyItemOrderRanks(ws, group, containerID, rank)
		return nil
	})
}

func parseItemOrderRanks(order []string, ws *categoryWorkspace, group, containerID string) (map[string]int64, error) {
	expected := map[string]bool{}
	for _, item := range ws.Items {
		if item.GroupID == group && item.ContainerID == containerID {
			expected[item.ID] = true
		}
	}
	if containerID == "" {
		for _, c := range ws.Containers {
			if c.GroupID == group {
				expected[c.ID] = true
			}
		}
	}
	if len(order) != len(expected) {
		return nil, fmt.Errorf("排序列表必须完整包含当前位置的全部 %d 个对象", len(expected))
	}
	rank := make(map[string]int64, len(order))
	for i, raw := range order {
		id := strings.TrimSpace(raw)
		if !expected[id] {
			return nil, fmt.Errorf("排序对象不在目标范围内: %s", id)
		}
		if _, dup := rank[id]; dup {
			return nil, fmt.Errorf("排序对象重复: %s", id)
		}
		rank[id] = int64(i)
	}
	return rank, nil
}

func applyItemOrderRanks(ws *categoryWorkspace, group, containerID string, rank map[string]int64) {
	for i := range ws.Items {
		if ws.Items[i].GroupID == group && ws.Items[i].ContainerID == containerID {
			ws.Items[i].PageOrder = rank[ws.Items[i].ID]
		}
	}
	if containerID == "" {
		for i := range ws.Containers {
			if ws.Containers[i].GroupID == group {
				ws.Containers[i].PageOrder = rank[ws.Containers[i].ID]
			}
		}
	}
}

func (svc *service) copyGroupToAllView(sourceCategory, sourceGroupID, targetGroupID, targetGroupName string) (copyGroupToAllResult, error) {
	return svc.copyGroupToAllViewWithOptions(sourceCategory, sourceGroupID, targetGroupID, targetGroupName, true, "auto")
}

func (svc *service) copyGroupToAllViewWithOptions(sourceCategory, sourceGroupID, targetGroupID, targetGroupName string, keepLayout bool, onConflict string) (copyGroupToAllResult, error) {
	doc, err := svc.readCollections()
	if err != nil {
		return copyGroupToAllResult{}, err
	}
	srcWs, _, err := workspaceByID(doc, sourceCategory)
	if err != nil {
		return copyGroupToAllResult{}, err
	}
	srcGroup, ok := findGroupByID(srcWs.Groups, sourceGroupID)
	if !ok {
		return copyGroupToAllResult{}, fmt.Errorf("分组不存在: %s", sourceGroupID)
	}
	allWs, err := buildAllCategoryWorkspace(doc)
	if err != nil {
		return copyGroupToAllResult{}, err
	}
	targetGroup, createdGroup, err := resolveOrCreateAllGroup(&allWs, targetGroupID, firstNonEmpty(targetGroupName, srcGroup.Name))
	if err != nil {
		return copyGroupToAllResult{}, err
	}
	policy := firstNonEmpty(onConflict, "auto")
	result := copyGroupToAllResult{Group: targetGroup, CreatedGroup: createdGroup}
	containerMap, cCreated, cReused, err := mirrorContainersToAllGroup(&allWs, srcWs, srcGroup.ID, targetGroup.ID, keepLayout, policy)
	if err != nil {
		return copyGroupToAllResult{}, err
	}
	result.ContainersCreated, result.ContainersReused = cCreated, cReused
	added, skipped, err := mirrorItemsToAllGroup(&allWs, srcWs, srcGroup.ID, targetGroup.ID, containerMap, keepLayout, policy)
	if err != nil {
		return copyGroupToAllResult{}, err
	}
	result.ItemsAdded, result.ItemsSkipped = added, skipped
	refs := make([]allViewItemReference, 0, len(allWs.Items))
	for _, item := range allWs.Items {
		refs = append(refs, allViewItemReference{
			GroupID: item.GroupID, CategoryID: item.SourceCategoryID, ItemID: item.SourceItemID,
			ContainerID: item.ContainerID, Layout: item.Layout, ContainerLayout: item.ContainerLayout, PageOrder: item.PageOrder,
		})
	}
	doc.AllView.Groups, doc.AllView.Items, doc.AllView.Containers = allWs.Groups, refs, allWs.Containers
	if _, err := svc.commitWorkspace(doc, allWs); err != nil {
		return copyGroupToAllResult{}, err
	}
	return result, nil
}

func resolveOrCreateAllGroup(allWs *categoryWorkspace, targetGroupID, name string) (collectionGroup, bool, error) {
	if targetGroupID != "" {
		g, ok := findGroupByID(allWs.Groups, targetGroupID)
		if !ok {
			return collectionGroup{}, false, fmt.Errorf("全部分组不存在: %s", targetGroupID)
		}
		return g, false, nil
	}
	for _, g := range allWs.Groups {
		if g.Name == name {
			return g, false, nil
		}
	}
	created, err := normalizeGroup(collectionGroup{Name: name}, true)
	if err != nil {
		return collectionGroup{}, false, err
	}
	allWs.Groups = append(allWs.Groups, created)
	return created, true, nil
}

func mirrorContainersToAllGroup(allWs *categoryWorkspace, srcWs categoryWorkspace, srcGroupID, dstGroupID string, keepLayout bool, onConflict string) (map[string]string, int, int, error) {
	srcContainers := []desktopContainer{}
	for _, c := range srcWs.Containers {
		if c.GroupID == srcGroupID {
			srcContainers = append(srcContainers, c)
		}
	}
	sort.SliceStable(srcContainers, func(i, j int) bool { return srcContainers[i].PageOrder < srcContainers[j].PageOrder })
	existingByName := map[string]string{}
	for _, c := range allWs.Containers {
		if c.GroupID == dstGroupID {
			existingByName[c.Name] = c.ID
		}
	}
	mapping := make(map[string]string, len(srcContainers))
	now, nowStr := time.Now().UnixMilli(), nowText()
	nextOrder := nextPageOrder(workspaceDoc(*allWs), dstGroupID)
	created, reused := 0, 0
	surface := gridSurfaceKey{categoryID: "all", groupID: dstGroupID}
	for _, c := range srcContainers {
		if existingID, ok := existingByName[c.Name]; ok {
			mapping[c.ID] = existingID
			reused++
			continue
		}
		var layout *folderGridLayout
		if keepLayout && c.Layout != nil {
			layout = cloneLayoutPtr(c.Layout)
			if err := resolveSingleCreateSlot(*allWs, surface, &layout, onConflict); err != nil {
				return nil, 0, 0, err
			}
		}
		nc := desktopContainer{
			ID: uniqueContainerID(allWs.Containers, now), Name: c.Name, GroupID: dstGroupID,
			PageOrder: nextOrder, Layout: layout, CreatedAt: nowStr, UpdatedAt: nowStr, CreatedAtMS: now, UpdatedAtMS: now,
		}
		allWs.Containers = append(allWs.Containers, nc)
		existingByName[nc.Name] = nc.ID
		mapping[c.ID] = nc.ID
		nextOrder++
		created++
	}
	return mapping, created, reused, nil
}

func mirrorItemsToAllGroup(allWs *categoryWorkspace, srcWs categoryWorkspace, srcGroupID, dstGroupID string, containerMap map[string]string, keepLayout bool, onConflict string) (int, int, error) {
	present := allViewGroupKeys(allWs, dstGroupID)
	srcItems := []collectionItem{}
	for _, item := range srcWs.Items {
		if item.GroupID == srcGroupID {
			srcItems = append(srcItems, item)
		}
	}
	sort.SliceStable(srcItems, func(i, j int) bool { return srcItems[i].PageOrder < srcItems[j].PageOrder })
	nextOrder := nextPageOrder(workspaceDoc(*allWs), dstGroupID)
	added, skipped := 0, 0
	for _, item := range srcItems {
		key := allViewRefKey(srcWs.ID, item.ID)
		if present[key] {
			skipped++
			continue
		}
		dstContainer := containerMap[item.ContainerID]
		desktopLayout, containerLayout, err := resolveMirroredItemLayouts(*allWs, dstGroupID, dstContainer, item, keepLayout, onConflict)
		if err != nil {
			return 0, 0, err
		}
		allWs.Items = append(allWs.Items, collectionItem{
			GroupID: dstGroupID, SourceCategoryID: srcWs.ID, SourceItemID: item.ID,
			ContainerID: dstContainer, Layout: desktopLayout, ContainerLayout: containerLayout, PageOrder: nextOrder,
		})
		present[key] = true
		nextOrder++
		added++
	}
	return added, skipped, nil
}

func resolveMirroredItemLayouts(allWs categoryWorkspace, dstGroupID, dstContainer string, item collectionItem, keepLayout bool, onConflict string) (*folderGridLayout, *folderGridLayout, error) {
	if !keepLayout {
		return nil, nil, nil
	}
	if dstContainer != "" {
		if item.ContainerLayout == nil {
			return nil, nil, nil
		}
		cl := cloneLayoutPtr(item.ContainerLayout)
		surface := gridSurfaceKey{categoryID: "all", groupID: dstGroupID, containerID: dstContainer}
		if err := resolveSingleCreateSlot(allWs, surface, &cl, onConflict); err != nil {
			return nil, nil, err
		}
		return nil, cl, nil
	}
	if item.Layout == nil {
		return nil, nil, nil
	}
	dl := cloneLayoutPtr(item.Layout)
	surface := gridSurfaceKey{categoryID: "all", groupID: dstGroupID}
	if err := resolveSingleCreateSlot(allWs, surface, &dl, onConflict); err != nil {
		return nil, nil, err
	}
	return dl, nil, nil
}

func findContainerIndex(containers []desktopContainer, id string) int {
	for i, c := range containers {
		if c.ID == id {
			return i
		}
	}
	return -1
}

func findGroupByID(groups []collectionGroup, id string) (collectionGroup, bool) {
	for _, g := range groups {
		if g.ID == id {
			return g, true
		}
	}
	return collectionGroup{}, false
}

func allViewGroupKeys(ws *categoryWorkspace, groupID string) map[string]bool {
	present := map[string]bool{}
	if ws.ID != "all" {
		return present
	}
	for _, item := range ws.Items {
		if item.GroupID == groupID {
			present[allViewRefKey(item.SourceCategoryID, item.SourceItemID)] = true
		}
	}
	return present
}

func moveContainerMembers(items []collectionItem, isAll bool, containerID, targetGroup string, present map[string]bool, now int64, nowStr string) []collectionItem {
	kept := slices.DeleteFunc(items, func(item collectionItem) bool {
		if item.ContainerID != containerID {
			return false
		}
		return isAll && present[allViewRefKey(item.SourceCategoryID, item.SourceItemID)]
	})
	for i := range kept {
		if kept[i].ContainerID == containerID {
			kept[i].GroupID = targetGroup
			kept[i].UpdatedAtMS = now
			kept[i].UpdatedAt = nowStr
		}
	}
	return kept
}
