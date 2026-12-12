package main

import (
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
		svc.queueNewURL(view.Items[len(view.Items)-1])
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
	var changedURL bool
	var edited collectionItem
	view, err := svc.updateWorkspace(category, func(ws *categoryWorkspace) error {
		item, err := normalizeWorkspaceItem(payload, *ws, false)
		if err != nil {
			return err
		}
		for i, old := range ws.Items {
			if old.ID != item.ID {
				continue
			}
			mergeItemEdit(&item, old, ws, nameSet, iconSet)
			changedURL = category == "url" && item.Target.URL != old.Target.URL
			ws.Items[i] = item
			edited = item
			return nil
		}
		return fmt.Errorf("item not found: %s", item.ID)
	})
	if err == nil && changedURL {
		svc.queueNewURL(edited)
	}
	return view, err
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
	if ws.ID == "url" {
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

}
