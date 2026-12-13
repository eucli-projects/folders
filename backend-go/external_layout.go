package main

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	control "fast-window-folders-control"
)

type layoutEntryView struct {
	CategoryID    string            `json:"categoryId"`
	GroupID       string            `json:"groupId"`
	GroupName     string            `json:"groupName,omitempty"`
	ContainerID   string            `json:"containerId,omitempty"`
	ContainerName string            `json:"containerName,omitempty"`
	Kind          string            `json:"kind"`
	ID            string            `json:"id"`
	Name          string            `json:"name"`
	Layout        *folderGridLayout `json:"layout"`
	PageOrder     int64             `json:"pageOrder"`
}

type layoutCoordLookupView struct {
	CategoryID    string           `json:"categoryId"`
	GroupID       string           `json:"groupId"`
	GroupName     string           `json:"groupName,omitempty"`
	ContainerID   string           `json:"containerId,omitempty"`
	ContainerName string           `json:"containerName,omitempty"`
	X             int              `json:"x"`
	Y             int              `json:"y"`
	Occupied      bool             `json:"occupied"`
	Entry         *layoutEntryView `json:"entry"`
}

type layoutListView struct {
	CategoryID    string            `json:"categoryId,omitempty"`
	GroupID       string            `json:"groupId,omitempty"`
	GroupName     string            `json:"groupName,omitempty"`
	ContainerID   string            `json:"containerId,omitempty"`
	ContainerName string            `json:"containerName,omitempty"`
	Positioned    int               `json:"positioned"`
	Unpositioned  int               `json:"unpositioned"`
	Entries       []layoutEntryView `json:"entries"`
}

type gridSurfaceKey struct {
	categoryID  string
	groupID     string
	containerID string
}

type gridObjectKey struct {
	categoryID string
	kind       string
	id         string
}

type gridCoord struct {
	x int
	y int
}

type desiredLayoutOp struct {
	obj       gridObjectKey
	surface   gridSurfaceKey
	name      string
	setLayout bool
	layout    *folderGridLayout
	setOrder  bool
	pageOrder int64
}

type resolvedLayoutTarget struct {
	categoryID  string
	groupID     string
	containerID string
	kind        string
	id          string
	name        string
	layout      *folderGridLayout
	pageOrder   int64
}

type surfaceApplyStats struct {
	applied   int
	swapped   int
	displaced int
	touched   []gridObjectKey
}

func queryLayoutGet(doc collectionsDoc, a control.Args) (any, error) {
	if a["x"] != "" {
		return queryLayoutByCoord(doc, a)
	}
	if a["id"] != "" {
		return queryLayoutByID(doc, a)
	}
	return queryLayoutList(doc, a)
}

func queryLayoutByCoord(doc collectionsDoc, a control.Args) (layoutCoordLookupView, error) {
	ws, err := externalWorkspace(doc, a["category"])
	if err != nil {
		return layoutCoordLookupView{}, err
	}
	groupID, containerID, err := resolveLayoutScope(ws, a["group"], a["container"])
	if err != nil {
		return layoutCoordLookupView{}, err
	}
	if groupID == "" {
		return layoutCoordLookupView{}, fmt.Errorf("按坐标查询请指定 --group 或 --container")
	}
	coord, err := parseStrictCoordPair(a["x"], a["y"])
	if err != nil {
		return layoutCoordLookupView{}, err
	}
	groups, containers := workspaceNameMaps(ws)
	res := layoutCoordLookupView{
		CategoryID:    ws.ID,
		GroupID:       groupID,
		GroupName:     groups[groupID],
		ContainerID:   containerID,
		ContainerName: containers[containerID],
		X:             coord.X,
		Y:             coord.Y,
	}
	for _, entry := range collectSurfaceEntries(ws, groupID, containerID, groups, containers) {
		if entry.Layout != nil && entry.Layout.X == coord.X && entry.Layout.Y == coord.Y {
			e := entry
			res.Occupied = true
			res.Entry = &e
			break
		}
	}
	return res, nil
}

