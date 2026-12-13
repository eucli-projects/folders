package main

import (
	"fmt"
	"strings"

	control "fast-window-folders-control"
)

type externalItemView struct {
	collectionItem
	CategoryID    string `json:"categoryId,omitempty"`
	GroupName     string `json:"groupName,omitempty"`
	ContainerName string `json:"containerName,omitempty"`
}

type externalContainerView struct {
	desktopContainer
	CategoryID string `json:"categoryId,omitempty"`
	GroupName  string `json:"groupName,omitempty"`
	ItemCount  int    `json:"itemCount"`
}

func externalWorkspace(doc collectionsDoc, category string) (categoryWorkspace, error) {
	if category == "all" {
		return buildAllCategoryWorkspace(doc)
	}
	ws, _, err := workspaceByID(doc, category)
	return ws, err
}

func externalQuery(doc collectionsDoc, path, version string, a control.Args) (any, error) {
	if path == "category/list" {
		return doc.CategoryOrder, nil
	}
	if path == "layout/get" {
		return queryLayoutGet(doc, a)
	}
	if path == "layout/export" {
		return queryLayoutExport(doc, version, a)
	}
	category := a["category"]
	if path == "all-view/list" {
		category = "all"
	}
	switch path {
	case "item/list", "all-view/list":
		return queryItemList(doc, category, a["group"], a["container"])
	case "item/search":
		return queryItemSearch(doc, category, a["group"], a["query"])
	case "item/get":
		return queryItemGet(doc, category, a["id"])
	case "container/list":
		return queryContainerList(doc, category, a["group"])
	case "container/get":
		return queryContainerGet(doc, category, a["group"], a["id"])
	}
	ws, err := externalWorkspace(doc, category)
	if err != nil {
		return nil, err
	}
	switch path {
	case "group/list":
		return ws.Groups, nil
	case "group/get":
		gid, err := resolveGroupID(ws.Groups, a["id"])
		if err != nil {
			return nil, err
		}
		g, _ := findGroupByID(ws.Groups, gid)
		return g, nil
	}
	return nil, fmt.Errorf("%s 找不到对象: %s", path, a["id"])
}

func queryItemList(doc collectionsDoc, category, rawGroup, rawContainer string) ([]externalItemView, error) {
	workspaces, groupID, err := resolveListWorkspaces(doc, category, rawGroup, false)
	if err != nil {
		return nil, err
	}
	containerFilter, desktopOnly, workspaces, err := resolveContainerFilter(workspaces, groupID, rawContainer)
	if err != nil {
		return nil, err
	}
	result := []externalItemView{}
	for _, ws := range workspaces {
		groups, containers := workspaceNameMaps(ws)
		for _, item := range ws.Items {
			if groupID != "" && item.GroupID != groupID {
				continue
			}
			if desktopOnly && item.ContainerID != "" {
				continue
			}
			if containerFilter != "" && item.ContainerID != containerFilter {
				continue
			}
			result = append(result, enrichExternalItem(ws.ID, item, groups, containers))
		}
	}
	return result, nil
}

func queryItemSearch(doc collectionsDoc, category, rawGroup, term string) ([]externalItemView, error) {
	workspaces, groupID, err := resolveListWorkspaces(doc, category, rawGroup, false)
	if err != nil {
		return nil, err
	}
	q := strings.ToLower(strings.TrimSpace(term))
	result := []externalItemView{}
	for _, ws := range workspaces {
		groups, containers := workspaceNameMaps(ws)
		for _, item := range ws.Items {
			if groupID != "" && item.GroupID != groupID {
				continue
			}
			haystack := strings.ToLower(strings.Join([]string{
				item.Name, item.Target.Path, item.Target.URL,
				groups[item.GroupID], containers[item.ContainerID],
			}, "\n"))
			if q == "" || strings.Contains(haystack, q) {
				result = append(result, enrichExternalItem(ws.ID, item, groups, containers))
			}
		}
	}
	return result, nil
}

func queryItemGet(doc collectionsDoc, category, rawID string) (externalItemView, error) {
	var (
		ws   categoryWorkspace
		item collectionItem
		err  error
	)
	if category != "" {
		ws, err = externalWorkspace(doc, category)
		if err != nil {
			return externalItemView{}, err
		}
		item, err = resolveItem(ws, "", rawID)
	} else {
		ws, item, err = locateItemAcrossCategories(doc, rawID)
	}
	if err != nil {
		return externalItemView{}, err
	}
	groups, containers := workspaceNameMaps(ws)
	return enrichExternalItem(ws.ID, item, groups, containers), nil
}

