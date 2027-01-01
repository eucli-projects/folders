package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

func (svc *service) ensureReady() error {
	if err := os.MkdirAll(svc.dataDir, 0o755); err != nil {
		return err
	}
	if err := ensureWritable(svc.dataDir); err != nil {
		return err
	}
	if err := svc.runMigrations(); err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(svc.dataDir, dataFile)); errors.Is(err, os.ErrNotExist) {
		return svc.writeCollections(defaultCollectionsDoc())
	} else if err != nil {
		return err
	}
	return nil
}

func (svc *service) writeMeta() error {
	return writeJSON(filepath.Join(svc.dataDir, metaFile), metaDoc{SchemaVersion: dataSchemaVersion, DataVersion: dataVersion, UpdatedAt: nowText()})
}

func (svc *service) readCollections() (collectionsDoc, error) {
	bytes, err := os.ReadFile(filepath.Join(svc.dataDir, dataFile))
	if err != nil {
		return collectionsDoc{}, err
	}
	return decodeCurrentCollectionsDoc(bytes)
}

func (svc *service) writeCollections(doc collectionsDoc) error {
	normalized, err := normalizeCollectionsDoc(doc)
	if err != nil {
		return err
	}
	doc = normalized
	doc.UpdatedAt = nowText()
	return writeJSON(filepath.Join(svc.dataDir, dataFile), doc)
}

func (svc *service) health() collectionsHealth {
	health := collectionsHealth{OK: true, DataDir: svc.dataDir, Time: nowText(), Data: collectionsDataHealth{OK: true}}
	doc, err := svc.readCollections()
	if err != nil {
		health.Data.OK = false
		health.Data.Error = err.Error()
		return health
	}
	health.Data.SchemaVersion = doc.SchemaVersion
	health.Data.DataVersion = doc.DataVersion
	return health
}

func (svc *service) readWorkspaceView(categoryID string) (categoryWorkspaceView, error) {
	doc, err := svc.readCollections()
	if err != nil {
		return categoryWorkspaceView{}, err
	}
	workspace, _, err := workspaceByID(doc, categoryID)
	if err != nil {
		return categoryWorkspaceView{}, err
	}
	return workspaceView(doc, workspace), nil
}

func (svc *service) saveUIState(raw foldersUIState) (foldersUIState, error) {
	doc, err := svc.readCollections()
	if err != nil {
		return foldersUIState{}, err
	}
	next, err := reconcileUIStateForSave(raw, doc.UIState, doc.Categories)
	if err != nil {
		return foldersUIState{}, err
	}
	doc.UIState = next
	doc.ActiveCategoryID = next.ActiveCategoryID
	if err := svc.writeCollections(doc); err != nil {
		return foldersUIState{}, err
	}
	return next, nil
}

func (svc *service) readDesktopWallpaperDeck() (desktopWallpaperDeck, error) {
	doc, err := svc.readCollections()
	if err != nil {
		return desktopWallpaperDeck{}, err
	}
	wallpapers := make(map[string]*desktopWallpaper, len(doc.Categories))
	for _, workspace := range doc.Categories {
		wallpapers[workspace.ID] = workspace.Desktop.Wallpaper
	}
	categories := make([]categoryDesktopWallpaper, 0, len(doc.CategoryOrder))
	for _, categoryID := range doc.CategoryOrder {
		categories = append(categories, categoryDesktopWallpaper{CategoryID: categoryID, Wallpaper: wallpapers[categoryID]})
	}
	return desktopWallpaperDeck{SchemaVersion: doc.SchemaVersion, DataVersion: doc.DataVersion, Categories: categories}, nil
}

func (svc *service) saveCategoryOrder(rawOrder []string) (categoryWorkspaceView, error) {
	return svc.saveCategoryOrderForView(rawOrder, "")
}