func queryLayoutByID(doc collectionsDoc, a control.Args) (layoutEntryView, error) {
	if a["category"] != "" {
		ws, err := externalWorkspace(doc, a["category"])
		if err != nil {
			return layoutEntryView{}, err
		}
		groupID, containerID, desktopOnly, err := resolveOptionalLayoutScope(ws, a["group"], a["container"])
		if err != nil {
			return layoutEntryView{}, err
		}
		target, err := resolveLayoutTarget(ws, groupID, containerID, desktopOnly, a["kind"], a["id"])
		if err != nil {
			return layoutEntryView{}, err
		}
		return layoutEntryFromTarget(ws, target), nil
	}
	workspaces, err := allViewWorkspaces(doc, true)
	if err != nil {
		return layoutEntryView{}, err
	}
	var hits []layoutEntryView
	for _, ws := range workspaces {
		groupID, containerID, desktopOnly, scopeErr := resolveOptionalLayoutScope(ws, a["group"], a["container"])
		if scopeErr != nil {
			continue
		}
		target, err := resolveLayoutTarget(ws, groupID, containerID, desktopOnly, a["kind"], a["id"])
		if err == nil {
			hits = append(hits, layoutEntryFromTarget(ws, target))
		}
	}
	if len(hits) == 1 {
		return hits[0], nil
	}
	if len(hits) > 1 {
		cats := make([]string, 0, len(hits))
		for _, h := range hits {
			cats = append(cats, h.CategoryID)
		}
		return layoutEntryView{}, fmt.Errorf("对象 %q 存在于多个分类（%s），请指定 --category", a["id"], strings.Join(cats, "、"))
	}
	return layoutEntryView{}, fmt.Errorf("找不到定位对象: %s", a["id"])
}

func queryLayoutList(doc collectionsDoc, a control.Args) (layoutListView, error) {
	workspaces, groupID, err := resolveListWorkspaces(doc, a["category"], a["group"], true)
	if err != nil {
		return layoutListView{}, err
	}
	containerFilter, desktopOnly, workspaces, err := resolveContainerFilter(workspaces, groupID, a["container"])
	if err != nil {
		return layoutListView{}, err
	}
	entries := []layoutEntryView{}
	res := layoutListView{CategoryID: a["category"]}
	for _, ws := range workspaces {
		groups, containers := workspaceNameMaps(ws)
		if len(workspaces) == 1 {
			res.CategoryID = ws.ID
			if groupID != "" {
				res.GroupID, res.GroupName = groupID, groups[groupID]
			}
			if containerFilter != "" {
				res.ContainerID, res.ContainerName = containerFilter, containers[containerFilter]
				if c, ok := findContainer(ws.Containers, containerFilter); ok && res.GroupID == "" {
					res.GroupID, res.GroupName = c.GroupID, groups[c.GroupID]
				}
			}
		}
		wsEntries := collectWorkspaceLayoutEntries(ws, groupID, containerFilter, desktopOnly, a["kind"], groups, containers)
		entries = append(entries, wsEntries...)
	}
	for _, e := range entries {
		if e.Layout != nil {
			res.Positioned++
		} else {
			res.Unpositioned++
		}
	}
	res.Entries = entries
	return res, nil
}

func collectWorkspaceLayoutEntries(ws categoryWorkspace, groupID, containerID string, desktopOnly bool, kind string, groups, containers map[string]string) []layoutEntryView {
	if containerID != "" {
		if kind == "container" {
			return nil
		}
		c, ok := findContainer(ws.Containers, containerID)
		if !ok {
			return nil
		}
		return collectSurfaceEntries(ws, c.GroupID, containerID, groups, containers)
	}
	out := []layoutEntryView{}
	for _, g := range ws.Groups {
		if groupID != "" && g.ID != groupID {
			continue
		}
		surface := collectSurfaceEntries(ws, g.ID, "", groups, containers)
		for _, e := range surface {
			if kind != "" && e.Kind != kind {
				continue
			}
			out = append(out, e)
		}
		if desktopOnly || kind == "container" {
			continue
		}
	}
	return out
}