func queryContainerList(doc collectionsDoc, category, rawGroup string) ([]externalContainerView, error) {
	workspaces, groupID, err := resolveListWorkspaces(doc, category, rawGroup, true)
	if err != nil {
		return nil, err
	}
	result := []externalContainerView{}
	for _, ws := range workspaces {
		groups, _ := workspaceNameMaps(ws)
		counts := containerItemCounts(ws.Items)
		for _, c := range ws.Containers {
			if groupID != "" && c.GroupID != groupID {
				continue
			}
			result = append(result, externalContainerView{
				desktopContainer: c, CategoryID: ws.ID, GroupName: groups[c.GroupID], ItemCount: counts[c.ID],
			})
		}
	}
	return result, nil
}

func queryContainerGet(doc collectionsDoc, category, rawGroup, rawID string) (map[string]any, error) {
	var (
		ws        categoryWorkspace
		container desktopContainer
		err       error
	)
	if category != "" {
		ws, err = externalWorkspace(doc, category)
		if err != nil {
			return nil, err
		}
		groupID := ""
		if rawGroup != "" {
			groupID, err = resolveGroupID(ws.Groups, rawGroup)
			if err != nil {
				return nil, err
			}
		}
		container, err = resolveContainer(ws.Containers, groupID, rawID)
	} else {
		ws, container, err = locateContainerAcrossCategories(doc, rawID, rawGroup)
	}
	if err != nil {
		return nil, err
	}
	groups, containers := workspaceNameMaps(ws)
	items := []externalItemView{}
	for _, item := range ws.Items {
		if item.ContainerID == container.ID {
			items = append(items, enrichExternalItem(ws.ID, item, groups, containers))
		}
	}
	view := externalContainerView{
		desktopContainer: container, CategoryID: ws.ID, GroupName: groups[container.GroupID], ItemCount: len(items),
	}
	return map[string]any{"container": view, "items": items}, nil
}

func resolveListWorkspaces(doc collectionsDoc, category, rawGroup string, includeAll bool) ([]categoryWorkspace, string, error) {
	if category != "" {
		ws, err := externalWorkspace(doc, category)
		if err != nil {
			return nil, "", err
		}
		groupID := ""
		if rawGroup != "" {
			groupID, err = resolveGroupID(ws.Groups, rawGroup)
			if err != nil {
				return nil, "", err
			}
		}
		return []categoryWorkspace{ws}, groupID, nil
	}
	workspaces, err := allViewWorkspaces(doc, includeAll)
	if err != nil {
		return nil, "", err
	}
	if rawGroup == "" {
		return workspaces, "", nil
	}
	ws, groupID, err := locateGroupAcrossWorkspaces(workspaces, rawGroup)
	if err != nil {
		return nil, "", err
	}
	return []categoryWorkspace{ws}, groupID, nil
}

func resolveContainerFilter(workspaces []categoryWorkspace, groupID, rawContainer string) (string, bool, []categoryWorkspace, error) {
	rawContainer = strings.TrimSpace(rawContainer)
	if rawContainer == "" {
		return "", false, workspaces, nil
	}
	if strings.EqualFold(rawContainer, "none") || strings.EqualFold(rawContainer, "desktop") {
		return "", true, workspaces, nil
	}
	type hit struct {
		ws categoryWorkspace
		id string
	}
	var hits []hit
	for _, ws := range workspaces {
		c, err := resolveContainer(ws.Containers, groupID, rawContainer)
		if err == nil {
			hits = append(hits, hit{ws: ws, id: c.ID})
		}
	}
	if len(hits) == 1 {
		return hits[0].id, false, []categoryWorkspace{hits[0].ws}, nil
	}
	if len(hits) > 1 {
		cats := make([]string, 0, len(hits))
		for _, h := range hits {
			cats = append(cats, h.ws.ID)
		}
		return "", false, nil, fmt.Errorf("收纳夹 %q 存在于多个分类（%s），请指定 --category", rawContainer, strings.Join(cats, "、"))
	}
	return "", false, nil, fmt.Errorf("收纳夹不存在: %s", rawContainer)
}

func workspaceNameMaps(ws categoryWorkspace) (map[string]string, map[string]string) {
	groups := make(map[string]string, len(ws.Groups))
	for _, g := range ws.Groups {
		groups[g.ID] = g.Name
	}
	containers := make(map[string]string, len(ws.Containers))
	for _, c := range ws.Containers {
		containers[c.ID] = c.Name
	}
	return groups, containers
}

func containerItemCounts(items []collectionItem) map[string]int {
	counts := map[string]int{}
	for _, item := range items {
		if item.ContainerID != "" {
			counts[item.ContainerID]++
		}
	}
	return counts
}

func enrichExternalItem(categoryID string, item collectionItem, groups, containers map[string]string) externalItemView {
	return externalItemView{
		collectionItem: item,
		CategoryID:     categoryID,
		GroupName:      groups[item.GroupID],
		ContainerName:  containers[item.ContainerID],
	}
}

func workspaceItemByID(ws categoryWorkspace, id string) (collectionItem, error) {
	for _, item := range ws.Items {
		if item.ID == id {
			return item, nil
		}
	}
	return collectionItem{}, fmt.Errorf("找不到收藏: %s/%s", ws.ID, id)
}
