package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

func defaultCollectionsDoc() collectionsDoc {
	categories := []categoryWorkspace{
		defaultCategoryWorkspace("all"),
		defaultCategoryWorkspace("folder"),
		defaultCategoryWorkspace("url"),
		defaultCategoryWorkspace("file"),
	}
	active := categories[0]
	return collectionsDoc{
		SchemaVersion:    dataSchemaVersion,
		DataVersion:      dataVersion,
		ActiveCategoryID: defaultCategoryID,
		CategoryOrder:    defaultCategoryOrder(),
		Categories:       categories,
		UIState:          defaultUIState(categories),
		UpdatedAt:        nowText(),
		Groups:           active.Groups,
		Items:            active.Items,
		Containers:       active.Containers,
		Desktop:          active.Desktop,
	}
}

func defaultTargetKindOrder() []string {
	return []string{"url", "folder", "file"}
}

func defaultUIState(categories []categoryWorkspace) foldersUIState {
	return foldersUIState{
		ActiveCategoryID:  defaultCategoryID,
		GroupIDByCategory: defaultGroupIDByCategory(categories),
		KeyboardNavOrigin: defaultKeyboardNavOrigin,
		TargetKindOrder:   defaultTargetKindOrder(),
	}
}

func defaultGroupIDByCategory(categories []categoryWorkspace) map[string]string {
	groupIDByCategory := make(map[string]string, len(categories))
	for _, workspace := range categories {
		if len(workspace.Groups) > 0 {
			groupIDByCategory[workspace.ID] = workspace.Groups[0].ID
		} else {
			groupIDByCategory[workspace.ID] = ""
		}
	}
	return groupIDByCategory
}

func defaultCategoryWorkspace(id string) categoryWorkspace {
	groupName := "默认"
	if id == "all" {
		groupName = "全部"
	}
	return categoryWorkspace{ID: id, Groups: []collectionGroup{{ID: defaultGroupID, Name: groupName}}, Items: []collectionItem{}, Containers: []desktopContainer{}, Desktop: desktopState{IconLayout: defaultDesktopIconLayout()}}
}

func decodeCurrentCollectionsDoc(payload []byte) (collectionsDoc, error) {
	if len(bytes.TrimSpace(payload)) == 0 {
		return collectionsDoc{}, errors.New("collections data file is empty")
	}
	var input collectionsDocInput
	if err := json.Unmarshal(payload, &input); err != nil {
		return collectionsDoc{}, fmt.Errorf("parse collections data failed: %w", err)
	}
	if err := validateCurrentDocEnvelope(input); err != nil {
		return collectionsDoc{}, err
	}
	categories := make([]categoryWorkspace, 0, len(*input.Categories))
	for index, raw := range *input.Categories {
		workspace, err := decodeCategoryWorkspace(raw)
		if err != nil {
			return collectionsDoc{}, fmt.Errorf("categories[%d]: %w", index, err)
		}
		categories = append(categories, workspace)
	}
	uiState, err := decodeUIState(*input.UIState)
	if err != nil {
		return collectionsDoc{}, err
	}
	updatedAt := ""
	if input.UpdatedAt != nil {
		updatedAt = *input.UpdatedAt
	}
	doc := collectionsDoc{
		SchemaVersion:    *input.SchemaVersion,
		DataVersion:      *input.DataVersion,
		ActiveCategoryID: *input.ActiveCategoryID,
		CategoryOrder:    *input.CategoryOrder,
		Categories:       categories,
		UIState:          uiState,
		UpdatedAt:        updatedAt,
	}
	return normalizeCollectionsDoc(doc)
}

func validateCurrentDocEnvelope(input collectionsDocInput) error {
	if input.SchemaVersion == nil {
		return errors.New("collections data schemaVersion is required")
	}
	if *input.SchemaVersion != dataSchemaVersion {
		return fmt.Errorf("collections data schemaVersion %d is not supported; expected %d", *input.SchemaVersion, dataSchemaVersion)
	}
	if input.DataVersion == nil {
		return errors.New("collections data dataVersion is required")
	}
	if *input.DataVersion != dataVersion {
		return fmt.Errorf("collections dataVersion %d is not supported; expected %d after migrations", *input.DataVersion, dataVersion)
	}
	if input.ActiveCategoryID == nil {
		return errors.New("collections data activeCategoryId is required")
	}
	if input.CategoryOrder == nil {
		return errors.New("collections data categoryOrder is required")
	}
	if input.Categories == nil {
		return errors.New("collections data categories is required")
	}
	if input.UIState == nil {
		return errors.New("collections data uiState is required")
	}
	return nil
}