func (svc *service) saveCategoryOrderForView(rawOrder []string, requestedCategoryID string) (categoryWorkspaceView, error) {
	categoryOrder, err := normalizeCategoryOrder(rawOrder)
	if err != nil {
		return categoryWorkspaceView{}, err
	}
	doc, err := svc.readCollections()
	if err != nil {
		return categoryWorkspaceView{}, err
	}
	doc.CategoryOrder = categoryOrder
	if err := svc.writeCollections(doc); err != nil {
		return categoryWorkspaceView{}, err
	}
	viewCategoryID := normalizeCategoryID(requestedCategoryID)
	if viewCategoryID == "" {
		viewCategoryID = doc.UIState.ActiveCategoryID
	}
	return svc.readWorkspaceView(viewCategoryID)
}

func (svc *service) updateWorkspace(categoryID string, mutate func(workspace *categoryWorkspace) error) (categoryWorkspaceView, error) {
	doc, err := svc.readCollections()
	if err != nil {
		return categoryWorkspaceView{}, err
	}
	workspace, index, err := workspaceByID(doc, categoryID)
	if err != nil {
		return categoryWorkspaceView{}, err
	}
	if err := mutate(&workspace); err != nil {
		return categoryWorkspaceView{}, err
	}
	doc.Categories[index] = workspace
	doc.ActiveCategoryID = workspace.ID
	return svc.commitWorkspace(doc, workspace)
}

func (svc *service) commitWorkspace(doc collectionsDoc, workspace categoryWorkspace) (categoryWorkspaceView, error) {
	uiState, err := uiStateWithWorkspaceSelection(doc.UIState, workspace)
	if err != nil {
		return categoryWorkspaceView{}, err
	}
	doc.UIState = uiState
	if err := svc.writeCollections(doc); err != nil {
		return categoryWorkspaceView{}, err
	}
	return svc.readWorkspaceView(workspace.ID)
}

func workspaceView(doc collectionsDoc, workspace categoryWorkspace) categoryWorkspaceView {
	return categoryWorkspaceView{SchemaVersion: doc.SchemaVersion, DataVersion: doc.DataVersion, CategoryOrder: append([]string(nil), doc.CategoryOrder...), ID: workspace.ID, Groups: workspace.Groups, Items: workspace.Items, Containers: workspace.Containers, Desktop: workspace.Desktop, UIState: doc.UIState}
}

func workspaceByID(doc collectionsDoc, categoryID string) (categoryWorkspace, int, error) {
	categoryID = normalizeCategoryID(categoryID)
	for i, workspace := range doc.Categories {
		if workspace.ID == categoryID {
			return workspace, i, nil
		}
	}
	return categoryWorkspace{}, -1, fmt.Errorf("category not found: %s", categoryID)
}

func normalizeTargetKind(kind string) string {
	switch strings.TrimSpace(kind) {
	case "folder", "url", "file":
		return strings.TrimSpace(kind)
	default:
		return ""
	}
}

func normalizeCategoryID(categoryID string) string {
	if strings.TrimSpace(categoryID) == "all" {
		return "all"
	}
	return normalizeTargetKind(categoryID)
}

func isTargetKindAllowed(categoryID string, targetKind string) bool {
	kind := normalizeTargetKind(targetKind)
	if kind == "" {
		return false
	}
	cat := normalizeCategoryID(categoryID)
	return cat == "all" || cat == kind
}

func categoryOrder(categoryID string) int {
	switch categoryID {
	case "all":
		return 0
	case "folder":
		return 1
	case "url":
		return 2
	case "file":
		return 3
	default:
		return 99
	}
}

func defaultCategoryOrder() []string {
	return []string{"all", "folder", "url", "file"}
}

