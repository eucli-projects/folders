package main

import (
	"fmt"
	"strings"
)

func splitCSV(raw string) ([]string, error) {
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	seen := map[string]bool{}
	for _, part := range parts {
		v := strings.TrimSpace(part)
		if v == "" {
			return nil, fmt.Errorf("列表包含空值: %q", raw)
		}
		if seen[v] {
			return nil, fmt.Errorf("列表中存在重复项: %s", v)
		}
		seen[v] = true
		out = append(out, v)
	}
	return out, nil
}

func resolveGroupID(groups []collectionGroup, raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	for _, g := range groups {
		if g.ID == raw {
			return g.ID, nil
		}
	}
	var matched []string
	for _, g := range groups {
		if g.Name == raw {
			matched = append(matched, g.ID)
		}
	}
	if len(matched) == 1 {
		return matched[0], nil
	}
	if len(matched) > 1 {
		return "", fmt.Errorf("分组名称 %q 不唯一，请改用分组 ID：%s", raw, strings.Join(matched, "、"))
	}
	return "", fmt.Errorf("分组不存在: %s", raw)
}

func resolveContainer(containers []desktopContainer, groupID, raw string) (desktopContainer, error) {
	raw = strings.TrimSpace(raw)
	for _, c := range containers {
		if c.ID == raw {
			if groupID != "" && c.GroupID != groupID {
				return desktopContainer{}, fmt.Errorf("收纳夹 %s 不属于分组 %s", c.ID, groupID)
			}
			return c, nil
		}
	}
	var matched []desktopContainer
	for _, c := range containers {
		if groupID != "" && c.GroupID != groupID {
			continue
		}
		if c.Name == raw {
			matched = append(matched, c)
		}
	}
	if len(matched) == 1 {
		return matched[0], nil
	}
	if len(matched) > 1 {
		ids := make([]string, 0, len(matched))
		for _, c := range matched {
			ids = append(ids, c.ID)
		}
		return desktopContainer{}, fmt.Errorf("收纳夹名称 %q 不唯一，请指定 --group 或改用收纳夹 ID：%s", raw, strings.Join(ids, "、"))
	}
	return desktopContainer{}, fmt.Errorf("收纳夹不存在: %s", raw)
}

func resolveItem(ws categoryWorkspace, groupID, raw string) (collectionItem, error) {
	raw = strings.TrimSpace(raw)
	for _, item := range ws.Items {
		if item.ID == raw {
			if groupID != "" && item.GroupID != groupID {
				return collectionItem{}, fmt.Errorf("收藏 %s 不在分组 %s", item.ID, groupID)
			}
			return item, nil
		}
	}
	var matched []collectionItem
	for _, item := range ws.Items {
		if groupID != "" && item.GroupID != groupID {
			continue
		}
		if item.Name == raw {
			matched = append(matched, item)
		}
	}
	if len(matched) == 1 {
		return matched[0], nil
	}
	if len(matched) > 1 {
		ids := make([]string, 0, len(matched))
		for _, item := range matched {
			ids = append(ids, item.ID)
		}
		return collectionItem{}, fmt.Errorf("收藏名称 %q 不唯一，请改用收藏 ID：%s", raw, strings.Join(ids, "、"))
	}
	return collectionItem{}, fmt.Errorf("找不到收藏: %s/%s", ws.ID, raw)
}

func resolveItemIDs(ws categoryWorkspace, groupID, raw string) ([]string, error) {
	tokens, err := splitCSV(raw)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(tokens))
	seen := map[string]bool{}
	for _, token := range tokens {
		item, err := resolveItem(ws, groupID, token)
		if err != nil {
			return nil, err
		}
		if seen[item.ID] {
			return nil, fmt.Errorf("列表中存在重复收藏: %s", item.ID)
		}
		seen[item.ID] = true
		ids = append(ids, item.ID)
	}
	return ids, nil
}