func collectSurfaceEntries(ws categoryWorkspace, groupID, containerID string, groups, containers map[string]string) []layoutEntryView {
	entries := []layoutEntryView{}
	if containerID == "" {
		for _, c := range ws.Containers {
			if c.GroupID != groupID {
				continue
			}
			entries = append(entries, layoutEntryView{
				CategoryID: ws.ID, GroupID: c.GroupID, GroupName: groups[c.GroupID],
				Kind: "container", ID: c.ID, Name: c.Name,
				Layout: cloneLayoutPtr(c.Layout), PageOrder: c.PageOrder,
			})
		}
	}
	for _, item := range ws.Items {
		if item.GroupID != groupID || item.ContainerID != containerID {
			continue
		}
		layout := item.Layout
		if containerID != "" {
			layout = item.ContainerLayout
		}
		entries = append(entries, layoutEntryView{
			CategoryID: ws.ID, GroupID: item.GroupID, GroupName: groups[item.GroupID],
			ContainerID: containerID, ContainerName: containers[containerID],
			Kind: "item", ID: item.ID, Name: item.Name,
			Layout: cloneLayoutPtr(layout), PageOrder: item.PageOrder,
		})
	}
	sortLayoutEntries(entries)
	return entries
}

func sortLayoutEntries(entries []layoutEntryView) {
	sort.SliceStable(entries, func(i, j int) bool {
		a, b := entries[i], entries[j]
		if (a.Layout != nil) != (b.Layout != nil) {
			return a.Layout != nil
		}
		if a.Layout != nil && b.Layout != nil {
			if a.Layout.Y != b.Layout.Y {
				return a.Layout.Y < b.Layout.Y
			}
			if a.Layout.X != b.Layout.X {
				return a.Layout.X < b.Layout.X
			}
		}
		if a.PageOrder != b.PageOrder {
			return a.PageOrder < b.PageOrder
		}
		return a.ID < b.ID
	})
}

func (svc *service) externalLayoutSet(ws categoryWorkspace, a control.Args) (mutationResult, error) {
	groupID, containerID, desktopOnly, err := resolveOptionalLayoutScope(ws, a["group"], a["container"])
	if err != nil {
		return mutationResult{}, err
	}
	conflictPolicy := firstNonEmpty(strings.TrimSpace(a["on-conflict"]), "error")
	rawSpecs, err := parseLayoutSetSpecs(a)
	if err != nil {
		return mutationResult{}, err
	}
	opsBySurface := map[gridSurfaceKey][]desiredLayoutOp{}
	surfaceOrder := []gridSurfaceKey{}
	for _, spec := range rawSpecs {
		target, err := resolveLayoutSpecTarget(ws, groupID, containerID, desktopOnly, spec)
		if err != nil {
			return mutationResult{}, err
		}
		coord, err := validateGridLayout(spec.layout)
		if err != nil {
			return mutationResult{}, fmt.Errorf("坐标越界：%s", localizeLayoutBoundsError(err))
		}
		surface := gridSurfaceKey{categoryID: ws.ID, groupID: target.groupID, containerID: target.containerID}
		if _, exists := opsBySurface[surface]; !exists {
			surfaceOrder = append(surfaceOrder, surface)
		}
		opsBySurface[surface] = append(opsBySurface[surface], desiredLayoutOp{
			obj:       gridObjectKey{categoryID: ws.ID, kind: target.kind, id: target.id},
			surface:   surface,
			name:      target.name,
			setLayout: true,
			layout:    layoutPtr(coord),
		})
	}
	var totalStats surfaceApplyStats
	view, err := svc.updateViewWorkspace(ws.ID, func(work *categoryWorkspace) error {
		totalStats = surfaceApplyStats{}
		for _, surface := range surfaceOrder {
			stats, err := applySurfacePlacements(work, surface, opsBySurface[surface], conflictPolicy, false)
			if err != nil {
				return err
			}
			totalStats.applied += stats.applied
			totalStats.swapped += stats.swapped
			totalStats.displaced += stats.displaced
			totalStats.touched = append(totalStats.touched, stats.touched...)
		}
		return nil
	})
	if err != nil {
		return mutationResult{}, err
	}
	entries := collectTouchedEntries(viewWorkspace(view), totalStats.touched)
	resultID := ""
	if len(rawSpecs) == 1 && len(entries) > 0 {
		resultID = entries[0].ID
	}
	return mutationResult{
		ID: resultID,
		Data: map[string]any{
			"status":  "saved",
			"count":   totalStats.applied,
			"swapped": totalStats.swapped,
			"entries": entries,
		},
	}, nil
}

