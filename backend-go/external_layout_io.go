package main

import (
	"encoding/json"
	"fmt"
	"strings"

	control "fast-window-folders-control"
)

const layoutSnapshotFormat = "folders-layout"
const layoutSnapshotVersion = 1

type layoutSnapshotScope struct {
	Category  string `json:"category,omitempty"`
	Group     string `json:"group,omitempty"`
	Container string `json:"container,omitempty"`
}

type layoutSnapshot struct {
	Format        string              `json:"format"`
	SchemaVersion int                 `json:"schemaVersion"`
	ExportedAt    string              `json:"exportedAt"`
	SourceVersion string              `json:"sourceVersion,omitempty"`
	Scope         layoutSnapshotScope `json:"scope"`
	Entries       []layoutEntryView   `json:"entries"`
}

type parsedLayoutSetSpec struct {
	kind        string
	id          string
	groupID     string
	containerID string
	layout      folderGridLayout
}

type layoutSnapshotEntryInput struct {
	CategoryID  string            `json:"categoryId"`
	GroupID     string            `json:"groupId"`
	ContainerID string            `json:"containerId"`
	Kind        string            `json:"kind"`
	ID          string            `json:"id"`
	X           *int              `json:"x"`
	Y           *int              `json:"y"`
	Layout      *folderGridLayout `json:"layout"`
	PageOrder   *int64            `json:"pageOrder"`
}

func parseLayoutSetSpecs(a control.Args) ([]parsedLayoutSetSpec, error) {
	if a["items"] == "" {
		coord, err := parseStrictCoordPair(a["x"], a["y"])
		if err != nil {
			return nil, err
		}
		return []parsedLayoutSetSpec{{kind: a["kind"], id: a["id"], layout: coord}}, nil
	}
	raw := strings.TrimSpace(a["items"])
	if strings.HasPrefix(raw, "[") || strings.HasPrefix(raw, "{") {
		return parseLayoutSetJSON(raw)
	}
	return parseLayoutSetShorthand(raw)
}

func parseLayoutSetJSON(raw string) ([]parsedLayoutSetSpec, error) {
	var inputs []layoutSnapshotEntryInput
	if strings.HasPrefix(raw, "[") {
		if err := json.Unmarshal([]byte(raw), &inputs); err != nil {
			return nil, fmt.Errorf("解析 --items JSON 失败: %w", err)
		}
	} else {
		var envelope struct {
			Items   []layoutSnapshotEntryInput `json:"items"`
			Entries []layoutSnapshotEntryInput `json:"entries"`
		}
		if err := json.Unmarshal([]byte(raw), &envelope); err != nil {
			return nil, fmt.Errorf("解析 --items JSON 失败: %w", err)
		}
		inputs = envelope.Items
		if len(inputs) == 0 {
			inputs = envelope.Entries
		}
	}
	if len(inputs) == 0 {
		return nil, fmt.Errorf("--items 不能为空")
	}
	out := make([]parsedLayoutSetSpec, 0, len(inputs))
	for i, item := range inputs {
		spec, err := specFromEntryInput(item, i)
		if err != nil {
			return nil, err
		}
		out = append(out, spec)
	}
	return out, nil
}

func specFromEntryInput(item layoutSnapshotEntryInput, index int) (parsedLayoutSetSpec, error) {
	id := strings.TrimSpace(item.ID)
	if id == "" {
		return parsedLayoutSetSpec{}, fmt.Errorf("第 %d 项缺少 id", index+1)
	}
	kind := strings.TrimSpace(item.Kind)
	if kind != "" && kind != "item" && kind != "container" {
		return parsedLayoutSetSpec{}, fmt.Errorf("第 %d 项 kind 无效：%s", index+1, kind)
	}
	coord, err := coordFromEntryInput(item, index)
	if err != nil {
		return parsedLayoutSetSpec{}, err
	}
	return parsedLayoutSetSpec{
		kind:        kind,
		id:          id,
		groupID:     strings.TrimSpace(item.GroupID),
		containerID: strings.TrimSpace(item.ContainerID),
		layout:      coord,
	}, nil
}