func decodeUIState(input foldersUIStateInput) (foldersUIState, error) {
	if input.ActiveCategoryID == nil {
		return foldersUIState{}, errors.New("collections data uiState.activeCategoryId is required")
	}
	if input.GroupIDByCategory == nil {
		return foldersUIState{}, errors.New("collections data uiState.groupIdByCategory is required")
	}
	keyboardNavOrigin := ""
	if input.KeyboardNavOrigin != nil {
		keyboardNavOrigin = *input.KeyboardNavOrigin
	}
	var targetKindOrder []string
	if input.TargetKindOrder != nil {
		targetKindOrder = append([]string(nil), (*input.TargetKindOrder)...)
	}
	return foldersUIState{
		ActiveCategoryID:  *input.ActiveCategoryID,
		GroupIDByCategory: *input.GroupIDByCategory,
		KeyboardNavOrigin: keyboardNavOrigin,
		TargetKindOrder:   targetKindOrder,
	}, nil
}

func decodeCategoryWorkspace(input categoryWorkspaceInput) (categoryWorkspace, error) {
	if input.ID == nil {
		return categoryWorkspace{}, errors.New("category id is required")
	}
	if input.Groups == nil {
		return categoryWorkspace{}, errors.New("groups is required")
	}
	if input.Items == nil {
		return categoryWorkspace{}, errors.New("items is required")
	}
	if input.Containers == nil {
		return categoryWorkspace{}, errors.New("containers is required")
	}
	if input.Desktop == nil {
		return categoryWorkspace{}, errors.New("desktop is required")
	}
	if input.Desktop.IconLayout == nil {
		return categoryWorkspace{}, errors.New("desktop.iconLayout is required")
	}
	iconLayout, err := decodeDesktopIconLayout(*input.Desktop.IconLayout)
	if err != nil {
		return categoryWorkspace{}, err
	}
	return categoryWorkspace{ID: *input.ID, Groups: *input.Groups, Items: *input.Items, Containers: *input.Containers, Desktop: desktopState{Wallpaper: input.Desktop.Wallpaper, IconLayout: iconLayout}}, nil
}

func decodeDesktopIconLayout(input desktopIconLayoutInput) (desktopIconLayout, error) {
	if input.RowGap == nil {
		return desktopIconLayout{}, errors.New("collections data desktop.iconLayout.rowGap is required")
	}
	if input.ColumnGap == nil {
		return desktopIconLayout{}, errors.New("collections data desktop.iconLayout.columnGap is required")
	}
	if input.IconScale == nil {
		return desktopIconLayout{}, errors.New("collections data desktop.iconLayout.iconScale is required")
	}
	return normalizeDesktopIconLayout(desktopIconLayout{RowGap: *input.RowGap, ColumnGap: *input.ColumnGap, IconScale: *input.IconScale})
}

