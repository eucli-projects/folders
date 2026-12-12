package main

import (
	"fmt"
	"strings"

	control "fast-window-folders-control"
)

func externalWorkspace(doc collectionsDoc, category string) (categoryWorkspace, error) {
	if category == "all" {
		return buildAllCategoryWorkspace(doc)
	}
	ws, _, err := workspaceByID(doc, category)
	return ws, err
}

func externalQuery(doc collectionsDoc, path string, a control.Args) (any, error) {
	if path == "category/list" {
		return doc.CategoryOrder, nil
	}
	category, id, group := a["category"], a["id"], a["group"]
	if path == "all-view/list" {
		category = "all"
	}
	if path == "item/search" && category == "" {
		return searchItems(doc.Categories, "", a["query"]), nil
	}
	ws, err := externalWorkspace(doc, category)
	if err != nil {
		return nil, err
	}
	if group != "" && !hasGroup(ws.Groups, group) {
		return nil, fmt.Errorf("分组不存在: %s", group)
	}
	switch path {
	case "group/list":
		return ws.Groups, nil
	case "group/get":
		for _, g := range ws.Groups {
			if g.ID == id {
				return g, nil
			}
		}
	case "item/list", "item/search", "all-view/list":
		return searchItems([]categoryWorkspace{ws}, group, a["query"]), nil
	case "item/get":
		return workspaceItemByID(ws, id)
	case "container/list":
		result := []desktopContainer{}
		for _, c := range ws.Containers {
			if group == "" || c.GroupID == group {
				result = append(result, c)
			}
		}
		return result, nil
	case "container/get":
		if c, ok := findContainer(ws.Containers, id); ok {
			items := []collectionItem{}
			for _, item := range ws.Items {
				if item.ContainerID == id {
					items = append(items, item)
				}
			}
			return map[string]any{"container": c, "items": items}, nil
		}
	}
	return nil, fmt.Errorf("%s 找不到对象: %s", path, id)
}

func workspaceItemByID(ws categoryWorkspace, id string) (collectionItem, error) {
	for _, item := range ws.Items {
		if item.ID == id {
			return item, nil
		}
	}
	return collectionItem{}, fmt.Errorf("找不到收藏: %s/%s", ws.ID, id)
}

func searchItems(workspaces []categoryWorkspace, group, term string) []collectionItem {
	q := strings.ToLower(strings.TrimSpace(term))
	result := []collectionItem{}
	for _, ws := range workspaces {
		for _, item := range ws.Items {
			if group != "" && item.GroupID != group {
				continue
			}
			if q == "" || strings.Contains(strings.ToLower(item.Name+"\n"+item.Target.Path+item.Target.URL), q) {
				result = append(result, item)
			}
		}
	}
	return result
}