func (svc *service) externalLayoutSwap(ws categoryWorkspace, a control.Args) (mutationResult, error) {
	groupID, containerID, desktopOnly, err := resolveOptionalLayoutScope(ws, a["group"], a["container"])
	if err != nil {
		return mutationResult{}, err
	}
	targetA, err := resolveLayoutTarget(ws, groupID, containerID, desktopOnly, a["kind-a"], a["a"])
	if err != nil {
		return mutationResult{}, err
	}
	targetB, err := resolveLayoutTarget(ws, groupID, containerID, desktopOnly, a["kind-b"], a["b"])
	if err != nil {
		return mutationResult{}, err
	}
	if targetA.kind == targetB.kind && targetA.id == targetB.id {
		return mutationResult{}, fmt.Errorf("不能与自身交换位置: %s", targetA.id)
	}
	if targetA.groupID != targetB.groupID || targetA.containerID != targetB.containerID {
		return mutationResult{}, fmt.Errorf("只能交换同一分组桌面或同一收纳夹内的两个图标")
	}
	now, nowStr := time.Now().UnixMilli(), nowText()
	view, err := svc.updateViewWorkspace(ws.ID, func(work *categoryWorkspace) error {
		setTargetLayoutAndOrder(work, targetA, cloneLayoutPtr(targetB.layout), targetB.pageOrder, true, now, nowStr)
		setTargetLayoutAndOrder(work, targetB, cloneLayoutPtr(targetA.layout), targetA.pageOrder, true, now, nowStr)
		return nil
	})
	if err != nil {
		return mutationResult{}, err
	}
	touched := []gridObjectKey{
		{categoryID: ws.ID, kind: targetA.kind, id: targetA.id},
		{categoryID: ws.ID, kind: targetB.kind, id: targetB.id},
	}
	entries := collectTouchedEntries(viewWorkspace(view), touched)
	return mutationResult{
		ID: targetA.id + "," + targetB.id,
		Data: map[string]any{
			"status":  "saved",
			"count":   2,
			"swapped": 2,
			"entries": entries,
		},
	}, nil
}

func applySurfacePlacements(ws *categoryWorkspace, surface gridSurfaceKey, ops []desiredLayoutOp, conflictPolicy string, preserveOrder bool) (surfaceApplyStats, error) {
	if len(ops) == 0 {
		return surfaceApplyStats{}, nil
	}
	currentLayout, currentName, occupantAt := snapshotSurfaceState(*ws, surface)
	movingSet := make(map[gridObjectKey]bool, len(ops))
	claimedTargets := make(map[gridCoord]gridObjectKey, len(ops))
	for _, op := range ops {
		if movingSet[op.obj] {
			return surfaceApplyStats{}, fmt.Errorf("批量定位包含重复对象: %s", op.obj.id)
		}
		movingSet[op.obj] = true
		if !op.setLayout || op.layout == nil {
			continue
		}
		if _, err := validateGridLayout(*op.layout); err != nil {
			return surfaceApplyStats{}, fmt.Errorf("坐标越界：%s", localizeLayoutBoundsError(err))
		}
		c := gridCoord{x: op.layout.X, y: op.layout.Y}
		if prev, dup := claimedTargets[c]; dup {
			return surfaceApplyStats{}, fmt.Errorf("批量定位存在目标坐标冲突：(%d, %d) 同时指定了 %s 和 %s", c.x, c.y, prev.id, op.obj.id)
		}
		claimedTargets[c] = op.obj
	}
	extraUpdates, stats, err := resolveSurfaceConflicts(ops, currentLayout, currentName, occupantAt, movingSet, claimedTargets, conflictPolicy)
	if err != nil {
		return surfaceApplyStats{}, err
	}
	now, nowStr := time.Now().UnixMilli(), nowText()
	for _, op := range ops {
		applyObjectLayoutUpdate(ws, surface.containerID, op.obj, op.setLayout, op.layout, op.setOrder, op.pageOrder, now, nowStr)
		stats.applied++
		stats.touched = append(stats.touched, op.obj)
	}
	for obj, nextLayout := range extraUpdates {
		applyObjectLayoutUpdate(ws, surface.containerID, obj, true, nextLayout, false, 0, now, nowStr)
		stats.touched = append(stats.touched, obj)
	}
	if surface.containerID == "" && !preserveOrder {
		doc := workspaceDoc(*ws)
		renumberPageOrder(&doc, surface.groupID)
		applyWorkspaceDoc(ws, doc)
	}
	return stats, nil
}

