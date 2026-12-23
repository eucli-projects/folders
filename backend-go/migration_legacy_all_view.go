package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
)

type allViewItemReference struct {
	GroupID         string            `json:"groupId"`
	CategoryID      string            `json:"categoryId"`
	ItemID          string            `json:"itemId"`
	PageOrder       int64             `json:"pageOrder"`
	ContainerID     string            `json:"containerId,omitempty"`
	Layout          *folderGridLayout `json:"layout,omitempty"`
	ContainerLayout *folderGridLayout `json:"containerLayout,omitempty"`
}

type allCategoryView struct {
	Groups     []collectionGroup      `json:"groups"`
	Items      []allViewItemReference `json:"items"`
	Containers []desktopContainer     `json:"containers"`
	Desktop    desktopState           `json:"desktop"`
}

type allCategoryViewInput struct {
	Groups     *[]collectionGroup      `json:"groups"`
	Items      *[]allViewItemReference `json:"items"`
	Containers *[]desktopContainer     `json:"containers"`
	Desktop    *desktopStateInput      `json:"desktop"`
}

type legacyCollectionsDocV11 struct {
	SchemaVersion    int                 `json:"schemaVersion"`
	DataVersion      int                 `json:"dataVersion"`
	ActiveCategoryID string              `json:"activeCategoryId"`
	CategoryOrder    []string            `json:"categoryOrder"`
	Categories       []categoryWorkspace `json:"categories"`
	AllView          allCategoryView     `json:"allView"`
	UIState          foldersUIState      `json:"uiState"`
	UpdatedAt        string              `json:"updatedAt"`
}

type legacyCollectionsDocV11Input struct {
	SchemaVersion    *int                      `json:"schemaVersion"`
	DataVersion      *int                      `json:"dataVersion"`
	ActiveCategoryID *string                   `json:"activeCategoryId"`
	CategoryOrder    *[]string                 `json:"categoryOrder"`
	Categories       *[]categoryWorkspaceInput `json:"categories"`
	AllView          *allCategoryViewInput     `json:"allView"`
	UIState          *foldersUIStateInput      `json:"uiState"`
	UpdatedAt        *string                   `json:"updatedAt"`
}

func defaultLegacyAllGroups() []collectionGroup {
	return []collectionGroup{{ID: defaultGroupID, Name: "全部"}}
}

func defaultLegacyAllCategoryView() allCategoryView {
	return allCategoryView{
		Groups:     defaultLegacyAllGroups(),
		Items:      []allViewItemReference{},
		Containers: []desktopContainer{},
		Desktop:    desktopState{IconLayout: defaultDesktopIconLayout()},
	}
}

func legacyConcreteCategoryOrder() []string {
	return []string{"folder", "url", "file"}
}

func legacyConcreteCategoriesFromOrder(order []string) []string {
	out := make([]string, 0, 3)
	for _, id := range order {
		if normalizeTargetKind(id) != "" {
			out = append(out, id)
		}
	}
	return out
}

func normalizeLegacyConcreteCategoryOrder(rawOrder []string) ([]string, error) {
	if len(rawOrder) != 3 {
		return nil, errors.New("categoryOrder must include folder, url, and file exactly once")
	}
	order := make([]string, 0, len(rawOrder))
	seen := map[string]bool{}
	for _, raw := range rawOrder {
		categoryID := normalizeTargetKind(raw)
		if categoryID == "" {
			return nil, fmt.Errorf("invalid categoryOrder category: %s", strings.TrimSpace(raw))
		}
		if seen[categoryID] {
			return nil, fmt.Errorf("duplicate categoryOrder category: %s", categoryID)
		}
		seen[categoryID] = true
		order = append(order, categoryID)
	}
	for _, required := range legacyConcreteCategoryOrder() {
		if !seen[required] {
			return nil, fmt.Errorf("categoryOrder category is required: %s", required)
		}
	}
	return order, nil
}

func legacySourceItemByAllViewRef(categories []categoryWorkspace) map[string]collectionItem {
	items := map[string]collectionItem{}
	for _, workspace := range categories {
		for _, item := range workspace.Items {
			items[legacyAllViewRefKey(workspace.ID, item.ID)] = item
		}
	}
	return items
}

func legacyAllViewRefKey(categoryID string, itemID string) string {
	return normalizeTargetKind(categoryID) + ":" + strings.TrimSpace(itemID)
}