func normalizeCategoryOrder(rawOrder []string) ([]string, error) {
	if len(rawOrder) != 4 {
		return nil, errors.New("categoryOrder must include all, folder, url, and file exactly once")
	}
	order := make([]string, 0, len(rawOrder))
	seen := map[string]bool{}
	for _, raw := range rawOrder {
		categoryID := normalizeCategoryID(raw)
		if categoryID == "" {
			return nil, fmt.Errorf("invalid categoryOrder category: %s", strings.TrimSpace(raw))
		}
		if seen[categoryID] {
			return nil, fmt.Errorf("duplicate categoryOrder category: %s", categoryID)
		}
		seen[categoryID] = true
		order = append(order, categoryID)
	}
	for _, required := range defaultCategoryOrder() {
		if !seen[required] {
			return nil, fmt.Errorf("categoryOrder category is required: %s", required)
		}
	}
	return order, nil
}

func reconcileUIStateForSave(raw foldersUIState, current foldersUIState, categories []categoryWorkspace) (foldersUIState, error) {
	activeCategoryID := normalizeCategoryID(raw.ActiveCategoryID)
	if activeCategoryID == "" {
		return foldersUIState{}, fmt.Errorf("uiState activeCategoryId is invalid: %s", strings.TrimSpace(raw.ActiveCategoryID))
	}
	for categoryID := range raw.GroupIDByCategory {
		if normalizeCategoryID(categoryID) == "" {
			return foldersUIState{}, fmt.Errorf("uiState group category is invalid: %s", strings.TrimSpace(categoryID))
		}
	}
	workspaceByCategory := make(map[string]categoryWorkspace, len(categories))
	for _, workspace := range categories {
		workspaceByCategory[workspace.ID] = workspace
	}
	groupIDByCategory := make(map[string]string, len(defaultCategoryOrder()))
	for _, categoryID := range defaultCategoryOrder() {
		groupIDByCategory[categoryID] = resolveSavedCategoryGroupID(
			categoryID,
			raw.GroupIDByCategory,
			current.GroupIDByCategory,
			workspaceByCategory[categoryID],
		)
	}
	rawOrigin := strings.TrimSpace(raw.KeyboardNavOrigin)
	if rawOrigin == "" {
		rawOrigin = current.KeyboardNavOrigin
	}
	keyboardNavOrigin, err := normalizeKeyboardNavOrigin(rawOrigin)
	if err != nil {
		return foldersUIState{}, err
	}
	rawTargetKindOrder := raw.TargetKindOrder
	if len(rawTargetKindOrder) == 0 {
		rawTargetKindOrder = current.TargetKindOrder
	}
	targetKindOrder, err := normalizeTargetKindOrder(rawTargetKindOrder)
	if err != nil {
		return foldersUIState{}, err
	}
	return foldersUIState{
		ActiveCategoryID:  activeCategoryID,
		GroupIDByCategory: groupIDByCategory,
		KeyboardNavOrigin: keyboardNavOrigin,
		TargetKindOrder:   targetKindOrder,
	}, nil
}

func resolveSavedCategoryGroupID(categoryID string, requested map[string]string, current map[string]string, workspace categoryWorkspace) string {
	if len(workspace.Groups) == 0 {
		return ""
	}
	if candidate := safeID(requested[categoryID], 32); candidate != "" && hasGroup(workspace.Groups, candidate) {
		return candidate
	}
	if candidate := safeID(current[categoryID], 32); candidate != "" && hasGroup(workspace.Groups, candidate) {
		return candidate
	}
	return workspace.Groups[0].ID
}

