package main

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

type importItemCandidate struct {
	CategoryID string         `json:"categoryId"`
	Item       collectionItem `json:"item"`
}

type importItemRef struct {
	CategoryID string `json:"categoryId"`
	ItemID     string `json:"itemId"`
}

type importItemsPayload struct {
	CategoryID string          `json:"categoryId"`
	GroupID    string          `json:"groupId"`
	Items      []importItemRef `json:"items"`
}

func (svc *service) readImportCandidates() ([]importItemCandidate, error) {
	doc, err := svc.readCollections()
	if err != nil {
		return nil, err
	}
	candidates := make([]importItemCandidate, 0)
	for _, workspace := range orderedCategoryWorkspaces(doc) {
		if workspace.ID == "all" {
			continue
		}
		items := append([]collectionItem(nil), workspace.Items...)
		sort.SliceStable(items, func(i, j int) bool {
			return items[i].PageOrder < items[j].PageOrder || (items[i].PageOrder == items[j].PageOrder && items[i].Name < items[j].Name)
		})
		for _, item := range items {
			candidates = append(candidates, importItemCandidate{CategoryID: workspace.ID, Item: item})
		}
	}
	return candidates, nil
}

func (svc *service) importCollectionItems(targetCategoryID, targetGroupID, targetContainerID string, sources []importItemRef, opts layoutTransferOptions) (categoryWorkspaceView, []collectionItem, error) {
	if len(sources) == 0 {
		return categoryWorkspaceView{}, nil, errors.New("import requires at least one item")
	}
	doc, err := svc.readCollections()
	if err != nil {
		return categoryWorkspaceView{}, nil, err
	}
	targetWs, targetIdx, err := workspaceByID(doc, targetCategoryID)
	if err != nil {
		return categoryWorkspaceView{}, nil, err
	}
	groupID, err := normalizeGroupID(targetGroupID, targetWs.Groups)
	if err != nil {
		return categoryWorkspaceView{}, nil, err
	}
	containerID, err := validateImportContainer(targetWs.Containers, groupID, targetContainerID)
	if err != nil {
		return categoryWorkspaceView{}, nil, err
	}
	resolved, err := resolveImportSources(doc, targetWs.ID, sources)
	if err != nil {
		return categoryWorkspaceView{}, nil, err
	}
	created, err := appendImportedItems(&targetWs, groupID, containerID, resolved, opts)
	if err != nil {
		return categoryWorkspaceView{}, nil, err
	}
	doc.Categories[targetIdx] = targetWs
	doc.ActiveCategoryID = targetWs.ID
	view, err := svc.commitWorkspace(doc, targetWs)
	if err != nil {
		return categoryWorkspaceView{}, nil, err
	}
	return view, created, nil
}

func validateImportContainer(containers []desktopContainer, groupID, rawContainerID string) (string, error) {
	containerID := strings.TrimSpace(rawContainerID)
	if containerID == "" {
		return "", nil
	}
	c, ok := findContainer(containers, containerID)
	if !ok {
		return "", fmt.Errorf("container not found: %s", containerID)
	}
	if c.GroupID != groupID {
		return "", fmt.Errorf("container group mismatch: %s", containerID)
	}
	return c.ID, nil
}

func resolveImportSources(doc collectionsDoc, targetCategoryID string, sources []importItemRef) ([]collectionItem, error) {
	resolved := make([]collectionItem, 0, len(sources))
	for _, ref := range sources {
		srcWs, _, err := workspaceByID(doc, ref.CategoryID)
		if err != nil {
			return nil, err
		}
		item, err := workspaceItemByID(srcWs, strings.TrimSpace(ref.ItemID))
		if err != nil {
			return nil, err
		}
		if !isTargetKindAllowed(targetCategoryID, item.Target.Kind) {
			return nil, fmt.Errorf("item target kind %s is not allowed in category %s", item.Target.Kind, targetCategoryID)
		}
		resolved = append(resolved, item)
	}
	return resolved, nil
}

func appendImportedItems(targetWs *categoryWorkspace, groupID, containerID string, sources []collectionItem, opts layoutTransferOptions) ([]collectionItem, error) {
	surface := gridSurfaceKey{categoryID: targetWs.ID, groupID: groupID, containerID: containerID}
	_, names, occupants := snapshotSurfaceState(*targetWs, surface)
	claimed := map[gridCoord]string{}
	policy := firstNonEmpty(opts.onConflict, "error")
	now, nowStr := time.Now().UnixMilli(), nowText()
	order := nextPageOrder(workspaceDoc(*targetWs), groupID)
	created := make([]collectionItem, 0, len(sources))

	for _, src := range sources {
		desired := desiredMovedItemLayout(src, containerID, false, opts.keepLayout, opts.coord)
		if desired != nil {
			if err := reserveCopySlot(src.ID, &desired, occupants, names, claimed, policy); err != nil {
				return nil, err
			}
		}
		clone := cloneCollectionItemForGroup(src, targetWs.Items, groupID, containerID, desired, order, now, nowStr)
		targetWs.Items = append(targetWs.Items, clone)
		created = append(created, clone)
		order++
	}
	return created, nil
}

func cloneCollectionItemForGroup(src collectionItem, existing []collectionItem, groupID, containerID string, desired *folderGridLayout, pageOrder, now int64, nowStr string) collectionItem {
	var iconCopy *desktopIcon
	if src.Icon != nil {
		c := *src.Icon
		iconCopy = &c
	}
	clone := collectionItem{
		WebNameSource: src.WebNameSource,
		WebIconSource: src.WebIconSource,
		ID:            uniqueCollectionItemID(existing, now),
		Name:          src.Name,
		Target:        src.Target,
		GroupID:       groupID,
		PageOrder:     pageOrder,
		ContainerID:   containerID,
		CreatedAt:     nowStr,
		UpdatedAt:     nowStr,
		CreatedAtMS:   now,
		UpdatedAtMS:   now,
		Icon:          iconCopy,
	}
	if containerID != "" {
		clone.ContainerLayout = cloneLayoutPtr(desired)
	} else {
		clone.Layout = cloneLayoutPtr(desired)
	}
	return clone
}