func legacyAllViewItemID(ref allViewItemReference) string {
	sum := sha256.Sum256([]byte(ref.GroupID + ":" + legacyAllViewRefKey(ref.CategoryID, ref.ItemID)))
	return fmt.Sprintf("all-%x", sum[:12])
}

func decodeVersionedLegacyDoc(payload []byte, version int) (legacyCollectionsDocV11, error) {
	if len(bytes.TrimSpace(payload)) == 0 {
		return legacyCollectionsDocV11{}, errors.New("collections data file is empty")
	}
	var input legacyCollectionsDocV11Input
	if err := json.Unmarshal(payload, &input); err != nil {
		return legacyCollectionsDocV11{}, fmt.Errorf("parse collections data failed: %w", err)
	}
	if err := validateLegacyDocEnvelope(input, version); err != nil {
		return legacyCollectionsDocV11{}, err
	}
	categories, err := decodeLegacyCategories(*input.Categories)
	if err != nil {
		return legacyCollectionsDocV11{}, err
	}
	allView, err := decodeAllCategoryView(*input.AllView, version)
	if err != nil {
		return legacyCollectionsDocV11{}, err
	}
	uiState, err := decodeUIState(*input.UIState)
	if err != nil {
		return legacyCollectionsDocV11{}, err
	}
	updatedAt := ""
	if input.UpdatedAt != nil {
		updatedAt = *input.UpdatedAt
	}
	doc := legacyCollectionsDocV11{
		SchemaVersion:    *input.SchemaVersion,
		DataVersion:      *input.DataVersion,
		ActiveCategoryID: *input.ActiveCategoryID,
		CategoryOrder:    *input.CategoryOrder,
		Categories:       categories,
		AllView:          allView,
		UIState:          uiState,
		UpdatedAt:        updatedAt,
	}
	categoryOrder, err := normalizeCategoryOrder(doc.CategoryOrder)
	if err != nil {
		return legacyCollectionsDocV11{}, err
	}
	return normalizeLegacyCollectionsDocWithOrder(doc, categoryOrder, version)
}