func coordFromEntryInput(item layoutSnapshotEntryInput, index int) (folderGridLayout, error) {
	if item.Layout != nil {
		coord, err := validateGridLayout(*item.Layout)
		if err != nil {
			return folderGridLayout{}, fmt.Errorf("第 %d 项坐标越界：%s", index+1, localizeLayoutBoundsError(err))
		}
		return coord, nil
	}
	if item.X == nil || item.Y == nil {
		return folderGridLayout{}, fmt.Errorf("第 %d 项缺少 x/y 坐标", index+1)
	}
	coord, err := validateGridLayout(folderGridLayout{X: *item.X, Y: *item.Y})
	if err != nil {
		return folderGridLayout{}, fmt.Errorf("第 %d 项坐标越界：%s", index+1, localizeLayoutBoundsError(err))
	}
	return coord, nil
}

func parseLayoutSetShorthand(raw string) ([]parsedLayoutSetSpec, error) {
	var tokens []string
	if strings.ContainsAny(raw, ";\r\n") {
		tokens = strings.FieldsFunc(raw, func(r rune) bool { return r == ';' || r == '\n' || r == '\r' })
	} else {
		tokens = strings.Split(raw, ",")
	}
	out := make([]parsedLayoutSetSpec, 0, len(tokens))
	for _, token := range tokens {
		token = strings.TrimSpace(token)
		if token == "" {
			continue
		}
		spec, err := parseSingleShorthandSpec(token)
		if err != nil {
			return nil, err
		}
		out = append(out, spec)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("--items 不能为空")
	}
	return out, nil
}

func parseSingleShorthandSpec(token string) (parsedLayoutSetSpec, error) {
	lhs, rhs, ok := strings.Cut(token, "=")
	if !ok {
		return parsedLayoutSetSpec{}, fmt.Errorf("无效的定位项 %q，格式应为 ID=X:Y（如 item1=2:1）", token)
	}
	lhs, rhs = strings.TrimSpace(lhs), strings.TrimSpace(rhs)
	kind := ""
	id := lhs
	if k, rest, hasPrefix := strings.Cut(lhs, ":"); hasPrefix && (k == "item" || k == "container") {
		kind, id = k, strings.TrimSpace(rest)
	}
	if id == "" {
		return parsedLayoutSetSpec{}, fmt.Errorf("定位项 %q 缺少 ID", token)
	}
	sep := ":"
	if !strings.Contains(rhs, ":") && strings.Contains(rhs, ",") {
		sep = ","
	}
	rx, ry, ok := strings.Cut(rhs, sep)
	if !ok {
		return parsedLayoutSetSpec{}, fmt.Errorf("定位项 %q 的坐标格式无效，应为 X:Y", token)
	}
	coord, err := parseStrictCoordPair(rx, ry)
	if err != nil {
		return parsedLayoutSetSpec{}, fmt.Errorf("定位项 %q %w", token, err)
	}
	return parsedLayoutSetSpec{kind: kind, id: id, layout: coord}, nil
}

func resolveLayoutSpecTarget(ws categoryWorkspace, defaultGroup, defaultContainer string, desktopOnly bool, spec parsedLayoutSetSpec) (resolvedLayoutTarget, error) {
	groupID, containerID, scopeDesktopOnly := defaultGroup, defaultContainer, desktopOnly
	if spec.groupID != "" {
		g, err := resolveGroupID(ws.Groups, spec.groupID)
		if err != nil {
			return resolvedLayoutTarget{}, err
		}
		if groupID != "" && groupID != g {
			return resolvedLayoutTarget{}, fmt.Errorf("定位项 %s 的分组 %s 与指定分组 %s 不匹配", spec.id, g, groupID)
		}
		groupID = g
	}
	if spec.containerID != "" {
		c, err := resolveContainer(ws.Containers, groupID, spec.containerID)
		if err != nil {
			return resolvedLayoutTarget{}, err
		}
		if containerID != "" && containerID != c.ID {
			return resolvedLayoutTarget{}, fmt.Errorf("定位项 %s 的收纳夹 %s 与指定收纳夹 %s 不匹配", spec.id, c.ID, containerID)
		}
		containerID = c.ID
		scopeDesktopOnly = false
	}
	return resolveLayoutTarget(ws, groupID, containerID, scopeDesktopOnly, spec.kind, spec.id)
}