func normalizeUIStateWithWorkspaces(raw foldersUIState, categories []categoryWorkspace) (foldersUIState, error) {
	activeCategoryID := normalizeCategoryID(raw.ActiveCategoryID)
	if activeCategoryID == "" {
		return foldersUIState{}, fmt.Errorf("uiState activeCategoryId is invalid: %s", strings.TrimSpace(raw.ActiveCategoryID))
	}
	if raw.GroupIDByCategory == nil {
		return foldersUIState{}, errors.New("uiState groupIdByCategory is required")
	}
	workspaceByCategory := make(map[string]categoryWorkspace, len(categories))
	for _, workspace := range categories {
		workspaceByCategory[workspace.ID] = workspace
	}
	groupIDByCategory := map[string]string{}
	for categoryID, rawGroupID := range raw.GroupIDByCategory {
		normalizedCategoryID := normalizeCategoryID(categoryID)
		if normalizedCategoryID == "" {
			return foldersUIState{}, fmt.Errorf("uiState group category is invalid: %s", strings.TrimSpace(categoryID))
		}
		groupID := safeID(rawGroupID, 32)
		if groupID == "" && !viewHasNoGroups(normalizedCategoryID, workspaceByCategory) {
			return foldersUIState{}, fmt.Errorf("uiState group id is required for category: %s", normalizedCategoryID)
		}
		if groupID != "" && !viewGroupExists(normalizedCategoryID, groupID, workspaceByCategory) {
			return foldersUIState{}, fmt.Errorf("uiState group not found: %s:%s", normalizedCategoryID, groupID)
		}
		groupIDByCategory[normalizedCategoryID] = groupID
	}
	for _, categoryID := range defaultCategoryOrder() {
		if _, ok := groupIDByCategory[categoryID]; !ok {
			return foldersUIState{}, fmt.Errorf("uiState group is required for category: %s", categoryID)
		}
	}
	keyboardNavOrigin, err := normalizeKeyboardNavOrigin(raw.KeyboardNavOrigin)
	if err != nil {
		return foldersUIState{}, err
	}
	targetKindOrder, err := normalizeTargetKindOrder(raw.TargetKindOrder)
	if err != nil {
		return foldersUIState{}, err
	}
	return foldersUIState{
		ActiveCategoryID:  activeCategoryID,
		GroupIDByCategory: groupIDByCategory,
		KeyboardNavOrigin: keyboardNavOrigin,
		TargetKindOrder:   targetKindOrder,
	}, nil
}

func normalizeTargetKindOrder(raw []string) ([]string, error) {
	if len(raw) == 0 {
		return defaultTargetKindOrder(), nil
	}
	defaults := defaultTargetKindOrder()
	if len(raw) != len(defaults) {
		return nil, fmt.Errorf("uiState targetKindOrder length is invalid: %v", raw)
	}
	seen := make(map[string]bool, len(defaults))
	normalized := make([]string, 0, len(defaults))
	for _, entry := range raw {
		kind := strings.ToLower(strings.TrimSpace(entry))
		if kind != "url" && kind != "folder" && kind != "file" {
			return nil, fmt.Errorf("uiState targetKindOrder contains invalid kind: %s", strings.TrimSpace(entry))
		}
		if seen[kind] {
			return nil, fmt.Errorf("uiState targetKindOrder contains duplicate kind: %s", kind)
		}
		seen[kind] = true
		normalized = append(normalized, kind)
	}
	return normalized, nil
}

func normalizeKeyboardNavOrigin(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "top-left":
		return defaultKeyboardNavOrigin, nil
	case "top-right":
		return "top-right", nil
	case "bottom-left":
		return "bottom-left", nil
	case "bottom-right":
		return "bottom-right", nil
	default:
		return "", fmt.Errorf("uiState keyboardNavOrigin is invalid: %s", strings.TrimSpace(raw))
	}
}

func viewHasNoGroups(categoryID string, workspaceByCategory map[string]categoryWorkspace) bool {
	workspace, ok := workspaceByCategory[categoryID]
	return ok && len(workspace.Groups) == 0
}

