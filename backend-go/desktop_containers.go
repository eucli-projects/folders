package main

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

func (svc *service) addCollectionContainer(categoryID string, payload desktopContainer) (categoryWorkspaceView, error) {
	return svc.updateWorkspace(categoryID, func(workspace *categoryWorkspace) error {
		container, err := normalizeDesktopContainer(payload, workspace.Groups, true)
		if err != nil {
			return err
		}
		if strings.TrimSpace(payload.ID) == "" && hasContainer(workspace.Containers, container.ID) {
			container.ID = uniqueContainerID(workspace.Containers, time.Now().UnixMilli())
		}
		for _, current := range workspace.Containers {
			if current.ID == container.ID {
				return fmt.Errorf("container already exists: %s", container.ID)
			}
		}
		container.PageOrder = nextPageOrder(workspaceDoc(*workspace), container.GroupID)
		workspace.Containers = append(workspace.Containers, container)
		return nil
	})
}

func (svc *service) updateCollectionContainer(categoryID string, payload desktopContainer) (categoryWorkspaceView, error) {
	return svc.updateWorkspace(categoryID, func(workspace *categoryWorkspace) error {
		container, err := normalizeDesktopContainer(payload, workspace.Groups, false)
		if err != nil {
			return err
		}
		for i := range workspace.Containers {
			if workspace.Containers[i].ID != container.ID {
				continue
			}
			container.CreatedAt = workspace.Containers[i].CreatedAt
			container.CreatedAtMS = workspace.Containers[i].CreatedAtMS
			container.GroupID = workspace.Containers[i].GroupID
			container.PageOrder = workspace.Containers[i].PageOrder
			if container.Layout == nil {
				container.Layout = workspace.Containers[i].Layout
			}
			workspace.Containers[i] = container
			return nil
		}
		return fmt.Errorf("container not found: %s", container.ID)
	})
}

func (svc *service) removeCollectionContainer(categoryID string, id string) (categoryWorkspaceView, error) {
	return svc.updateWorkspace(categoryID, func(workspace *categoryWorkspace) error {
		id = strings.TrimSpace(id)
		if id == "" {
			return errors.New("container id is required")
		}
		nextContainers := workspace.Containers[:0]
		removed := false
		for _, container := range workspace.Containers {
			if container.ID == id {
				removed = true
				continue
			}
			nextContainers = append(nextContainers, container)
		}
		if !removed {
			return fmt.Errorf("container not found: %s", id)
		}
		now := time.Now().UnixMilli()
		nowString := nowText()
		for i := range workspace.Items {
			if workspace.Items[i].ContainerID == id {
				workspace.Items[i].ContainerID = ""
				workspace.Items[i].ContainerLayout = nil
				workspace.Items[i].UpdatedAtMS = now
				workspace.Items[i].UpdatedAt = nowString
			}
		}
		workspace.Containers = nextContainers
		return nil
	})
}

func (svc *service) createCollectionContainerFromItems(payload categoryCreateContainerFromItemsPayload) (categoryWorkspaceView, error) {
	return svc.updateWorkspace(payload.CategoryID, func(workspace *categoryWorkspace) error {
		doc := workspaceDoc(*workspace)
		view, err := createContainerFromItemsInDoc(doc, createContainerFromItemsPayload{SourceItemID: payload.SourceItemID, TargetItemID: payload.TargetItemID, Layout: payload.Layout})
		if err != nil {
			return err
		}
		applyWorkspaceDoc(workspace, view)
		return nil
	})
}