func allViewWorkspaces(doc collectionsDoc, includeAll bool) ([]categoryWorkspace, error) {
	ordered := orderedCategoryWorkspaces(doc)
	if !includeAll {
		return ordered, nil
	}
	allWs, err := buildAllCategoryWorkspace(doc)
	if err != nil {
		return nil, err
	}
	byID := map[string]categoryWorkspace{"all": allWs}
	for _, ws := range ordered {
		byID[ws.ID] = ws
	}
	out := make([]categoryWorkspace, 0, len(doc.CategoryOrder))
	for _, id := range doc.CategoryOrder {
		if ws, ok := byID[id]; ok {
			out = append(out, ws)
		}
	}
	return out, nil
}

func locateItemAcrossCategories(doc collectionsDoc, raw string) (categoryWorkspace, collectionItem, error) {
	if strings.HasPrefix(strings.TrimSpace(raw), "all-") {
		ws, err := buildAllCategoryWorkspace(doc)
		if err != nil {
			return categoryWorkspace{}, collectionItem{}, err
		}
		item, err := resolveItem(ws, "", raw)
		return ws, item, err
	}
	workspaces, err := allViewWorkspaces(doc, true)
	if err != nil {
		return categoryWorkspace{}, collectionItem{}, err
	}
	type hit struct {
		ws   categoryWorkspace
		item collectionItem
	}
	var hits []hit
	for _, ws := range workspaces {
		item, err := resolveItem(ws, "", raw)
		if err == nil {
			hits = append(hits, hit{ws: ws, item: item})
		}
	}
	if len(hits) == 1 {
		return hits[0].ws, hits[0].item, nil
	}
	if len(hits) > 1 {
		cats := make([]string, 0, len(hits))
		for _, h := range hits {
			cats = append(cats, h.ws.ID)
		}
		return categoryWorkspace{}, collectionItem{}, fmt.Errorf("收藏 %q 存在于多个分类（%s），请指定 --category", raw, strings.Join(cats, "、"))
	}
	return categoryWorkspace{}, collectionItem{}, fmt.Errorf("找不到收藏: %s", raw)
}

func locateContainerAcrossCategories(doc collectionsDoc, raw, rawGroup string) (categoryWorkspace, desktopContainer, error) {
	workspaces, err := allViewWorkspaces(doc, true)
	if err != nil {
		return categoryWorkspace{}, desktopContainer{}, err
	}
	type hit struct {
		ws        categoryWorkspace
		container desktopContainer
	}
	var hits []hit
	for _, ws := range workspaces {
		groupID := ""
		if rawGroup != "" {
			g, gErr := resolveGroupID(ws.Groups, rawGroup)
			if gErr != nil {
				continue
			}
			groupID = g
		}
		c, err := resolveContainer(ws.Containers, groupID, raw)
		if err == nil {
			hits = append(hits, hit{ws: ws, container: c})
		}
	}
	if len(hits) == 1 {
		return hits[0].ws, hits[0].container, nil
	}
	if len(hits) > 1 {
		cats := make([]string, 0, len(hits))
		for _, h := range hits {
			cats = append(cats, h.ws.ID)
		}
		return categoryWorkspace{}, desktopContainer{}, fmt.Errorf("收纳夹 %q 存在于多个分类（%s），请指定 --category", raw, strings.Join(cats, "、"))
	}
	return categoryWorkspace{}, desktopContainer{}, fmt.Errorf("收纳夹不存在: %s", raw)
}

func locateGroupAcrossWorkspaces(workspaces []categoryWorkspace, raw string) (categoryWorkspace, string, error) {
	type hit struct {
		ws      categoryWorkspace
		groupID string
	}
	var hits []hit
	for _, ws := range workspaces {
		id, err := resolveGroupID(ws.Groups, raw)
		if err == nil {
			hits = append(hits, hit{ws: ws, groupID: id})
		}
	}
	if len(hits) == 1 {
		return hits[0].ws, hits[0].groupID, nil
	}
	if len(hits) > 1 {
		cats := make([]string, 0, len(hits))
		for _, h := range hits {
			cats = append(cats, h.ws.ID)
		}
		return categoryWorkspace{}, "", fmt.Errorf("分组 %q 存在于多个分类（%s），请指定 --category", raw, strings.Join(cats, "、"))
	}
	return categoryWorkspace{}, "", fmt.Errorf("分组不存在: %s", raw)
}