func uiStateWithWorkspaceSelection(raw foldersUIState, workspace categoryWorkspace) (foldersUIState, error) {
	next := foldersUIState{
		ActiveCategoryID:  raw.ActiveCategoryID,
		GroupIDByCategory: map[string]string{},
		KeyboardNavOrigin: raw.KeyboardNavOrigin,
		TargetKindOrder:   append([]string(nil), raw.TargetKindOrder...),
	}
	for categoryID, groupID := range raw.GroupIDByCategory {
		next.GroupIDByCategory[categoryID] = groupID
	}
	currentGroupID := next.GroupIDByCategory[workspace.ID]
	if currentGroupID != "" && hasGroup(workspace.Groups, currentGroupID) {
		return next, nil
	}
	if len(workspace.Groups) > 0 {
		next.GroupIDByCategory[workspace.ID] = workspace.Groups[0].ID
	} else {
		next.GroupIDByCategory[workspace.ID] = ""
	}
	return next, nil
}

func viewGroupExists(categoryID string, groupID string, workspaceByCategory map[string]categoryWorkspace) bool {
	workspace, ok := workspaceByCategory[categoryID]
	if !ok {
		return false
	}
	return hasGroup(workspace.Groups, groupID)
}

func orderedGroupsByID(groups []collectionGroup, rawOrder []string) ([]collectionGroup, error) {
	if len(rawOrder) != len(groups) {
		return nil, errors.New("groupOrder must include every group exactly once")
	}
	groupByID := map[string]collectionGroup{}
	for _, group := range groups {
		groupByID[group.ID] = group
	}
	ordered := make([]collectionGroup, 0, len(groups))
	seen := map[string]bool{}
	for _, raw := range rawOrder {
		id := safeID(raw, 32)
		if id == "" {
			return nil, errors.New("groupOrder group id is required")
		}
		if seen[id] {
			return nil, fmt.Errorf("duplicate groupOrder group: %s", id)
		}
		group, ok := groupByID[id]
		if !ok {
			return nil, fmt.Errorf("groupOrder group not found: %s", id)
		}
		seen[id] = true
		ordered = append(ordered, group)
	}
	for _, group := range groups {
		if !seen[group.ID] {
			return nil, fmt.Errorf("groupOrder group is required: %s", group.ID)
		}
	}
	return ordered, nil
}

func orderedCategoryWorkspaces(doc collectionsDoc) []categoryWorkspace {
	position := map[string]int{}
	for index, categoryID := range doc.CategoryOrder {
		position[categoryID] = index
	}
	workspaces := append([]categoryWorkspace(nil), doc.Categories...)
	sort.SliceStable(workspaces, func(i, j int) bool {
		left, leftOK := position[workspaces[i].ID]
		right, rightOK := position[workspaces[j].ID]
		if leftOK && rightOK {
			return left < right
		}
		return categoryOrder(workspaces[i].ID) < categoryOrder(workspaces[j].ID)
	})
	return workspaces
}

func (svc *service) removeItem(categoryID string, id string) (categoryWorkspaceView, error) {
	removedURL := false
	resolvedID := strings.TrimSpace(id)
	view, err := svc.updateWorkspace(categoryID, func(workspace *categoryWorkspace) error {
		if resolvedID == "" {
			return errors.New("item id is required")
		}
		next := workspace.Items[:0]
		removed := false
		for _, item := range workspace.Items {
			if item.ID == resolvedID {
				removed = true
				removedURL = item.Target.Kind == "url"
				continue
			}
			next = append(next, item)
		}
		if !removed {
			return fmt.Errorf("item not found: %s", resolvedID)
		}
		workspace.Items = next
		return nil
	})
	if err == nil && removedURL {
		svc.forgetMetadata(view.ID, resolvedID)
	}
	return view, err
}