func resolveSurfaceConflicts(
	ops []desiredLayoutOp,
	currentLayout map[gridObjectKey]*folderGridLayout,
	currentName map[gridObjectKey]string,
	occupantAt map[gridCoord]gridObjectKey,
	movingSet map[gridObjectKey]bool,
	claimedTargets map[gridCoord]gridObjectKey,
	conflictPolicy string,
) (map[gridObjectKey]*folderGridLayout, surfaceApplyStats, error) {
	vacatedByObj := map[gridObjectKey]gridCoord{}
	vacatedPool := []gridCoord{}
	for _, op := range ops {
		old := currentLayout[op.obj]
		if old == nil {
			continue
		}
		c := gridCoord{x: old.X, y: old.Y}
		if _, claimed := claimedTargets[c]; !claimed {
			vacatedByObj[op.obj] = c
			vacatedPool = append(vacatedPool, c)
		}
	}
	usedVacated := map[gridCoord]bool{}
	extraUpdates := map[gridObjectKey]*folderGridLayout{}
	var stats surfaceApplyStats
	for _, op := range ops {
		if !op.setLayout || op.layout == nil {
			continue
		}
		targetCoord := gridCoord{x: op.layout.X, y: op.layout.Y}
		occ, occupied := occupantAt[targetCoord]
		if !occupied || movingSet[occ] {
			continue
		}
		switch conflictPolicy {
		case "error":
			return nil, stats, fmt.Errorf("坐标 (%d, %d) 已被 %s (%s) 占用，请换用空位或使用 --on-conflict swap", targetCoord.x, targetCoord.y, currentName[occ], occ.id)
		case "displace":
			extraUpdates[occ] = nil
			stats.displaced++
		case "swap":
			assigned := pickSwapCoord(op.obj, vacatedByObj, vacatedPool, usedVacated)
			extraUpdates[occ] = assigned
			stats.swapped++
		default:
			return nil, stats, fmt.Errorf("不支持的冲突策略: %s", conflictPolicy)
		}
	}
	return extraUpdates, stats, nil
}

func pickSwapCoord(mover gridObjectKey, vacatedByObj map[gridObjectKey]gridCoord, vacatedPool []gridCoord, used map[gridCoord]bool) *folderGridLayout {
	if own, ok := vacatedByObj[mover]; ok && !used[own] {
		used[own] = true
		return layoutPtr(folderGridLayout{X: own.x, Y: own.y})
	}
	for _, c := range vacatedPool {
		if !used[c] {
			used[c] = true
			return layoutPtr(folderGridLayout{X: c.x, Y: c.y})
		}
	}
	return nil
}