func normalizeCollectionsDoc(doc collectionsDoc) (collectionsDoc, error) {
	categoryOrder, err := normalizeCategoryOrder(doc.CategoryOrder)
	if err != nil {
		return collectionsDoc{}, err
	}
	activeCategoryID := normalizeCategoryID(doc.ActiveCategoryID)
	if activeCategoryID == "" {
		return collectionsDoc{}, errors.New("valid activeCategoryId is required")
	}
	if len(doc.Categories) != len(defaultCategoryOrder()) {
		return collectionsDoc{}, errors.New("all, folder, url, and file collection categories are required")
	}
	categories := make([]categoryWorkspace, 0, len(doc.Categories))
	seenCategories := map[string]bool{}
	for i, raw := range doc.Categories {
		workspace, err := normalizeCategoryWorkspace(raw)
		if err != nil {
			return collectionsDoc{}, fmt.Errorf("categories[%d]: %w", i, err)
		}
		if seenCategories[workspace.ID] {
			return collectionsDoc{}, fmt.Errorf("duplicate category id: %s", workspace.ID)
		}
		seenCategories[workspace.ID] = true
		categories = append(categories, workspace)
	}
	for _, required := range defaultCategoryOrder() {
		if !seenCategories[required] {
			return collectionsDoc{}, fmt.Errorf("category is required: %s", required)
		}
	}
	position := map[string]int{}
	for index, categoryID := range categoryOrder {
		position[categoryID] = index
	}
	sort.SliceStable(categories, func(i, j int) bool { return position[categories[i].ID] < position[categories[j].ID] })
	active, _, err := workspaceByID(collectionsDoc{Categories: categories}, activeCategoryID)
	if err != nil {
		return collectionsDoc{}, err
	}
	uiState, err := normalizeUIStateWithWorkspaces(doc.UIState, categories)
	if err != nil {
		return collectionsDoc{}, err
	}
	return collectionsDoc{
		SchemaVersion:    dataSchemaVersion,
		DataVersion:      dataVersion,
		ActiveCategoryID: activeCategoryID,
		CategoryOrder:    categoryOrder,
		Categories:       categories,
		UIState:          uiState,
		UpdatedAt:        firstNonEmpty(doc.UpdatedAt, nowText()),
		Groups:           active.Groups,
		Items:            active.Items,
		Containers:       active.Containers,
		Desktop:          active.Desktop,
	}, nil
}

func normalizeCategoryWorkspace(raw categoryWorkspace) (categoryWorkspace, error) {
	categoryID := normalizeCategoryID(raw.ID)
	if categoryID == "" {
		return categoryWorkspace{}, errors.New("valid category id is required")
	}
	groups, err := normalizeGroups(raw.Groups)
	if err != nil {
		return categoryWorkspace{}, err
	}
	containers := make([]desktopContainer, 0, len(raw.Containers))
	containerIDs := map[string]bool{}
	containerGroupByID := map[string]string{}
	for i, containerRaw := range raw.Containers {
		container, err := normalizeDesktopContainer(containerRaw, groups, false)
		if err != nil {
			return categoryWorkspace{}, fmt.Errorf("containers[%d]: %w", i, err)
		}
		if containerIDs[container.ID] {
			return categoryWorkspace{}, fmt.Errorf("duplicate container id: %s", container.ID)
		}
		containers = append(containers, container)
		containerIDs[container.ID] = true
		containerGroupByID[container.ID] = container.GroupID
	}

	items := make([]collectionItem, 0, len(raw.Items))
	itemIDs := map[string]bool{}
	for i, itemRaw := range raw.Items {
		item, err := normalizeCollectionItem(itemRaw, groups, false)
		if err != nil {
			return categoryWorkspace{}, fmt.Errorf("items[%d]: %w", i, err)
		}
		if !isTargetKindAllowed(categoryID, item.Target.Kind) {
			return categoryWorkspace{}, fmt.Errorf("items[%d]: target kind must match category %s", i, categoryID)
		}
		if itemIDs[item.ID] {
			return categoryWorkspace{}, fmt.Errorf("duplicate item id: %s", item.ID)
		}
		if item.ContainerID != "" && !containerIDs[item.ContainerID] {
			return categoryWorkspace{}, fmt.Errorf("items[%d]: container not found: %s", i, item.ContainerID)
		}
		if item.ContainerID != "" && containerGroupByID[item.ContainerID] != item.GroupID {
			return categoryWorkspace{}, fmt.Errorf("items[%d]: container group mismatch: %s", i, item.ContainerID)
		}
		if item.ContainerID == "" && item.ContainerLayout != nil {
			return categoryWorkspace{}, fmt.Errorf("items[%d]: containerLayout requires containerId", i)
		}
		items = append(items, item)
		itemIDs[item.ID] = true
	}
	desktop, err := normalizeDesktopState(raw.Desktop)
	if err != nil {
		return categoryWorkspace{}, err
	}
	return categoryWorkspace{ID: categoryID, Groups: groups, Items: items, Containers: containers, Desktop: desktop}, nil
}

