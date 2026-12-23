package main

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

type copyGroupResult struct {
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
	return svc.updateWorkspace(categoryID, func(ws *categoryWorkspace) error {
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
			ws.Containers[idx].GroupID = targetGroup
			ws.Containers[idx].PageOrder = nextPageOrder(workspaceDoc(*ws), targetGroup)
			moveContainerMembers(ws.Items, containerID, targetGroup, now, nowStr)
		}
		return nil
	})
}

func (svc *service) copyCollectionContainerToGroup(categoryID, containerID, targetGroupID string) (categoryWorkspaceView, desktopContainer, error) {
	return svc.copyCollectionContainerToGroupWithLayout(categoryID, containerID, targetGroupID, layoutTransferOptions{})
}

func (svc *service) copyCollectionContainerToGroupWithLayout(categoryID, containerID, targetGroupID string, opts layoutTransferOptions) (categoryWorkspaceView, desktopContainer, error) {
	var created desktopContainer
	view, err := svc.updateWorkspace(categoryID, func(ws *categoryWorkspace) error {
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
		nextOrder := nextPageOrder(workspaceDoc(*ws), targetGroup)
		for _, item := range ws.Items {
			if item.ContainerID != containerID {
				continue
			}
			clone := cloneCollectionItemForGroup(item, ws.Items, targetGroup, created.ID, item.ContainerLayout, nextOrder, now, nowStr)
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
	return svc.updateWorkspace(categoryID, func(ws *categoryWorkspace) error {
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

func (svc *service) copyGroupToCategoryWithOptions(sourceCategory, sourceGroupID, targetCategory, targetGroupID, targetGroupName string, keepLayout bool, onConflict string) (copyGroupResult, error) {
	doc, err := svc.readCollections()
	if err != nil {
		return copyGroupResult{}, err
	}
	srcWs, _, err := workspaceByID(doc, sourceCategory)
	if err != nil {
		return copyGroupResult{}, err
	}
	srcGroup, ok := findGroupByID(srcWs.Groups, sourceGroupID)
	if !ok {
		return copyGroupResult{}, fmt.Errorf("分组不存在: %s", sourceGroupID)
	}
	dstWs, dstIdx, err := workspaceByID(doc, targetCategory)
	if err != nil {
		return copyGroupResult{}, err
	}
	targetGroup, createdGroup, err := resolveOrCreateTargetGroup(&dstWs, targetGroupID, firstNonEmpty(targetGroupName, srcGroup.Name))
	if err != nil {
		return copyGroupResult{}, err
	}
	if srcWs.ID == dstWs.ID && srcGroup.ID == targetGroup.ID {
		return copyGroupResult{}, errors.New("target group must be different")
	}
	policy := firstNonEmpty(onConflict, "auto")
	result := copyGroupResult{Group: targetGroup, CreatedGroup: createdGroup}
	containerMap, cCreated, cReused, err := copyContainersToGroup(&dstWs, srcWs, srcGroup.ID, targetGroup.ID, keepLayout, policy)
	if err != nil {
		return copyGroupResult{}, err
	}
	result.ContainersCreated, result.ContainersReused = cCreated, cReused
	added, err := copyItemsToGroup(&dstWs, srcWs, srcGroup.ID, targetGroup.ID, containerMap, keepLayout, policy)
	if err != nil {
		return copyGroupResult{}, err
	}
	result.ItemsAdded = added
	doc.Categories[dstIdx] = dstWs
	if _, err := svc.commitWorkspace(doc, dstWs); err != nil {
		return copyGroupResult{}, err
	}
	return result, nil
}

func resolveOrCreateTargetGroup(dstWs *categoryWorkspace, targetGroupID, name string) (collectionGroup, bool, error) {
	if targetGroupID != "" {
		g, ok := findGroupByID(dstWs.Groups, targetGroupID)
		if !ok {
			return collectionGroup{}, false, fmt.Errorf("目标分组不存在: %s", targetGroupID)
		}
		return g, false, nil
	}
	for _, g := range dstWs.Groups {
		if g.Name == name {
			return g, false, nil
		}
	}
	created, err := normalizeGroup(collectionGroup{Name: name}, true)
	if err != nil {
		return collectionGroup{}, false, err
	}
	dstWs.Groups = append(dstWs.Groups, created)
	return created, true, nil
}

func copyContainersToGroup(dstWs *categoryWorkspace, srcWs categoryWorkspace, srcGroupID, dstGroupID string, keepLayout bool, onConflict string) (map[string]string, int, int, error) {
	srcContainers := []desktopContainer{}
	for _, c := range srcWs.Containers {
		if c.GroupID == srcGroupID {
			srcContainers = append(srcContainers, c)
		}
	}
	sort.SliceStable(srcContainers, func(i, j int) bool { return srcContainers[i].PageOrder < srcContainers[j].PageOrder })
	existingByName := map[string]string{}
	for _, c := range dstWs.Containers {
		if c.GroupID == dstGroupID {
			existingByName[c.Name] = c.ID
		}
	}
	mapping := make(map[string]string, len(srcContainers))
	now, nowStr := time.Now().UnixMilli(), nowText()
	nextOrder := nextPageOrder(workspaceDoc(*dstWs), dstGroupID)
	created, reused := 0, 0
	surface := gridSurfaceKey{categoryID: dstWs.ID, groupID: dstGroupID}
	for _, c := range srcContainers {
		if existingID, ok := existingByName[c.Name]; ok {
			mapping[c.ID] = existingID
			reused++
			continue
		}
		var layout *folderGridLayout
		if keepLayout && c.Layout != nil {
			layout = cloneLayoutPtr(c.Layout)
			if err := resolveSingleCreateSlot(*dstWs, surface, &layout, onConflict); err != nil {
				return nil, 0, 0, err
			}
		}
		nc := desktopContainer{
			ID: uniqueContainerID(dstWs.Containers, now), Name: c.Name, GroupID: dstGroupID,
			PageOrder: nextOrder, Layout: layout, CreatedAt: nowStr, UpdatedAt: nowStr, CreatedAtMS: now, UpdatedAtMS: now,
		}
		dstWs.Containers = append(dstWs.Containers, nc)
		existingByName[nc.Name] = nc.ID
		mapping[c.ID] = nc.ID
		nextOrder++
		created++
	}
	return mapping, created, reused, nil
}

func copyItemsToGroup(dstWs *categoryWorkspace, srcWs categoryWorkspace, srcGroupID, dstGroupID string, containerMap map[string]string, keepLayout bool, onConflict string) (int, error) {
	srcItems := []collectionItem{}
	for _, item := range srcWs.Items {
		if item.GroupID == srcGroupID {
			srcItems = append(srcItems, item)
		}
	}
	sort.SliceStable(srcItems, func(i, j int) bool { return srcItems[i].PageOrder < srcItems[j].PageOrder })
	now, nowStr := time.Now().UnixMilli(), nowText()
	nextOrder := nextPageOrder(workspaceDoc(*dstWs), dstGroupID)
	added := 0
	for _, item := range srcItems {
		if !isTargetKindAllowed(dstWs.ID, item.Target.Kind) {
			return 0, fmt.Errorf("item target kind %s is not allowed in category %s", item.Target.Kind, dstWs.ID)
		}
		dstContainer := containerMap[item.ContainerID]
		desired, err := resolveCopiedItemLayout(*dstWs, dstGroupID, dstContainer, item, keepLayout, onConflict)
		if err != nil {
			return 0, err
		}
		clone := cloneCollectionItemForGroup(item, dstWs.Items, dstGroupID, dstContainer, desired, nextOrder, now, nowStr)
		dstWs.Items = append(dstWs.Items, clone)
		nextOrder++
		added++
	}
	return added, nil
}

func resolveCopiedItemLayout(dstWs categoryWorkspace, dstGroupID, dstContainer string, item collectionItem, keepLayout bool, onConflict string) (*folderGridLayout, error) {
	if !keepLayout {
		return nil, nil
	}
	var raw *folderGridLayout
	if dstContainer != "" {
		raw = item.ContainerLayout
	} else {
		raw = item.Layout
	}
	if raw == nil {
		return nil, nil
	}
	desired := cloneLayoutPtr(raw)
	surface := gridSurfaceKey{categoryID: dstWs.ID, groupID: dstGroupID, containerID: dstContainer}
	if err := resolveSingleCreateSlot(dstWs, surface, &desired, onConflict); err != nil {
		return nil, err
	}
	return desired, nil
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

func moveContainerMembers(items []collectionItem, containerID, targetGroup string, now int64, nowStr string) {
	for i := range items {
		if items[i].ContainerID == containerID {
			items[i].GroupID = targetGroup
			items[i].UpdatedAtMS = now
			items[i].UpdatedAt = nowStr
		}
	}
}