func queryLayoutExport(doc collectionsDoc, version string, a control.Args) (layoutSnapshot, error) {
	workspaces, groupID, err := resolveListWorkspaces(doc, a["category"], a["group"], true)
	if err != nil {
		return layoutSnapshot{}, err
	}
	containerFilter, desktopOnly, workspaces, err := resolveContainerFilter(workspaces, groupID, a["container"])
	if err != nil {
		return layoutSnapshot{}, err
	}
	entries := []layoutEntryView{}
	for _, ws := range workspaces {
		groups, containers := workspaceNameMaps(ws)
		entries = append(entries, exportWorkspaceEntries(ws, groupID, containerFilter, desktopOnly, groups, containers)...)
	}
	scope := layoutSnapshotScope{Category: a["category"], Group: groupID, Container: containerFilter}
	if desktopOnly {
		scope.Container = "none"
	}
	return layoutSnapshot{
		Format:        layoutSnapshotFormat,
		SchemaVersion: layoutSnapshotVersion,
		ExportedAt:    nowText(),
		SourceVersion: version,
		Scope:         scope,
		Entries:       entries,
	}, nil
}

func exportWorkspaceEntries(ws categoryWorkspace, groupID, containerFilter string, desktopOnly bool, groups, containers map[string]string) []layoutEntryView {
	if containerFilter != "" {
		c, ok := findContainer(ws.Containers, containerFilter)
		if !ok {
			return nil
		}
		return collectSurfaceEntries(ws, c.GroupID, containerFilter, groups, containers)
	}
	out := []layoutEntryView{}
	for _, g := range ws.Groups {
		if groupID != "" && g.ID != groupID {
			continue
		}
		out = append(out, collectSurfaceEntries(ws, g.ID, "", groups, containers)...)
		if desktopOnly {
			continue
		}
		for _, c := range ws.Containers {
			if c.GroupID != g.ID {
				continue
			}
			out = append(out, collectSurfaceEntries(ws, g.ID, c.ID, groups, containers)...)
		}
	}
	return out
}

func (svc *service) externalLayoutApplySnapshot(doc collectionsDoc, a control.Args, restoreMode bool) (mutationResult, error) {
	rawEntries, err := parseLayoutSnapshotPayload(a["data"])
	if err != nil {
		return mutationResult{}, err
	}
	conflictPolicy := firstNonEmpty(strings.TrimSpace(a["on-conflict"]), "error")
	defaultMissing := "error"
	if restoreMode {
		defaultMissing = "skip"
	}
	missingPolicy := firstNonEmpty(strings.TrimSpace(a["missing"]), defaultMissing)

	wsByCat, err := editableWorkspaceMap(doc)
	if err != nil {
		return mutationResult{}, err
	}
	scopeCat := strings.TrimSpace(a["category"])
	opsBySurface := map[gridSurfaceKey][]desiredLayoutOp{}
	surfaceOrder := []gridSurfaceKey{}
	skipped := 0

	for i, raw := range rawEntries {
		catID := firstNonEmpty(strings.TrimSpace(raw.CategoryID), scopeCat)
		if scopeCat != "" && raw.CategoryID != "" && raw.CategoryID != scopeCat {
			continue
		}
		if catID == "" {
			return mutationResult{}, fmt.Errorf("第 %d 项缺少 categoryId（可通过 --category 指定默认分类）", i+1)
		}
		ws, ok := wsByCat[catID]
		if !ok {
			return mutationResult{}, fmt.Errorf("第 %d 项分类无效: %s", i+1, catID)
		}
		op, skip, err := buildSnapshotOp(*ws, raw, i, a["group"], a["container"], restoreMode, missingPolicy)
		if err != nil {
			return mutationResult{}, err
		}
		if skip {
			skipped++
			continue
		}
		if _, exists := opsBySurface[op.surface]; !exists {
			surfaceOrder = append(surfaceOrder, op.surface)
		}
		opsBySurface[op.surface] = append(opsBySurface[op.surface], op)
	}

	var totalStats surfaceApplyStats
	touchedByCat := map[string][]gridObjectKey{}
	modifiedCats := map[string]bool{}
	for _, surface := range surfaceOrder {
		ws := wsByCat[surface.categoryID]
		stats, err := applySurfacePlacements(ws, surface, opsBySurface[surface], conflictPolicy, restoreMode)
		if err != nil {
			return mutationResult{}, err
		}
		totalStats.applied += stats.applied
		totalStats.swapped += stats.swapped
		totalStats.displaced += stats.displaced
		touchedByCat[surface.categoryID] = append(touchedByCat[surface.categoryID], stats.touched...)
		modifiedCats[surface.categoryID] = true
	}

	if len(modifiedCats) > 0 {
		if err := svc.commitMultiWorkspaceLayouts(doc, wsByCat, modifiedCats); err != nil {
			return mutationResult{}, err
		}
	}
	entries := []layoutEntryView{}
	for _, catID := range doc.CategoryOrder {
		if len(touchedByCat[catID]) == 0 {
			continue
		}
		entries = append(entries, collectTouchedEntries(*wsByCat[catID], touchedByCat[catID])...)
	}
	data := map[string]any{
		"status":  "saved",
		"swapped": totalStats.swapped,
		"skipped": skipped,
		"entries": entries,
	}
	if restoreMode {
		data["restored"] = totalStats.applied
		data["displaced"] = totalStats.displaced
		data["count"] = totalStats.applied
	} else {
		data["applied"] = totalStats.applied
		data["count"] = totalStats.applied
	}
	return mutationResult{Data: data}, nil
}