func normalizeGroups(raw []collectionGroup) ([]collectionGroup, error) {
	groups := make([]collectionGroup, 0, len(raw))
	seen := map[string]bool{}
	for i, group := range raw {
		normalized, err := normalizeGroup(group, false)
		if err != nil {
			return nil, fmt.Errorf("groups[%d]: %w", i, err)
		}
		if seen[normalized.ID] {
			return nil, fmt.Errorf("duplicate group id: %s", normalized.ID)
		}
		groups = append(groups, normalized)
		seen[normalized.ID] = true
	}

	return groups, nil
}

func normalizeGroup(raw collectionGroup, allowGeneratedID bool) (collectionGroup, error) {
	name := trimMax(raw.Name, 40)
	id := safeID(raw.ID, 32)
	if id == "" && allowGeneratedID {
		id = generatedSafeID("group", 32)
	}
	if id == "" {
		return collectionGroup{}, errors.New("group id is required")
	}
	if name == "" {
		return collectionGroup{}, errors.New("group name is required")
	}
	return collectionGroup{ID: id, Name: name}, nil
}

func normalizeCollectionItem(raw collectionItem, groups []collectionGroup, allowNewID bool) (collectionItem, error) {
	now := time.Now().UnixMilli()
	nowString := nowText()
	id := strings.TrimSpace(raw.ID)
	if id == "" && allowNewID {
		id = fmt.Sprintf("%d", now)
	}
	if id == "" {
		return collectionItem{}, errors.New("item id is required")
	}
	target, err := normalizeCollectionTarget(raw.Target)
	if err != nil {
		return collectionItem{}, err
	}
	name := strings.TrimSpace(raw.Name)
	// A page title was already bounded by the page reader. Preserve the full title,
	// including its site suffix, across unrelated layout edits and restarts.
	if target.Kind != "url" || raw.WebNameSource != webPageTitle {
		name = trimMax(name, 80)
	}
	if name == "" {
		name = trimMax(defaultItemName(target), 80)
		if name == "" || name == "." {
			return collectionItem{}, errors.New("item name is required")
		}
	}
	groupID, err := normalizeGroupID(raw.GroupID, groups)
	if err != nil {
		return collectionItem{}, err
	}
	pageOrder := raw.PageOrder
	if pageOrder < 0 {
		return collectionItem{}, errors.New("item pageOrder must be non-negative")
	}
	createdAt := raw.CreatedAtMS
	if createdAt <= 0 {
		createdAt = now
	}
	updatedAt := raw.UpdatedAtMS
	if updatedAt <= 0 {
		updatedAt = now
	}
	createdAtText := strings.TrimSpace(raw.CreatedAt)
	if createdAtText == "" {
		createdAtText = nowString
	}
	updatedAtText := strings.TrimSpace(raw.UpdatedAt)
	if updatedAtText == "" {
		updatedAtText = nowString
	}
	var itemLayout *folderGridLayout
	if raw.Layout != nil {
		normalizedLayout, err := validateGridLayout(*raw.Layout)
		if err != nil {
			return collectionItem{}, err
		}
		itemLayout = &normalizedLayout
	}
	var containerLayout *folderGridLayout
	if raw.ContainerLayout != nil {
		normalizedLayout, err := validateGridLayout(*raw.ContainerLayout)
		if err != nil {
			return collectionItem{}, err
		}
		containerLayout = &normalizedLayout
	}
	icon, err := validateDesktopIcon(raw.Icon)
	if err != nil {
		return collectionItem{}, err
	}
	return collectionItem{WebNameSource: raw.WebNameSource, WebIconSource: raw.WebIconSource, ID: id, Name: name, Target: target, GroupID: groupID, PageOrder: pageOrder, ContainerID: strings.TrimSpace(raw.ContainerID), CreatedAt: createdAtText, UpdatedAt: updatedAtText, CreatedAtMS: createdAt, UpdatedAtMS: updatedAt, Layout: itemLayout, ContainerLayout: containerLayout, Icon: icon}, nil
}

func normalizeCollectionTarget(raw collectionTarget) (collectionTarget, error) {
	switch strings.TrimSpace(raw.Kind) {
	case "folder":
		path := strings.TrimSpace(raw.Path)
		if path == "" {
			return collectionTarget{}, errors.New("folder path is required")
		}
		return collectionTarget{Kind: "folder", Path: path}, nil
	case "file":
		path := strings.TrimSpace(raw.Path)
		if path == "" {
			return collectionTarget{}, errors.New("file path is required")
		}
		return collectionTarget{Kind: "file", Path: path}, nil
	case "url":
		rawURL := strings.TrimSpace(raw.URL)
		parsed, err := url.ParseRequestURI(rawURL)
		if err != nil || parsed == nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
			return collectionTarget{}, errors.New("valid http or https url is required")
		}
		return collectionTarget{Kind: "url", URL: rawURL}, nil
	default:
		return collectionTarget{}, errors.New("target kind must be folder, url, or file")
	}
}