func (svc *service) moveItemToGroup(payload itemGroupTransferPayload) (categoryWorkspaceView, error) {
	return svc.updateWorkspace(payload.CategoryID, func(workspace *categoryWorkspace) error {
		id := strings.TrimSpace(payload.ID)
		if id == "" {
			return errors.New("item id is required")
		}
		targetGroupID, err := normalizeGroupID(payload.GroupID, workspace.Groups)
		if err != nil {
			return err
		}
		doc := workspaceDoc(*workspace)
		for i := range workspace.Items {
			if workspace.Items[i].ID != id {
				continue
			}
			if workspace.Items[i].GroupID == targetGroupID {
				return nil
			}
			now := time.Now().UnixMilli()
			nowString := nowText()
			workspace.Items[i].GroupID = targetGroupID
			workspace.Items[i].PageOrder = nextPageOrder(doc, targetGroupID)
			workspace.Items[i].ContainerID = ""
			workspace.Items[i].ContainerLayout = nil
			workspace.Items[i].Layout = nil
			workspace.Items[i].UpdatedAtMS = now
			workspace.Items[i].UpdatedAt = nowString
			return nil
		}
		return fmt.Errorf("item not found: %s", id)
	})
}

func (svc *service) copyItemToGroup(payload itemGroupTransferPayload) (categoryWorkspaceView, error) {
	return svc.updateWorkspace(payload.CategoryID, func(workspace *categoryWorkspace) error {
		id := strings.TrimSpace(payload.ID)
		if id == "" {
			return errors.New("item id is required")
		}
		targetGroupID, err := normalizeGroupID(payload.GroupID, workspace.Groups)
		if err != nil {
			return err
		}
		doc := workspaceDoc(*workspace)
		for _, item := range workspace.Items {
			if item.ID != id {
				continue
			}
			if item.GroupID == targetGroupID {
				return errors.New("target group must be different")
			}
			now := time.Now().UnixMilli()
			nowString := nowText()
			copy := cloneCollectionItemForGroup(item, workspace.Items, targetGroupID, "", nil, nextPageOrder(doc, targetGroupID), now, nowString)
			workspace.Items = append(workspace.Items, copy)
			return nil
		}
		return fmt.Errorf("item not found: %s", id)
	})
}

func workspaceDoc(workspace categoryWorkspace) collectionsDoc {
	return collectionsDoc{Groups: workspace.Groups, Items: workspace.Items, Containers: workspace.Containers, Desktop: workspace.Desktop}
}

func applyWorkspaceDoc(workspace *categoryWorkspace, doc collectionsDoc) {
	workspace.Groups = doc.Groups
	workspace.Items = doc.Items
	workspace.Containers = doc.Containers
	workspace.Desktop = doc.Desktop
}

func normalizeWorkspaceItem(payload collectionItem, workspace categoryWorkspace, allowNewID bool) (collectionItem, error) {
	item, err := normalizeCollectionItem(payload, workspace.Groups, allowNewID)
	if err != nil {
		return collectionItem{}, err
	}
	if !isTargetKindAllowed(workspace.ID, item.Target.Kind) {
		return collectionItem{}, fmt.Errorf("item target kind must match category %s", workspace.ID)
	}
	return item, nil
}

func (svc *service) saveCollectionDesktopLayouts(payload categoryDesktopLayoutSavePayload) (categoryWorkspaceView, error) {
	if len(payload.Items) == 0 {
		return svc.readWorkspaceView(payload.CategoryID)
	}
	return svc.updateWorkspace(payload.CategoryID, func(workspace *categoryWorkspace) error {
		doc := workspaceDoc(*workspace)
		view, err := applyDesktopLayouts(doc, desktopLayoutSavePayload{GroupID: payload.GroupID, Items: payload.Items})
		if err != nil {
			return err
		}
		applyWorkspaceDoc(workspace, view)
		return nil
	})
}

