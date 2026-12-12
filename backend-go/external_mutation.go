package main

import (
	"fmt"
	"strings"
	"time"

	control "fast-window-folders-control"
)

type mutationResult struct {
	ID   string
	Data any
}

func (svc *service) externalMutation(doc collectionsDoc, path string, a control.Args) (mutationResult, error) {
	category, id, group := a["category"], a["id"], a["group"]
	if path == "category/reorder" {
		view, err := svc.saveCategoryOrder(strings.Split(a["order"], ","))
		return mutationResult{Data: view.CategoryOrder}, err
	}
	if strings.HasPrefix(path, "all-view/") {
		category = "all"
	}
	ws, err := externalWorkspace(doc, category)
	if err != nil {
		return mutationResult{}, err
	}
	if group != "" && !hasGroup(ws.Groups, group) {
		return mutationResult{}, fmt.Errorf("分组不存在: %s", group)
	}
	if strings.HasPrefix(path, "group/") && id != "" && !hasGroup(ws.Groups, id) {
		return mutationResult{}, fmt.Errorf("分组不存在: %s", id)
	}
	var view categoryWorkspaceView
	switch path {
	case "group/add":
		view, err = svc.addCollectionGroup(category, collectionGroup{Name: a["name"]})
	case "group/rename":
		view, err = svc.updateCollectionGroup(category, collectionGroup{ID: id, Name: a["name"]})
	case "group/remove":
		view, err = svc.removeCollectionGroup(category, id)
	case "group/reorder":
		order := strings.Split(a["order"], ",")
		for _, g := range order {
			if !hasGroup(ws.Groups, g) {
				return mutationResult{}, fmt.Errorf("分组不存在: %s", g)
			}
		}
		view, err = svc.saveCollectionGroupOrder(category, order)
	case "item/add":
		item := collectionItem{ID: uniqueCollectionItemID(ws.Items, time.Now().UnixMilli()), Name: a["name"], GroupID: group, Target: collectionTarget{Kind: category, Path: a["path"], URL: a["url"]}}
		view, err = svc.addItem(category, item)
	case "item/update":
		item, e := workspaceItemByID(ws, id)
		if e != nil {
			return mutationResult{}, e
		}
		if name, ok := a["name"]; ok {
			item.Name = name
		}
		if p, ok := a["path"]; ok {
			item.Target.Path = p
		}
		if u, ok := a["url"]; ok {
			item.Target.URL = u
		}
		item.UpdatedAtMS = 0
		item.UpdatedAt = ""
		_, nameSet := a["name"]
		view, err = svc.saveItemEdit(category, item, nameSet, false)
	case "item/remove", "all-view/remove":
		view, err = svc.removeItem(category, id)
	case "item/move":
		view, err = svc.moveItemToGroup(itemGroupTransferPayload{CategoryID: category, ID: id, GroupID: group})
	case "item/copy":
		view, err = svc.copyItemToGroup(itemGroupTransferPayload{CategoryID: category, ID: id, GroupID: group})
	case "all-view/add":
		view, err = svc.updateViewWorkspace("all", func(work *categoryWorkspace) error {
			work.Items = append(work.Items, collectionItem{GroupID: group, SourceCategoryID: a["source"], SourceItemID: id, PageOrder: nextPageOrder(workspaceDoc(*work), group)})
			return nil
		})
	case "container/add":
		view, err = svc.addCollectionContainer(category, desktopContainer{Name: a["name"], GroupID: group})
	case "container/remove":
		view, err = svc.removeCollectionContainer(category, id)
	case "container/rename", "container/put", "container/extract":
		view, err = svc.changeContainer(ws, path, a)
	default:
		return mutationResult{}, fmt.Errorf("未定义的写操作: %s", path)
	}
	if err != nil {
		return mutationResult{}, err
	}
	switch path {
	case "group/add":
		g := view.Groups[len(view.Groups)-1]
		return mutationResult{g.ID, g}, nil
	case "group/reorder":
		return mutationResult{Data: view.Groups}, nil
	case "container/add":
		c := view.Containers[len(view.Containers)-1]
		return mutationResult{c.ID, c}, nil
	case "item/add", "item/copy", "all-view/add":
		item := view.Items[len(view.Items)-1]
		return mutationResult{item.ID, item}, nil
	case "item/move":
		if category == "all" {
			item, e := workspaceItemByID(ws, id)
			if e != nil {
				return mutationResult{}, e
			}
			id = allViewItemID(allViewItemReference{CategoryID: item.SourceCategoryID, ItemID: item.SourceItemID, GroupID: group})
		}
	}
	return mutationResult{ID: id, Data: map[string]string{"status": "saved"}}, nil
}

func (svc *service) changeContainer(ws categoryWorkspace, path string, a control.Args) (categoryWorkspaceView, error) {
	id := a["id"]
	container, ok := findContainer(ws.Containers, id)
	if !ok {
		return categoryWorkspaceView{}, fmt.Errorf("收纳夹不存在: %s", id)
	}
	if path == "container/rename" {
		container.Name = a["name"]
		container.UpdatedAtMS = 0
		container.UpdatedAt = ""
		return svc.updateCollectionContainer(ws.ID, container)
	}
	item, e := workspaceItemByID(ws, a["item"])
	if e != nil {
		return categoryWorkspaceView{}, e
	}
	dest := id
	if path == "container/extract" {
		if item.ContainerID != id {
			return categoryWorkspaceView{}, fmt.Errorf("收藏 %s 不在收纳夹 %s", item.ID, id)
		}
		dest = ""
	}
	return svc.saveCollectionItemContainer(ws.ID, []string{item.ID}, dest)
}