func defaultItemName(target collectionTarget) string {
	switch target.Kind {
	case "url":
		parsed, err := url.Parse(target.URL)
		if err == nil && parsed.Host != "" {
			return parsed.Host
		}
		return target.URL
	case "folder", "file":
		return filepath.Base(filepath.Clean(target.Path))
	default:
		return ""
	}
}

func normalizeDesktopContainer(raw desktopContainer, groups []collectionGroup, allowNewID bool) (desktopContainer, error) {
	now := time.Now().UnixMilli()
	nowString := nowText()
	id := strings.TrimSpace(raw.ID)
	if id == "" && allowNewID {
		id = fmt.Sprintf("container-%d", now)
	}
	if id == "" {
		return desktopContainer{}, errors.New("container id is required")
	}
	name := trimMax(raw.Name, 80)
	if name == "" {
		return desktopContainer{}, errors.New("container name is required")
	}
	groupID, err := normalizeGroupID(raw.GroupID, groups)
	if err != nil {
		return desktopContainer{}, err
	}
	pageOrder := raw.PageOrder
	if pageOrder < 0 {
		return desktopContainer{}, errors.New("container pageOrder must be non-negative")
	}
	createdAt := raw.CreatedAtMS
	if createdAt <= 0 {
		createdAt = now
	}
	updatedAt := raw.UpdatedAtMS
	if updatedAt <= 0 {
		updatedAt = now
	}
	createdAtText := strings.TrimSpace(raw.CreatedAt)
	if createdAtText == "" {
		createdAtText = nowString
	}
	updatedAtText := strings.TrimSpace(raw.UpdatedAt)
	if updatedAtText == "" {
		updatedAtText = nowString
	}
	var layout *folderGridLayout
	if raw.Layout != nil {
		normalizedLayout, err := validateGridLayout(*raw.Layout)
		if err != nil {
			return desktopContainer{}, err
		}
		layout = &normalizedLayout
	}
	return desktopContainer{ID: id, Name: name, GroupID: groupID, PageOrder: pageOrder, CreatedAt: createdAtText, UpdatedAt: updatedAtText, CreatedAtMS: createdAt, UpdatedAtMS: updatedAt, Layout: layout}, nil
}

func normalizeDesktopState(raw desktopState) (desktopState, error) {
	wallpaper, err := validateDesktopWallpaper(raw.Wallpaper)
	if err != nil {
		return desktopState{}, err
	}
	iconLayout, err := normalizeDesktopIconLayout(raw.IconLayout)
	if err != nil {
		return desktopState{}, err
	}
	return desktopState{Wallpaper: wallpaper, IconLayout: iconLayout}, nil
}

func defaultDesktopIconLayout() desktopIconLayout {
	return desktopIconLayout{RowGap: defaultDesktopIconGap, ColumnGap: defaultDesktopIconGap, IconScale: defaultDesktopIconScale}
}

func normalizeDesktopIconLayout(raw desktopIconLayout) (desktopIconLayout, error) {
	rowGap := raw.RowGap
	if rowGap < minDesktopIconGap || rowGap > maxDesktopIconGap {
		return desktopIconLayout{}, fmt.Errorf("desktop icon row gap must be between %d and %d", minDesktopIconGap, maxDesktopIconGap)
	}
	columnGap := raw.ColumnGap
	if columnGap < minDesktopIconGap || columnGap > maxDesktopIconGap {
		return desktopIconLayout{}, fmt.Errorf("desktop icon column gap must be between %d and %d", minDesktopIconGap, maxDesktopIconGap)
	}
	iconScale := raw.IconScale
	if iconScale < minDesktopIconScale || iconScale > maxDesktopIconScale {
		return desktopIconLayout{}, fmt.Errorf("desktop icon scale must be between %.2f and %.2f", minDesktopIconScale, maxDesktopIconScale)
	}
	return desktopIconLayout{RowGap: rowGap, ColumnGap: columnGap, IconScale: float64(int(iconScale*100+0.5)) / 100}, nil
}