func applyDesktopLayouts(doc collectionsDoc, payload desktopLayoutSavePayload) (collectionsDoc, error) {
	if len(payload.Items) == 0 {
		return doc, nil
	}
	groupID, err := normalizeGroupID(payload.GroupID, doc.Groups)
	if err != nil {
		return collectionsDoc{}, err
	}
	type layoutUpdate struct {
		kind   string
		id     string
		layout folderGridLayout
	}
	updates := make([]layoutUpdate, 0, len(payload.Items))
	for _, patch := range payload.Items {
		kind := normalizeDesktopEntryKind(patch.Kind)
		id := strings.TrimSpace(patch.ID)
		if kind == "" || id == "" {
			return collectionsDoc{}, errors.New("desktop layout kind and id are required")
		}
		updates = append(updates, layoutUpdate{kind: kind, id: id, layout: normalizeGridLayout(patch.Layout)})
	}
	found := make(map[string]bool, len(updates))
	now := time.Now().UnixMilli()
	nowString := nowText()
	for _, update := range updates {
		key := update.kind + ":" + update.id
		switch update.kind {
		case "item":
			for i := range doc.Items {
				if doc.Items[i].ID != update.id || doc.Items[i].GroupID != groupID || doc.Items[i].ContainerID != "" {
					continue
				}
				layoutCopy := update.layout
				doc.Items[i].Layout = &layoutCopy
				doc.Items[i].UpdatedAtMS = now
				doc.Items[i].UpdatedAt = nowString
				found[key] = true
				break
			}
		case "container":
			for i := range doc.Containers {
				if doc.Containers[i].ID != update.id || doc.Containers[i].GroupID != groupID {
					continue
				}
				layoutCopy := update.layout
				doc.Containers[i].Layout = &layoutCopy
				doc.Containers[i].UpdatedAtMS = now
				doc.Containers[i].UpdatedAt = nowString
				found[key] = true
				break
			}
		}
	}
	for _, update := range updates {
		key := update.kind + ":" + update.id
		if !found[key] {
			return collectionsDoc{}, fmt.Errorf("desktop entry not found: %s", key)
		}
	}
	renumberPageOrder(&doc, groupID)
	return doc, nil
}

func (svc *service) saveCollectionItemIcon(categoryID string, id string, icon *desktopIcon) (categoryWorkspaceView, error) {
	return svc.updateWorkspace(categoryID, func(workspace *categoryWorkspace) error {
		id = strings.TrimSpace(id)
		if id == "" {
			return errors.New("item id is required")
		}
		normalizedIcon, err := validateDesktopIcon(icon)
		if err != nil {
			return err
		}
		now := time.Now().UnixMilli()
		nowString := nowText()
		for i := range workspace.Items {
			if workspace.Items[i].ID != id {
				continue
			}
			workspace.Items[i].Icon = normalizedIcon
			if workspace.Items[i].Target.Kind == "url" {
				workspace.Items[i].WebIconSource = webManual
			}
			workspace.Items[i].UpdatedAtMS = now
			workspace.Items[i].UpdatedAt = nowString
			return nil
		}
		return fmt.Errorf("item not found: %s", id)
	})
}

func (svc *service) saveDesktopWallpaper(categoryID string, wallpaper *desktopWallpaper) (categoryWorkspaceView, error) {
	return svc.saveCollectionDesktopWallpaper(categoryID, wallpaper)
}

func (svc *service) saveCollectionDesktopWallpaper(categoryID string, wallpaper *desktopWallpaper) (categoryWorkspaceView, error) {
	return svc.updateWorkspace(categoryID, func(workspace *categoryWorkspace) error {
		normalized, err := validateDesktopWallpaper(wallpaper)
		if err != nil {
			return err
		}
		workspace.Desktop.Wallpaper = normalized
		return nil
	})
}

func (svc *service) saveCollectionDesktopIconLayout(categoryID string, iconLayout desktopIconLayout) (categoryWorkspaceView, error) {
	return svc.updateWorkspace(categoryID, func(workspace *categoryWorkspace) error {
		normalized, err := normalizeDesktopIconLayout(iconLayout)
		if err != nil {
			return err
		}
		workspace.Desktop.IconLayout = normalized
		return nil
	})
}