func snapshotSurfaceState(ws categoryWorkspace, surface gridSurfaceKey) (map[gridObjectKey]*folderGridLayout, map[gridObjectKey]string, map[gridCoord]gridObjectKey) {
	layouts := map[gridObjectKey]*folderGridLayout{}
	names := map[gridObjectKey]string{}
	occupants := map[gridCoord]gridObjectKey{}
	if surface.containerID == "" {
		for _, c := range ws.Containers {
			if c.GroupID != surface.groupID {
				continue
			}
			key := gridObjectKey{categoryID: ws.ID, kind: "container", id: c.ID}
			layouts[key] = cloneLayoutPtr(c.Layout)
			names[key] = c.Name
			if c.Layout != nil {
				occupants[gridCoord{x: c.Layout.X, y: c.Layout.Y}] = key
			}
		}
	}
	for _, item := range ws.Items {
		if item.GroupID != surface.groupID || item.ContainerID != surface.containerID {
			continue
		}
		key := gridObjectKey{categoryID: ws.ID, kind: "item", id: item.ID}
		layout := item.Layout
		if surface.containerID != "" {
			layout = item.ContainerLayout
		}
		layouts[key] = cloneLayoutPtr(layout)
		names[key] = item.Name
		if layout != nil {
			occupants[gridCoord{x: layout.X, y: layout.Y}] = key
		}
	}
	return layouts, names, occupants
}

func applyObjectLayoutUpdate(ws *categoryWorkspace, containerID string, obj gridObjectKey, setLayout bool, layout *folderGridLayout, setOrder bool, pageOrder int64, now int64, nowStr string) {
	if obj.kind == "container" {
		for i := range ws.Containers {
			if ws.Containers[i].ID != obj.id {
				continue
			}
			if setLayout {
				ws.Containers[i].Layout = cloneLayoutPtr(layout)
			}
			if setOrder {
				ws.Containers[i].PageOrder = pageOrder
			}
			ws.Containers[i].UpdatedAtMS, ws.Containers[i].UpdatedAt = now, nowStr
			return
		}
		return
	}
	for i := range ws.Items {
		if ws.Items[i].ID != obj.id {
			continue
		}
		if setLayout {
			if containerID != "" {
				ws.Items[i].ContainerLayout = cloneLayoutPtr(layout)
			} else {
				ws.Items[i].Layout = cloneLayoutPtr(layout)
			}
		}
		if setOrder {
			ws.Items[i].PageOrder = pageOrder
		}
		ws.Items[i].UpdatedAtMS, ws.Items[i].UpdatedAt = now, nowStr
		return
	}
}

func setTargetLayoutAndOrder(ws *categoryWorkspace, target resolvedLayoutTarget, layout *folderGridLayout, order int64, setOrder bool, now int64, nowStr string) {
	obj := gridObjectKey{categoryID: target.categoryID, kind: target.kind, id: target.id}
	applyObjectLayoutUpdate(ws, target.containerID, obj, true, layout, setOrder, order, now, nowStr)
}

func resolveLayoutScope(ws categoryWorkspace, rawGroup, rawContainer string) (string, string, error) {
	groupID, containerID, _, err := resolveOptionalLayoutScope(ws, rawGroup, rawContainer)
	return groupID, containerID, err
}

func resolveOptionalLayoutScope(ws categoryWorkspace, rawGroup, rawContainer string) (string, string, bool, error) {
	groupID := ""
	if strings.TrimSpace(rawGroup) != "" {
		var err error
		groupID, err = resolveGroupID(ws.Groups, rawGroup)
		if err != nil {
			return "", "", false, err
		}
	}
	rawContainer = strings.TrimSpace(rawContainer)
	if rawContainer == "" {
		return groupID, "", false, nil
	}
	if strings.EqualFold(rawContainer, "none") || strings.EqualFold(rawContainer, "desktop") {
		return groupID, "", true, nil
	}
	c, err := resolveContainer(ws.Containers, groupID, rawContainer)
	if err != nil {
		return "", "", false, err
	}
	if groupID == "" {
		groupID = c.GroupID
	}
	return groupID, c.ID, false, nil
}