func buildSnapshotOp(ws categoryWorkspace, raw layoutSnapshotEntryInput, index int, filterGroup, filterContainer string, restoreMode bool, missingPolicy string) (desiredLayoutOp, bool, error) {
	if !restoreMode && raw.Layout == nil && (raw.X == nil || raw.Y == nil) {
		return desiredLayoutOp{}, true, nil
	}
	groupID, containerID, desktopOnly, err := resolveOptionalLayoutScope(ws, filterGroup, filterContainer)
	if err != nil {
		return desiredLayoutOp{}, false, err
	}
	if groupID != "" && raw.GroupID != "" && !matchesGroupFilter(ws.Groups, raw.GroupID, groupID) {
		return desiredLayoutOp{}, true, nil
	}
	if containerID != "" && raw.ContainerID != "" && raw.ContainerID != containerID {
		return desiredLayoutOp{}, true, nil
	}
	if desktopOnly && raw.ContainerID != "" {
		return desiredLayoutOp{}, true, nil
	}
	target, err := resolveLayoutTarget(ws, groupID, containerID, desktopOnly, strings.TrimSpace(raw.Kind), strings.TrimSpace(raw.ID))
	if err != nil {
		if missingPolicy == "skip" {
			return desiredLayoutOp{}, true, nil
		}
		return desiredLayoutOp{}, false, fmt.Errorf("第 %d 项 %w", index+1, err)
	}
	var nextLayout *folderGridLayout
	if raw.Layout != nil {
		valid, err := validateGridLayout(*raw.Layout)
		if err != nil {
			return desiredLayoutOp{}, false, fmt.Errorf("第 %d 项坐标越界：%s", index+1, localizeLayoutBoundsError(err))
		}
		nextLayout = layoutPtr(valid)
	} else if raw.X != nil || raw.Y != nil {
		if raw.X == nil || raw.Y == nil {
			return desiredLayoutOp{}, false, fmt.Errorf("第 %d 项缺少完整的 x/y 坐标", index+1)
		}
		valid, err := validateGridLayout(folderGridLayout{X: *raw.X, Y: *raw.Y})
		if err != nil {
			return desiredLayoutOp{}, false, fmt.Errorf("第 %d 项坐标越界：%s", index+1, localizeLayoutBoundsError(err))
		}
		nextLayout = layoutPtr(valid)
	}
	op := desiredLayoutOp{
		obj:       gridObjectKey{categoryID: ws.ID, kind: target.kind, id: target.id},
		surface:   gridSurfaceKey{categoryID: ws.ID, groupID: target.groupID, containerID: target.containerID},
		name:      target.name,
		setLayout: true,
		layout:    nextLayout,
	}
	if restoreMode && raw.PageOrder != nil && *raw.PageOrder >= 0 {
		op.setOrder = true
		op.pageOrder = *raw.PageOrder
	}
	return op, false, nil
}

func matchesGroupFilter(groups []collectionGroup, rawGroup, targetGroupID string) bool {
	resolved, err := resolveGroupID(groups, rawGroup)
	return err == nil && resolved == targetGroupID
}