func (svc *service) addCollectionGroup(categoryID string, payload collectionGroup) (categoryWorkspaceView, error) {
	return svc.updateWorkspace(categoryID, func(workspace *categoryWorkspace) error {
		group, err := normalizeGroup(payload, true)
		if err != nil {
			return err
		}
		if hasGroup(workspace.Groups, group.ID) {
			return fmt.Errorf("group already exists: %s", group.ID)
		}
		workspace.Groups = append(workspace.Groups, group)
		return nil
	})
}

func (svc *service) updateCollectionGroup(categoryID string, payload collectionGroup) (categoryWorkspaceView, error) {
	return svc.updateWorkspace(categoryID, func(workspace *categoryWorkspace) error {
		group, err := normalizeGroup(payload, false)
		if err != nil {
			return err
		}
		for i := range workspace.Groups {
			if workspace.Groups[i].ID == group.ID {
				workspace.Groups[i].Name = group.Name
				return nil
			}
		}
		return fmt.Errorf("group not found: %s", group.ID)
	})
}

func (svc *service) saveCollectionGroupOrder(categoryID string, rawOrder []string) (categoryWorkspaceView, error) {
	return svc.updateWorkspace(categoryID, func(workspace *categoryWorkspace) error {
		ordered, err := orderedGroupsByID(workspace.Groups, rawOrder)
		if err != nil {
			return err
		}
		workspace.Groups = ordered
		return nil
	})
}

func (svc *service) removeCollectionGroup(categoryID string, id string) (categoryWorkspaceView, error) {
	return svc.updateWorkspace(categoryID, func(workspace *categoryWorkspace) error {
		return removeGroupFromWorkspace(workspace, id)
	})
}

func removeGroupFromWorkspace(workspace *categoryWorkspace, rawID string) error {
	id := safeID(rawID, 32)
	if id == "" {
		return errors.New("group id is required")
	}
	nextGroups := make([]collectionGroup, 0, len(workspace.Groups))
	removed := false
	for _, group := range workspace.Groups {
		if group.ID == id {
			removed = true
			continue
		}
		nextGroups = append(nextGroups, group)
	}
	if !removed {
		return fmt.Errorf("group not found: %s", id)
	}
	targetGroupID := ""
	if len(nextGroups) > 0 {
		targetGroupID = nextGroups[0].ID
	}
	removedObjectCount := 0
	for _, item := range workspace.Items {
		if item.GroupID == id {
			removedObjectCount++
		}
	}
	for _, container := range workspace.Containers {
		if container.GroupID == id {
			removedObjectCount++
		}
	}
	if targetGroupID == "" && removedObjectCount > 0 {
		return errors.New("cannot remove the last non-empty group")
	}
	doc := workspaceDoc(*workspace)
	nextOrder := nextPageOrder(doc, targetGroupID)
	now := time.Now().UnixMilli()
	nowString := nowText()
	for i := range workspace.Items {
		if workspace.Items[i].GroupID == id {
			workspace.Items[i].GroupID = targetGroupID
			workspace.Items[i].PageOrder = nextOrder
			workspace.Items[i].ContainerID = ""
			workspace.Items[i].ContainerLayout = nil
			workspace.Items[i].Layout = nil
			workspace.Items[i].UpdatedAtMS = now
			workspace.Items[i].UpdatedAt = nowString
			nextOrder++
		}
	}
	for i := range workspace.Containers {
		if workspace.Containers[i].GroupID == id {
			workspace.Containers[i].GroupID = targetGroupID
			workspace.Containers[i].PageOrder = nextOrder
			workspace.Containers[i].Layout = nil
			workspace.Containers[i].UpdatedAtMS = now
			workspace.Containers[i].UpdatedAt = nowString
			nextOrder++
		}
	}
	workspace.Groups = nextGroups
	nextDoc := workspaceDoc(*workspace)
	if targetGroupID != "" {
		renumberPageOrder(&nextDoc, targetGroupID)
	}
	applyWorkspaceDoc(workspace, nextDoc)
	return nil
}