func resolveLayoutTarget(ws categoryWorkspace, groupID, containerID string, desktopOnly bool, kind, rawID string) (resolvedLayoutTarget, error) {
	rawID = strings.TrimSpace(rawID)
	if kind == "container" {
		if containerID != "" {
			return resolvedLayoutTarget{}, fmt.Errorf("收纳夹不能嵌套在收纳夹 %s 内", containerID)
		}
		c, err := resolveContainer(ws.Containers, groupID, rawID)
		if err != nil {
			return resolvedLayoutTarget{}, err
		}
		return targetFromContainer(ws.ID, c), nil
	}
	if kind == "item" || containerID != "" {
		item, err := resolveItemInLayoutScope(ws, groupID, containerID, desktopOnly, rawID)
		if err != nil {
			return resolvedLayoutTarget{}, err
		}
		return targetFromItem(ws.ID, item), nil
	}
	return resolveLayoutTargetAuto(ws, groupID, desktopOnly, rawID)
}

func resolveItemInLayoutScope(ws categoryWorkspace, groupID, containerID string, desktopOnly bool, raw string) (collectionItem, error) {
	var exact *collectionItem
	var byName []collectionItem
	for _, item := range ws.Items {
		if groupID != "" && item.GroupID != groupID {
			continue
		}
		if containerID != "" && item.ContainerID != containerID {
			continue
		}
		if desktopOnly && item.ContainerID != "" {
			continue
		}
		if item.ID == raw {
			cp := item
			exact = &cp
			break
		}
		if item.Name == raw {
			byName = append(byName, item)
		}
	}
	if exact != nil {
		return *exact, nil
	}
	if len(byName) == 1 {
		return byName[0], nil
	}
	if len(byName) > 1 {
		ids := make([]string, 0, len(byName))
		for _, item := range byName {
			ids = append(ids, item.ID)
		}
		return collectionItem{}, fmt.Errorf("收藏名称 %q 不唯一，请改用 ID：%s", raw, strings.Join(ids, "、"))
	}
	return collectionItem{}, fmt.Errorf("在目标范围内找不到收藏: %s/%s", ws.ID, raw)
}

func resolveLayoutTargetAuto(ws categoryWorkspace, groupID string, desktopOnly bool, raw string) (resolvedLayoutTarget, error) {
	var exact []resolvedLayoutTarget
	var byName []resolvedLayoutTarget
	for _, item := range ws.Items {
		if groupID != "" && item.GroupID != groupID {
			continue
		}
		if desktopOnly && item.ContainerID != "" {
			continue
		}
		if item.ID == raw {
			exact = append(exact, targetFromItem(ws.ID, item))
		} else if item.Name == raw {
			byName = append(byName, targetFromItem(ws.ID, item))
		}
	}
	for _, c := range ws.Containers {
		if groupID != "" && c.GroupID != groupID {
			continue
		}
		if c.ID == raw {
			exact = append(exact, targetFromContainer(ws.ID, c))
		} else if c.Name == raw {
			byName = append(byName, targetFromContainer(ws.ID, c))
		}
	}
	if len(exact) == 1 {
		return exact[0], nil
	}
	if len(exact) > 1 {
		return resolvedLayoutTarget{}, fmt.Errorf("ID %q 同时匹配收藏和收纳夹，请指定 --kind item 或 container", raw)
	}
	if len(byName) == 1 {
		return byName[0], nil
	}
	if len(byName) > 1 {
		labels := make([]string, 0, len(byName))
		for _, h := range byName {
			labels = append(labels, h.kind+":"+h.id)
		}
		return resolvedLayoutTarget{}, fmt.Errorf("名称 %q 不唯一，请改用 ID 或指定 --kind：%s", raw, strings.Join(labels, "、"))
	}
	return resolvedLayoutTarget{}, fmt.Errorf("找不到定位对象: %s/%s", ws.ID, raw)
}