func parseLayoutSnapshotPayload(raw string) ([]layoutSnapshotEntryInput, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, fmt.Errorf("布局数据不能为空")
	}
	if strings.HasPrefix(trimmed, "[") {
		var entries []layoutSnapshotEntryInput
		if err := json.Unmarshal([]byte(trimmed), &entries); err != nil {
			return nil, fmt.Errorf("解析布局 JSON 数组失败: %w", err)
		}
		return entries, nil
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal([]byte(trimmed), &obj); err != nil {
		return nil, fmt.Errorf("解析布局 JSON 失败: %w", err)
	}
	// Accept folders-cli --json wrapped reply envelope transparently.
	if dataRaw, ok := obj["data"]; ok && len(dataRaw) > 0 {
		if _, hasEntries := obj["entries"]; !hasEntries {
			return parseLayoutSnapshotPayload(string(dataRaw))
		}
	}
	if formatRaw, ok := obj["format"]; ok {
		var format string
		if err := json.Unmarshal(formatRaw, &format); err != nil || (format != "" && format != layoutSnapshotFormat) {
			return nil, fmt.Errorf("不支持的布局快照格式: %s", format)
		}
	}
	entriesRaw, ok := obj["entries"]
	if !ok {
		entriesRaw, ok = obj["items"]
	}
	if !ok {
		return nil, fmt.Errorf("布局数据缺少 entries 字段")
	}
	var entries []layoutSnapshotEntryInput
	if err := json.Unmarshal(entriesRaw, &entries); err != nil {
		return nil, fmt.Errorf("解析布局 entries 失败: %w", err)
	}
	return entries, nil
}

func editableWorkspaceMap(doc collectionsDoc) (map[string]*categoryWorkspace, error) {
	out := make(map[string]*categoryWorkspace, len(doc.Categories)+1)
	for i := range doc.Categories {
		ws := doc.Categories[i]
		ws.Items = append([]collectionItem(nil), ws.Items...)
		ws.Containers = append([]desktopContainer(nil), ws.Containers...)
		out[ws.ID] = &ws
	}
	allWs, err := buildAllCategoryWorkspace(doc)
	if err != nil {
		return nil, err
	}
	out["all"] = &allWs
	return out, nil
}

func (svc *service) commitMultiWorkspaceLayouts(doc collectionsDoc, wsByCat map[string]*categoryWorkspace, modified map[string]bool) error {
	for i := range doc.Categories {
		catID := doc.Categories[i].ID
		if modified[catID] {
			doc.Categories[i] = *wsByCat[catID]
		}
	}
	if modified["all"] {
		allWs := wsByCat["all"]
		refs := make([]allViewItemReference, 0, len(allWs.Items))
		for _, item := range allWs.Items {
			refs = append(refs, allViewItemReference{
				GroupID: item.GroupID, CategoryID: item.SourceCategoryID, ItemID: item.SourceItemID,
				ContainerID: item.ContainerID, Layout: item.Layout, ContainerLayout: item.ContainerLayout, PageOrder: item.PageOrder,
			})
		}
		doc.AllView.Groups, doc.AllView.Items, doc.AllView.Containers = allWs.Groups, refs, allWs.Containers
	}
	return svc.writeCollections(doc)
}

func parseOptionalKeepLayout(a control.Args, defaultValue bool) bool {
	raw := strings.TrimSpace(a["keep-layout"])
	if raw == "" {
		return defaultValue
	}
	return raw == "true"
}

func parseOptionalExplicitCoord(a control.Args) (*folderGridLayout, error) {
	if strings.TrimSpace(a["x"]) == "" {
		return nil, nil
	}
	coord, err := parseStrictCoordPair(a["x"], a["y"])
	if err != nil {
		return nil, err
	}
	return layoutPtr(coord), nil
}

func checkSingleSlotAvailable(ws categoryWorkspace, surface gridSurfaceKey, coord folderGridLayout, ignoreObj gridObjectKey) (gridObjectKey, string, bool) {
	_, names, occupants := snapshotSurfaceState(ws, surface)
	occ, exists := occupants[gridCoord{x: coord.X, y: coord.Y}]
	if !exists || occ == ignoreObj {
		return gridObjectKey{}, "", false
	}
	return occ, names[occ], true
}
