package main

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

func (svc *service) addItemInput(category string, input collectionItemInput) (categoryWorkspaceView, error) {
	return svc.addItem(category, input.collectionItem())
}

// Every creation path commits its item before scheduling network work. An empty title
// is an explicit request to derive the name. A supplied domain can itself be a custom name.
func (svc *service) addItem(category string, payload collectionItem) (categoryWorkspaceView, error) {
	view, err := svc.updateWorkspace(category, func(ws *categoryWorkspace) error {
		item, err := normalizeWorkspaceItem(payload, *ws, true)
		if err != nil {
			return err
		}
		if payload.ID == "" && hasCollectionItem(ws.Items, item.ID) {
			item.ID = uniqueCollectionItemID(ws.Items, time.Now().UnixMilli())
		}
		if item.Target.Kind == "url" {
			item.WebNameSource = webManual
			if strings.TrimSpace(payload.Name) == "" {
				item.WebNameSource = webDomain
			}
			if item.Icon != nil {
				item.WebIconSource = webManual
			}
		}
		item.PageOrder = nextPageOrder(workspaceDoc(*ws), item.GroupID)
		ws.Items = append(ws.Items, item)
		return nil
	})
	if err == nil {
		svc.queueNewURL(view.ID, view.Items[len(view.Items)-1])
	}
	return view, err
}

func (svc *service) updateItemInput(category string, input collectionItemInput) (categoryWorkspaceView, error) {
	return svc.saveItemEdit(category, input.collectionItem(), input.NameSet || input.Name != "", input.IconSet)
}

func (svc *service) updateItem(category string, item collectionItem) (categoryWorkspaceView, error) {
	return svc.saveItemEdit(category, item, true, item.Icon != nil)
}

func (svc *service) saveItemEdit(category string, payload collectionItem, nameSet, iconSet bool) (categoryWorkspaceView, error) {
	var changedURL, forgotURL bool
	var edited collectionItem
	view, err := svc.updateWorkspace(category, func(ws *categoryWorkspace) error {
		var err error
		edited, changedURL, forgotURL, err = editWorkspaceItem(ws, payload.ID, payload, nameSet, iconSet, false)
		return err
	})
	if err == nil {
		if forgotURL {
			svc.forgetMetadata(view.ID, edited.ID)
		}
		if changedURL {
			svc.queueNewURL(view.ID, edited)
		}
	}
	return view, err
}

func editWorkspaceItem(ws *categoryWorkspace, itemID string, payload collectionItem, nameSet, iconSet, preservePlacement bool) (collectionItem, bool, bool, error) {
	id := strings.TrimSpace(itemID)
	if id == "" {
		return collectionItem{}, false, false, errors.New("item id is required")
	}
	itemIndex := -1
	for i := range ws.Items {
		if ws.Items[i].ID == id {
			itemIndex = i
			break
		}
	}
	if itemIndex < 0 {
		return collectionItem{}, false, false, fmt.Errorf("item not found: %s", id)
	}
	old := ws.Items[itemIndex]
	payload.ID = old.ID
	if preservePlacement || strings.TrimSpace(payload.GroupID) == "" {
		payload.GroupID = old.GroupID
		payload.ContainerID = old.ContainerID
		payload.PageOrder = old.PageOrder
		payload.Layout = old.Layout
		payload.ContainerLayout = old.ContainerLayout
	}
	item, err := normalizeWorkspaceItem(payload, *ws, false)
	if err != nil {
		return collectionItem{}, false, false, err
	}
	mergeItemEdit(&item, old, ws, nameSet, iconSet)
	changedURL := item.Target.Kind == "url" && (old.Target.Kind != "url" || item.Target.URL != old.Target.URL)
	forgotURL := old.Target.Kind == "url" && item.Target.Kind != "url"
	ws.Items[itemIndex] = item
	return item, changedURL, forgotURL, nil
}

func resetDerivedFields(item *collectionItem) {
	if item.WebNameSource == webPageTitle || item.WebNameSource == webDomain {
		item.Name = defaultItemName(item.Target)
		item.WebNameSource = webDomain
	}
	if item.WebIconSource == webPageTitle {
		item.Icon = nil
		item.WebIconSource = ""
	}
}

func mergeItemEdit(item *collectionItem, old collectionItem, ws *categoryWorkspace, nameSet, iconSet bool) {
	item.CreatedAtMS = old.CreatedAtMS
	item.CreatedAt = old.CreatedAt
	if item.GroupID == old.GroupID {
		item.PageOrder = old.PageOrder
		item.ContainerID = old.ContainerID
		if item.Layout == nil {
			item.Layout = old.Layout
		}
		if item.ContainerLayout == nil {
			item.ContainerLayout = old.ContainerLayout
		}
	} else {
		item.PageOrder = nextPageOrder(workspaceDoc(*ws), item.GroupID)
	}
	if !iconSet {
		item.Icon = old.Icon
	}
	if !nameSet {
		item.Name = old.Name
	}
	if item.Target.Kind != "url" {
		item.WebNameSource = ""
		item.WebIconSource = ""
		return
	}
	if old.Target.Kind != "url" {
		item.WebNameSource = webManual
		if !nameSet {
			item.WebNameSource = webDomain
		}
		if item.Icon != nil {
			item.WebIconSource = webManual
		}
		return
	}
	changedURL := item.Target.URL != old.Target.URL
	item.WebNameSource = old.WebNameSource
	item.WebIconSource = old.WebIconSource
	if nameSet {
		item.WebNameSource = webManual
	}
	if iconSet {
		item.WebIconSource = webManual
	}
	if changedURL {
		resetDerivedFields(item)
	}
}