func targetFromItem(categoryID string, item collectionItem) resolvedLayoutTarget {
	layout := item.Layout
	if item.ContainerID != "" {
		layout = item.ContainerLayout
	}
	return resolvedLayoutTarget{
		categoryID:  categoryID,
		groupID:     item.GroupID,
		containerID: item.ContainerID,
		kind:        "item",
		id:          item.ID,
		name:        item.Name,
		layout:      cloneLayoutPtr(layout),
		pageOrder:   item.PageOrder,
	}
}

func targetFromContainer(categoryID string, c desktopContainer) resolvedLayoutTarget {
	return resolvedLayoutTarget{
		categoryID: categoryID,
		groupID:    c.GroupID,
		kind:       "container",
		id:         c.ID,
		name:       c.Name,
		layout:     cloneLayoutPtr(c.Layout),
		pageOrder:  c.PageOrder,
	}
}

func layoutEntryFromTarget(ws categoryWorkspace, target resolvedLayoutTarget) layoutEntryView {
	groups, containers := workspaceNameMaps(ws)
	return layoutEntryView{
		CategoryID:    ws.ID,
		GroupID:       target.groupID,
		GroupName:     groups[target.groupID],
		ContainerID:   target.containerID,
		ContainerName: containers[target.containerID],
		Kind:          target.kind,
		ID:            target.id,
		Name:          target.name,
		Layout:        cloneLayoutPtr(target.layout),
		PageOrder:     target.pageOrder,
	}
}

func collectTouchedEntries(ws categoryWorkspace, touched []gridObjectKey) []layoutEntryView {
	groups, containers := workspaceNameMaps(ws)
	seen := map[gridObjectKey]bool{}
	out := make([]layoutEntryView, 0, len(touched))
	for _, obj := range touched {
		if seen[obj] {
			continue
		}
		seen[obj] = true
		if obj.kind == "container" {
			if c, ok := findContainer(ws.Containers, obj.id); ok {
				out = append(out, layoutEntryFromTarget(ws, targetFromContainer(ws.ID, c)))
			}
			continue
		}
		for _, item := range ws.Items {
			if item.ID == obj.id {
				out = append(out, layoutEntryView{
					CategoryID:    ws.ID,
					GroupID:       item.GroupID,
					GroupName:     groups[item.GroupID],
					ContainerID:   item.ContainerID,
					ContainerName: containers[item.ContainerID],
					Kind:          "item",
					ID:            item.ID,
					Name:          item.Name,
					Layout:        cloneLayoutPtr(activeItemLayout(item)),
					PageOrder:     item.PageOrder,
				})
				break
			}
		}
	}
	return out
}

func activeItemLayout(item collectionItem) *folderGridLayout {
	if item.ContainerID != "" {
		return item.ContainerLayout
	}
	return item.Layout
}

func cloneLayoutPtr(raw *folderGridLayout) *folderGridLayout {
	if raw == nil {
		return nil
	}
	return layoutPtr(*raw)
}

func viewWorkspace(view categoryWorkspaceView) categoryWorkspace {
	return categoryWorkspace{
		ID: view.ID, Groups: view.Groups, Items: view.Items, Containers: view.Containers, Desktop: view.Desktop,
	}
}

func parseStrictCoordPair(rawX, rawY string) (folderGridLayout, error) {
	x, err := strconv.Atoi(strings.TrimSpace(rawX))
	if err != nil {
		return folderGridLayout{}, fmt.Errorf("X 坐标必须是整数: %s", rawX)
	}
	y, err := strconv.Atoi(strings.TrimSpace(rawY))
	if err != nil {
		return folderGridLayout{}, fmt.Errorf("Y 坐标必须是整数: %s", rawY)
	}
	coord, err := validateGridLayout(folderGridLayout{X: x, Y: y})
	if err != nil {
		return folderGridLayout{}, fmt.Errorf("坐标越界：%s", localizeLayoutBoundsError(err))
	}
	return coord, nil
}

func localizeLayoutBoundsError(err error) string {
	if err == nil {
		return ""
	}
	return fmt.Sprintf("x 和 y 必须在 0 到 %d 之间（%s）", maxLayoutCoord, err.Error())
}