func createContainerFromItemsInDoc(doc collectionsDoc, payload createContainerFromItemsPayload) (collectionsDoc, error) {
	sourceItemID := strings.TrimSpace(payload.SourceItemID)
	targetItemID := strings.TrimSpace(payload.TargetItemID)
	if sourceItemID == "" || targetItemID == "" {
		return collectionsDoc{}, errors.New("source and target item ids are required")
	}
	if sourceItemID == targetItemID {
		return collectionsDoc{}, errors.New("source and target item ids must be different")
	}
	sourceIndex := -1
	targetIndex := -1
	for i := range doc.Items {
		switch doc.Items[i].ID {
		case sourceItemID:
			sourceIndex = i
		case targetItemID:
			targetIndex = i
		}
	}
	if sourceIndex < 0 {
		return collectionsDoc{}, fmt.Errorf("item not found: %s", sourceItemID)
	}
	if targetIndex < 0 {
		return collectionsDoc{}, fmt.Errorf("item not found: %s", targetItemID)
	}
	if doc.Items[targetIndex].ContainerID != "" {
		return collectionsDoc{}, errors.New("target item must be on desktop")
	}
	if doc.Items[sourceIndex].GroupID != doc.Items[targetIndex].GroupID {
		return collectionsDoc{}, errors.New("source and target items must be in the same group")
	}
	now := time.Now().UnixMilli()
	nowString := nowText()
	layout := normalizeGridLayout(payload.Layout)
	containerID := uniqueContainerID(doc.Containers, now)
	containerLayout := layout
	containerGroupID := doc.Items[targetIndex].GroupID
	doc.Containers = append([]desktopContainer{{
		ID:          containerID,
		Name:        nextContainerName(doc.Containers),
		GroupID:     containerGroupID,
		PageOrder:   nextPageOrder(doc, containerGroupID),
		CreatedAt:   nowString,
		UpdatedAt:   nowString,
		CreatedAtMS: now,
		UpdatedAtMS: now,
		Layout:      &containerLayout,
	}}, doc.Containers...)
	for i := range doc.Items {
		if doc.Items[i].ID != targetItemID && doc.Items[i].ID != sourceItemID {
			continue
		}
		doc.Items[i].ContainerID = containerID
		doc.Items[i].Layout = nil
		doc.Items[i].UpdatedAtMS = now
		doc.Items[i].UpdatedAt = nowString
		layoutCopy := folderGridLayout{X: 0, Y: 0}
		if doc.Items[i].ID == sourceItemID {
			layoutCopy = folderGridLayout{X: 1, Y: 0}
		}
		doc.Items[i].ContainerLayout = &layoutCopy
	}
	return doc, nil
}

func (svc *service) saveCollectionItemContainer(categoryID string, ids []string, containerID string) (categoryWorkspaceView, error) {
	if len(ids) == 0 {
		return svc.readWorkspaceView(categoryID)
	}
	return svc.updateWorkspace(categoryID, func(workspace *categoryWorkspace) error {
		doc := workspaceDoc(*workspace)
		view, err := saveItemContainerInDoc(doc, ids, containerID)
		if err != nil {
			return err
		}
		applyWorkspaceDoc(workspace, view)
		return nil
	})
}

func saveItemContainerInDoc(doc collectionsDoc, ids []string, containerID string) (collectionsDoc, error) {
	containerID = strings.TrimSpace(containerID)
	targetGroupID := ""
	if containerID != "" {
		container, ok := findContainer(doc.Containers, containerID)
		if !ok {
			return collectionsDoc{}, fmt.Errorf("container not found: %s", containerID)
		}
		targetGroupID = container.GroupID
	}
	updates := map[string]bool{}
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" {
			return collectionsDoc{}, errors.New("item id is required")
		}
		updates[id] = true
	}
	now := time.Now().UnixMilli()
	nowString := nowText()
	found := map[string]bool{}
	for i := range doc.Items {
		if !updates[doc.Items[i].ID] {
			continue
		}
		if targetGroupID != "" && doc.Items[i].GroupID != targetGroupID {
			return collectionsDoc{}, fmt.Errorf("item group mismatch for container %s: %s", containerID, doc.Items[i].ID)
		}
		if doc.Items[i].ContainerID != containerID {
			doc.Items[i].ContainerLayout = nil
		}
		doc.Items[i].ContainerID = containerID
		doc.Items[i].UpdatedAtMS = now
		doc.Items[i].UpdatedAt = nowString
		found[doc.Items[i].ID] = true
	}
	for id := range updates {
		if !found[id] {
			return collectionsDoc{}, fmt.Errorf("item not found: %s", id)
		}
	}
	return doc, nil
}