func validateDesktopWallpaper(raw *desktopWallpaper) (*desktopWallpaper, error) {
	if raw == nil {
		return nil, nil
	}
	activeID := strings.TrimSpace(raw.ActiveID)
	if activeID == "" {
		return nil, errors.New("active wallpaper preset id is required")
	}
	if len(raw.Presets) == 0 {
		return nil, errors.New("wallpaper presets are required")
	}
	presets := make([]desktopWallpaperPreset, 0, len(raw.Presets))
	seen := map[string]bool{}
	hasActive := false
	for index, preset := range raw.Presets {
		normalized, err := validateDesktopWallpaperPreset(preset)
		if err != nil {
			return nil, fmt.Errorf("wallpaper presets[%d]: %w", index, err)
		}
		if seen[normalized.ID] {
			return nil, fmt.Errorf("duplicate wallpaper preset id: %s", normalized.ID)
		}
		if normalized.ID == activeID {
			hasActive = true
		}
		seen[normalized.ID] = true
		presets = append(presets, normalized)
	}
	if !hasActive {
		return nil, fmt.Errorf("active wallpaper preset not found: %s", activeID)
	}
	return &desktopWallpaper{ActiveID: activeID, Presets: presets}, nil
}

func validateDesktopWallpaperPreset(raw desktopWallpaperPreset) (desktopWallpaperPreset, error) {
	id := strings.TrimSpace(raw.ID)
	if id == "" {
		return desktopWallpaperPreset{}, errors.New("wallpaper preset id is required")
	}
	name := trimMax(raw.Name, 80)
	if name == "" {
		return desktopWallpaperPreset{}, errors.New("wallpaper preset name is required")
	}
	assetID := strings.TrimSpace(filepath.ToSlash(raw.AssetID))
	if !isSafeAssetID(assetID) || !strings.HasPrefix(assetID, wallpaperAssetsDir+"/") {
		return desktopWallpaperPreset{}, errors.New("valid wallpaper asset id is required")
	}
	view, err := validateDesktopWallpaperView(raw.View)
	if err != nil {
		return desktopWallpaperPreset{}, err
	}
	return desktopWallpaperPreset{ID: id, Name: name, AssetID: assetID, View: view}, nil
}

func validateDesktopWallpaperView(raw desktopWallpaperView) (desktopWallpaperView, error) {
	if raw.X < 0 || raw.X > 100 {
		return desktopWallpaperView{}, errors.New("wallpaper view x must be between 0 and 100")
	}
	if raw.Y < 0 || raw.Y > 100 {
		return desktopWallpaperView{}, errors.New("wallpaper view y must be between 0 and 100")
	}
	if raw.Scale < 1 || raw.Scale > 4 {
		return desktopWallpaperView{}, errors.New("wallpaper view scale must be between 1 and 4")
	}
	return desktopWallpaperView{X: roundFloat(raw.X, 2), Y: roundFloat(raw.Y, 2), Scale: roundFloat(raw.Scale, 2)}, nil
}

func validateDesktopIcon(raw *desktopIcon) (*desktopIcon, error) {
	if raw == nil {
		return nil, nil
	}
	kind := strings.TrimSpace(raw.Kind)
	if kind == "" {
		kind = "color"
	}
	switch kind {
	case "color":
		color := strings.ToUpper(strings.TrimSpace(raw.Color))
		if !isSupportedIconColor(color) {
			return nil, fmt.Errorf("unsupported icon color: %s", raw.Color)
		}
		return &desktopIcon{Kind: "color", Color: color}, nil
	case "image":
		assetID := strings.TrimSpace(filepath.ToSlash(raw.AssetID))
		if !isSafeAssetID(assetID) || !strings.HasPrefix(assetID, iconAssetsDir+"/") {
			return nil, errors.New("valid icon asset id is required")
		}
		return &desktopIcon{Kind: "image", AssetID: assetID}, nil
	default:
		return nil, fmt.Errorf("unsupported icon kind: %s", kind)
	}
}