func validateLegacyDocEnvelope(input legacyCollectionsDocV11Input, version int) error {
	if input.SchemaVersion == nil {
		return errors.New("collections data schemaVersion is required")
	}
	if *input.SchemaVersion != dataSchemaVersion {
		return fmt.Errorf("collections data schemaVersion %d is not supported; expected %d", *input.SchemaVersion, dataSchemaVersion)
	}
	if input.DataVersion == nil {
		return errors.New("collections data dataVersion is required")
	}
	if *input.DataVersion != version {
		return fmt.Errorf("collections dataVersion %d is not supported; expected %d after migrations", *input.DataVersion, version)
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
	if input.AllView == nil {
		return errors.New("collections data allView is required")
	}
	if input.UIState == nil {
		return errors.New("collections data uiState is required")
	}
	return nil
}

func decodeLegacyCategories(raw []categoryWorkspaceInput) ([]categoryWorkspace, error) {
	categories := make([]categoryWorkspace, 0, len(raw))
	for index, item := range raw {
		workspace, err := decodeCategoryWorkspace(item)
		if err != nil {
			return nil, fmt.Errorf("categories[%d]: %w", index, err)
		}
		categories = append(categories, workspace)
	}
	return categories, nil
}

func decodeAllCategoryView(input allCategoryViewInput, version int) (allCategoryView, error) {
	if input.Items == nil {
		return allCategoryView{}, errors.New("collections data allView.items is required")
	}
	if input.Desktop == nil {
		return allCategoryView{}, errors.New("collections data allView.desktop is required")
	}
	if input.Desktop.IconLayout == nil {
		return allCategoryView{}, errors.New("collections data allView.desktop.iconLayout is required")
	}
	iconLayout, err := decodeDesktopIconLayout(*input.Desktop.IconLayout)
	if err != nil {
		return allCategoryView{}, err
	}
	desktop, err := normalizeDesktopState(desktopState{Wallpaper: input.Desktop.Wallpaper, IconLayout: iconLayout})
	if err != nil {
		return allCategoryView{}, err
	}
	items := *input.Items
	var groups []collectionGroup
	if version < 10 {
		groups = defaultLegacyAllGroups()
		for i := range items {
			items[i].GroupID = defaultGroupID
		}
	} else {
		if input.Groups == nil {
			return allCategoryView{}, errors.New("collections data allView.groups is required")
		}
		groups = *input.Groups
	}
	var containers []desktopContainer
	if version < 11 {
		containers = []desktopContainer{}
	} else {
		if input.Containers == nil {
			return allCategoryView{}, errors.New("collections data allView.containers is required")
		}
		containers = *input.Containers
	}
	return allCategoryView{Groups: groups, Items: items, Containers: containers, Desktop: desktop}, nil
}

func normalizeLegacyV5CollectionsDoc(doc legacyCollectionsDocV11) (legacyCollectionsDocV11, error) {
	return normalizeLegacyCollectionsDocWithOrder(doc, legacyConcreteCategoryOrder(), 5)
}

func normalizeLegacyCollectionsDocWithOrder(doc legacyCollectionsDocV11, categoryOrder []string, version int) (legacyCollectionsDocV11, error) {
	activeCategoryID := normalizeTargetKind(doc.ActiveCategoryID)
	if activeCategoryID == "" {
		return legacyCollectionsDocV11{}, errors.New("valid activeCategoryId is required")
	}
	categories, err := normalizeLegacyConcreteCategories(doc.Categories, categoryOrder)
	if err != nil {
		return legacyCollectionsDocV11{}, err
	}
	allView := defaultLegacyAllCategoryView()
	if version >= 8 {
		allView, err = normalizeAllCategoryView(doc.AllView, categories)
		if err != nil {
			return legacyCollectionsDocV11{}, err
		}
	}
	uiState := defaultLegacyUIState(categories, allView.Groups)
	if version >= 9 {
		uiState, err = normalizeUIStateWithWorkspaces(doc.UIState, append([]categoryWorkspace{{ID: "all", Groups: allView.Groups}}, categories...))
		if err != nil {
			return legacyCollectionsDocV11{}, err
		}
	}
	normalized := legacyCollectionsDocV11{
		SchemaVersion:    dataSchemaVersion,
		DataVersion:      version,
		ActiveCategoryID: activeCategoryID,
		Categories:       categories,
		AllView:          allView,
		UIState:          uiState,
		UpdatedAt:        firstNonEmpty(doc.UpdatedAt, nowText()),
	}
	if version >= 8 {
		normalized.CategoryOrder = categoryOrder
	} else if version >= 6 {
		normalized.CategoryOrder = legacyConcreteCategoriesFromOrder(categoryOrder)
	}
	return normalized, nil
}

func normalizeLegacyConcreteCategories(rawCategories []categoryWorkspace, categoryOrder []string) ([]categoryWorkspace, error) {
	if len(rawCategories) != 3 {
		return nil, errors.New("folder, url, and file collection categories are required")
	}
	categories := make([]categoryWorkspace, 0, len(rawCategories))
	seen := map[string]bool{}
	for i, raw := range rawCategories {
		if normalizeTargetKind(raw.ID) == "" {
			return nil, fmt.Errorf("categories[%d]: valid category id is required", i)
		}
		workspace, err := normalizeCategoryWorkspace(raw)
		if err != nil {
			return nil, fmt.Errorf("categories[%d]: %w", i, err)
		}
		if seen[workspace.ID] {
			return nil, fmt.Errorf("duplicate category id: %s", workspace.ID)
		}
		seen[workspace.ID] = true
		categories = append(categories, workspace)
	}
	for _, required := range legacyConcreteCategoryOrder() {
		if !seen[required] {
			return nil, fmt.Errorf("category is required: %s", required)
		}
	}
	position := map[string]int{}
	for index, categoryID := range legacyConcreteCategoriesFromOrder(categoryOrder) {
		position[categoryID] = index
	}
	sort.SliceStable(categories, func(i, j int) bool { return position[categories[i].ID] < position[categories[j].ID] })
	return categories, nil
}

func defaultLegacyUIState(categories []categoryWorkspace, allGroups []collectionGroup) foldersUIState {
	allWS := append([]categoryWorkspace{{ID: "all", Groups: allGroups}}, categories...)
	return defaultUIState(allWS)
}

func normalizeAllCategoryView(raw allCategoryView, categories []categoryWorkspace) (allCategoryView, error) {
	groups, err := normalizeGroups(raw.Groups)
	if err != nil {
		return allCategoryView{}, fmt.Errorf("allView: %w", err)
	}
	containers, containerGroupByID, err := normalizeAllViewContainers(raw.Containers, groups)
	if err != nil {
		return allCategoryView{}, err
	}
	itemByRef := legacySourceItemByAllViewRef(categories)
	items := make([]allViewItemReference, 0, len(raw.Items))
	seen := map[string]bool{}
	for index, item := range raw.Items {
		normalized, membership, err := normalizeAllViewRef(item, index, groups, containerGroupByID, itemByRef)
		if err != nil {
			return allCategoryView{}, err
		}
		if seen[membership] {
			return allCategoryView{}, fmt.Errorf("allView.items[%d]: duplicate source item: %s", index, legacyAllViewRefKey(normalized.CategoryID, normalized.ItemID))
		}
		items = append(items, normalized)
		seen[membership] = true
	}
	desktop, err := normalizeDesktopState(raw.Desktop)
	if err != nil {
		return allCategoryView{}, fmt.Errorf("allView.desktop: %w", err)
	}
	return allCategoryView{Groups: groups, Items: items, Containers: containers, Desktop: desktop}, nil
}

func normalizeAllViewContainers(raw []desktopContainer, groups []collectionGroup) ([]desktopContainer, map[string]string, error) {
	containers := make([]desktopContainer, 0, len(raw))
	groupByID := make(map[string]string, len(raw))
	for i, c := range raw {
		normalized, err := normalizeDesktopContainer(c, groups, false)
		if err != nil {
			return nil, nil, fmt.Errorf("allView.containers[%d]: %w", i, err)
		}
		if _, dup := groupByID[normalized.ID]; dup {
			return nil, nil, fmt.Errorf("allView.containers[%d]: duplicate container id: %s", i, normalized.ID)
		}
		containers = append(containers, normalized)
		groupByID[normalized.ID] = normalized.GroupID
	}
	return containers, groupByID, nil
}

func normalizeAllViewRef(item allViewItemReference, index int, groups []collectionGroup, containerGroupByID map[string]string, itemByRef map[string]collectionItem) (allViewItemReference, string, error) {
	categoryID := normalizeTargetKind(item.CategoryID)
	itemID := strings.TrimSpace(item.ItemID)
	key := legacyAllViewRefKey(categoryID, itemID)
	if categoryID == "" || itemID == "" {
		return allViewItemReference{}, "", fmt.Errorf("allView.items[%d]: categoryId and itemId are required", index)
	}
	group, err := normalizeGroupID(item.GroupID, groups)
	if err != nil {
		return allViewItemReference{}, "", fmt.Errorf("allView.items[%d]: %w", index, err)
	}
	if _, ok := itemByRef[key]; !ok {
		return allViewItemReference{}, "", fmt.Errorf("allView.items[%d]: source item not found: %s", index, key)
	}
	if item.PageOrder < 0 {
		return allViewItemReference{}, "", fmt.Errorf("allView.items[%d]: pageOrder must be non-negative", index)
	}
	containerID := strings.TrimSpace(item.ContainerID)
	if containerID != "" {
		cGroup, exists := containerGroupByID[containerID]
		if !exists {
			return allViewItemReference{}, "", fmt.Errorf("allView.items[%d]: container not found: %s", index, containerID)
		}
		if cGroup != group {
			return allViewItemReference{}, "", fmt.Errorf("allView.items[%d]: container group mismatch: %s", index, containerID)
		}
	}
	if containerID == "" && item.ContainerLayout != nil {
		return allViewItemReference{}, "", fmt.Errorf("allView.items[%d]: containerLayout requires containerId", index)
	}
	layout, err := validateOptionalGridLayout(item.Layout, index)
	if err != nil {
		return allViewItemReference{}, "", err
	}
	containerLayout, err := validateOptionalGridLayout(item.ContainerLayout, index)
	if err != nil {
		return allViewItemReference{}, "", err
	}
	ref := allViewItemReference{GroupID: group, CategoryID: categoryID, ItemID: itemID, PageOrder: item.PageOrder, ContainerID: containerID, Layout: layout, ContainerLayout: containerLayout}
	return ref, group + ":" + key, nil
}

func validateOptionalGridLayout(raw *folderGridLayout, index int) (*folderGridLayout, error) {
	if raw == nil {
		return nil, nil
	}
	normalized, err := validateGridLayout(*raw)
	if err != nil {
		return nil, fmt.Errorf("allView.items[%d]: %w", index, err)
	}
	return &normalized, nil
}