func (svc *service) placeCollectionContainerItems(payload categoryContainerItemsPlacement) (categoryWorkspaceView, error) {
	return svc.updateWorkspace(payload.CategoryID, func(workspace *categoryWorkspace) error {
		doc := workspaceDoc(*workspace)
		view, err := placeContainerItemsInDoc(doc, containerItemsPlacement{ContainerID: payload.ContainerID, MovedID: payload.MovedID, Items: payload.Items})
		if err != nil {
			return err
		}
		applyWorkspaceDoc(workspace, view)
		return nil
	})
}

func placeContainerItemsInDoc(doc collectionsDoc, payload containerItemsPlacement) (collectionsDoc, error) {
	containerID := strings.TrimSpace(payload.ContainerID)
	movedID := strings.TrimSpace(payload.MovedID)
	if containerID == "" {
		return collectionsDoc{}, errors.New("container id is required")
	}
	if len(payload.Items) == 0 {
		if movedID == "" {
			return doc, nil
		}
		return collectionsDoc{}, errors.New("moved item layout is required")
	}
	container, ok := findContainer(doc.Containers, containerID)
	if !ok {
		return collectionsDoc{}, fmt.Errorf("container not found: %s", containerID)
	}
	placements := make(map[string]folderGridLayout, len(payload.Items))
	for _, item := range payload.Items {
		id := strings.TrimSpace(item.ID)
		if id == "" {
			return collectionsDoc{}, errors.New("item id is required")
		}
		if _, exists := placements[id]; exists {
			return collectionsDoc{}, fmt.Errorf("duplicate item placement: %s", id)
		}
		placements[id] = normalizeGridLayout(item.Layout)
	}
	if movedID != "" {
		if _, exists := placements[movedID]; !exists {
			return collectionsDoc{}, errors.New("moved item layout is required")
		}
	}
	now := time.Now().UnixMilli()
	nowString := nowText()
	found := make(map[string]bool, len(placements))
	movedFound := movedID == ""
	for i := range doc.Items {
		id := doc.Items[i].ID
		if id == movedID {
			if doc.Items[i].GroupID != container.GroupID {
				return collectionsDoc{}, fmt.Errorf("item group mismatch for container %s: %s", containerID, id)
			}
			doc.Items[i].ContainerID = containerID
			movedFound = true
		}
		layout, shouldPlace := placements[id]
		if !shouldPlace {
			continue
		}
		if doc.Items[i].ContainerID != containerID {
			return collectionsDoc{}, fmt.Errorf("item is not in container %s: %s", containerID, id)
		}
		if doc.Items[i].GroupID != container.GroupID {
			return collectionsDoc{}, fmt.Errorf("item group mismatch for container %s: %s", containerID, id)
		}
		layoutCopy := layout
		doc.Items[i].ContainerLayout = &layoutCopy
		doc.Items[i].UpdatedAtMS = now
		doc.Items[i].UpdatedAt = nowString
		found[id] = true
	}
	if !movedFound {
		return collectionsDoc{}, fmt.Errorf("item not found: %s", movedID)
	}
	for id := range placements {
		if !found[id] {
			return collectionsDoc{}, fmt.Errorf("item not found: %s", id)
		}
	}
	return doc, nil
}

func (svc *service) extractCollectionContainerItemToDesktop(payload categoryExtractContainerItemToDesktopPayload) (categoryWorkspaceView, error) {
	return svc.updateWorkspace(payload.CategoryID, func(workspace *categoryWorkspace) error {
		doc := workspaceDoc(*workspace)
		view, err := extractContainerItemToDesktopInDoc(doc, extractContainerItemToDesktopPayload{ContainerID: payload.ContainerID, ItemID: payload.ItemID, Items: payload.Items})
		if err != nil {
			return err
		}
		applyWorkspaceDoc(workspace, view)
		return nil
	})
}