func normalizeDesktopEntryKind(kind string) string {
	switch strings.TrimSpace(kind) {
	case "item":
		return "item"
	case "container":
		return "container"
	default:
		return ""
	}
}

func normalizeGridLayout(raw folderGridLayout) folderGridLayout {
	x := raw.X
	y := raw.Y
	if x < 0 {
		x = 0
	}
	if y < 0 {
		y = 0
	}
	if x > maxLayoutCoord {
		x = maxLayoutCoord
	}
	if y > maxLayoutCoord {
		y = maxLayoutCoord
	}
	return folderGridLayout{X: x, Y: y}
}

func validateGridLayout(raw folderGridLayout) (folderGridLayout, error) {
	if raw.X < 0 || raw.X > maxLayoutCoord {
		return folderGridLayout{}, fmt.Errorf("layout x must be between 0 and %d", maxLayoutCoord)
	}
	if raw.Y < 0 || raw.Y > maxLayoutCoord {
		return folderGridLayout{}, fmt.Errorf("layout y must be between 0 and %d", maxLayoutCoord)
	}
	return raw, nil
}

func layoutPtr(layout folderGridLayout) *folderGridLayout {
	copy := layout
	return &copy
}

func hasGroup(groups []collectionGroup, id string) bool {
	for _, group := range groups {
		if group.ID == id {
			return true
		}
	}
	return false
}

func normalizeGroupID(raw string, groups []collectionGroup) (string, error) {
	id := safeID(raw, 32)
	if id == "" || !hasGroup(groups, id) {
		return "", errors.New("valid group id is required")
	}
	return id, nil
}

func nextPageOrder(doc collectionsDoc, groupID string) int64 {
	maxOrder := int64(-1)
	for _, item := range doc.Items {
		if item.GroupID == groupID && item.PageOrder > maxOrder {
			maxOrder = item.PageOrder
		}
	}
	for _, container := range doc.Containers {
		if container.GroupID == groupID && container.PageOrder > maxOrder {
			maxOrder = container.PageOrder
		}
	}
	return maxOrder + 1
}

func renumberPageOrder(doc *collectionsDoc, groupID string) {
	type entryRef struct {
		kind  string
		index int
		order int64
	}
	entries := []entryRef{}
	for i, item := range doc.Items {
		if item.GroupID == groupID && item.ContainerID == "" {
			entries = append(entries, entryRef{kind: "item", index: i, order: item.PageOrder})
		}
	}
	for i, container := range doc.Containers {
		if container.GroupID == groupID {
			entries = append(entries, entryRef{kind: "container", index: i, order: container.PageOrder})
		}
	}
	sort.SliceStable(entries, func(i, j int) bool {
		return entries[i].order < entries[j].order
	})
	for order, entry := range entries {
		if entry.kind == "item" {
			doc.Items[entry.index].PageOrder = int64(order)
		} else {
			doc.Containers[entry.index].PageOrder = int64(order)
		}
	}
}

func uniqueCollectionItemID(items []collectionItem, seed int64) string {
	for offset := int64(0); ; offset++ {
		id := fmt.Sprintf("%d-copy-%d", seed, offset)
		if !hasCollectionItem(items, id) {
			return id
		}
	}
}

func hasCollectionItem(items []collectionItem, id string) bool {
	for _, item := range items {
		if item.ID == id {
			return true
		}
	}
	return false
}

func hasContainer(containers []desktopContainer, id string) bool {
	for _, container := range containers {
		if container.ID == id {
			return true
		}
	}
	return false
}

func findContainer(containers []desktopContainer, id string) (desktopContainer, bool) {
	for _, container := range containers {
		if container.ID == id {
			return container, true
		}
	}
	return desktopContainer{}, false
}

func uniqueContainerID(containers []desktopContainer, seed int64) string {
	for offset := int64(0); ; offset++ {
		id := fmt.Sprintf("container-%d", seed+offset)
		if !hasContainer(containers, id) {
			return id
		}
	}
}

func nextContainerName(containers []desktopContainer) string {
	existing := make(map[string]bool, len(containers))
	for _, container := range containers {
		existing[strings.TrimSpace(container.Name)] = true
	}
	for index := 1; ; index++ {
		name := fmt.Sprintf("新建收纳夹（%d）", index)
		if !existing[name] {
			return name
		}
	}
}