func extractContainerItemToDesktopInDoc(doc collectionsDoc, payload extractContainerItemToDesktopPayload) (collectionsDoc, error) {
	containerID := strings.TrimSpace(payload.ContainerID)
	itemID := strings.TrimSpace(payload.ItemID)
	if containerID == "" {
		return collectionsDoc{}, errors.New("container id is required")
	}
	if itemID == "" {
		return collectionsDoc{}, errors.New("item id is required")
	}
	if len(payload.Items) == 0 {
		return collectionsDoc{}, errors.New("desktop layout patches are required")
	}
	container, ok := findContainer(doc.Containers, containerID)
	if !ok {
		return collectionsDoc{}, fmt.Errorf("container not found: %s", containerID)
	}
	updates := make(map[string]desktopLayoutPatch, len(payload.Items))
	for _, patch := range payload.Items {
		kind := normalizeDesktopEntryKind(patch.Kind)
		id := strings.TrimSpace(patch.ID)
		if kind == "" || id == "" {
			return collectionsDoc{}, errors.New("desktop layout kind and id are required")
		}
		key := kind + ":" + id
		if _, exists := updates[key]; exists {
			return collectionsDoc{}, fmt.Errorf("duplicate desktop layout patch: %s", key)
		}
		updates[key] = desktopLayoutPatch{Kind: kind, ID: id, Layout: normalizeGridLayout(patch.Layout)}
	}
	itemPatch, ok := updates["item:"+itemID]
	if !ok {
		return collectionsDoc{}, errors.New("moved item desktop layout is required")
	}
	found := map[string]bool{}
	movedFound := false
	now := time.Now().UnixMilli()
	nowString := nowText()
	for i := range doc.Items {
		key := "item:" + doc.Items[i].ID
		patch, shouldUpdate := updates[key]
		if doc.Items[i].ID == itemID {
			if doc.Items[i].ContainerID != containerID {
				return collectionsDoc{}, fmt.Errorf("item is not in container %s: %s", containerID, itemID)
			}
			if doc.Items[i].GroupID != container.GroupID {
				return collectionsDoc{}, fmt.Errorf("item group mismatch for container %s: %s", containerID, itemID)
			}
			doc.Items[i].ContainerID = ""
			doc.Items[i].ContainerLayout = nil
			doc.Items[i].Layout = layoutPtr(itemPatch.Layout)
			doc.Items[i].UpdatedAtMS = now
			doc.Items[i].UpdatedAt = nowString
			found[key] = true
			movedFound = true
			continue
		}
		if !shouldUpdate {
			continue
		}
		if doc.Items[i].ContainerID != "" {
			return collectionsDoc{}, fmt.Errorf("item is not on desktop: %s", doc.Items[i].ID)
		}
		doc.Items[i].Layout = layoutPtr(patch.Layout)
		doc.Items[i].UpdatedAtMS = now
		doc.Items[i].UpdatedAt = nowString
		found[key] = true
	}
	if !movedFound {
		return collectionsDoc{}, fmt.Errorf("item not found: %s", itemID)
	}
	for i := range doc.Containers {
		key := "container:" + doc.Containers[i].ID
		patch, shouldUpdate := updates[key]
		if !shouldUpdate {
			continue
		}
		doc.Containers[i].Layout = layoutPtr(patch.Layout)
		doc.Containers[i].UpdatedAtMS = now
		doc.Containers[i].UpdatedAt = nowString
		found[key] = true
	}
	for key := range updates {
		if !found[key] {
			return collectionsDoc{}, fmt.Errorf("desktop entry not found: %s", key)
		}
	}
	return doc, nil
}
