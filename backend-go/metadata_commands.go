package main

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
)

// Missing provenance means an existing v10 item. Never assume that a domain-like
// legacy name is safe to replace without explicit confirmation.
const (
	webManual    = "manual"
	webDomain    = "domain"
	webPageTitle = "page"
)

type metadataPlan struct {
	CategoryID string         `json:"categoryId,omitempty"`
	ID         string         `json:"id"`
	URL        string         `json:"url"`
	Name       string         `json:"name"`
	Group      string         `json:"group"`
	Fields     metadataFields `json:"fields"`
	Ambiguous  bool           `json:"ambiguous"`
	Version    string         `json:"version"`
}

type metadataSelection struct {
	ID      string         `json:"id"`
	Version string         `json:"version"`
	Fields  metadataFields `json:"fields"`
}

type metadataRequest struct {
	CategoryID string              `json:"categoryId,omitempty"`
	Revision   uint64              `json:"revision"`
	ID         string              `json:"id"`
	Selection  []metadataSelection `json:"selection"`
}

func metadataCategoryID(raw string) string {
	if cat := normalizeCategoryID(raw); cat != "" {
		return cat
	}
	return "url"
}

func metadataItemKey(categoryID, id string) string {
	return metadataCategoryID(categoryID) + ":" + strings.TrimSpace(id)
}

func metadataVersion(item collectionItem) string {
	// Only metadata changes matter. Reordering the desktop must not invalidate a preview.
	data, _ := json.Marshal([]any{item.ID, item.Target.URL, item.CreatedAtMS, item.Name, item.Icon, item.WebNameSource, item.WebIconSource})
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

func oldDefaultName(item collectionItem) bool {
	u, err := url.Parse(item.Target.URL)
	if err != nil {
		return false
	}
	return strings.EqualFold(item.Name, u.Host) || strings.EqualFold(item.Name, strings.TrimPrefix(u.Hostname(), "www.")) || item.Name == item.Target.URL
}

func planWebItem(categoryID string, item collectionItem, group string, explicit bool) metadataPlan {
	legacy := item.WebNameSource == "" && oldDefaultName(item)
	return metadataPlan{
		CategoryID: categoryID,
		ID:         item.ID,
		URL:        item.Target.URL,
		Name:       item.Name,
		Group:      group,
		Version:    metadataVersion(item),
		Ambiguous:  legacy && !explicit,
		Fields: metadataFields{
			Title: explicit || legacy || item.WebNameSource == webDomain,
			Icon:  explicit || item.Icon == nil && item.WebIconSource != webManual,
		},
	}
}

func (svc *service) metadataRPC(method string, params json.RawMessage) (any, error) {
	q := &svc.metadata
	if q.ctx == nil || q.ctx.Err() != nil {
		return nil, errors.New("网页解析服务未运行")
	}
	if method == "collections.metadata.status" {
		return q.report(), nil
	}
	var req metadataRequest
	if err := json.Unmarshal(params, &req); err != nil {
		return nil, err
	}
	if method == "collections.metadata.dismiss" {
		return q.acknowledge(req.Revision), nil
	}
	doc, err := svc.readCollections()
	if err != nil {
		return nil, err
	}
	categoryID := metadataCategoryID(req.CategoryID)
	ws, _, err := workspaceByID(doc, categoryID)
	if err != nil {
		return nil, err
	}
	switch method {
	case "collections.metadata.preview":
		return q.preview(ws, req.ID)
	case "collections.metadata.start":
		return svc.scheduleSelection(ws, req)
	default:
		return nil, errors.New("未知网页信息操作")
	}
}

func (q *metadataQueue) preview(ws categoryWorkspace, id string) ([]metadataPlan, error) {
	groups := map[string]string{}
	for _, g := range ws.Groups {
		groups[g.ID] = g.Name
	}
	result := []metadataPlan{}
	for _, item := range ws.Items {
		if item.Target.Kind != "url" {
			continue
		}
		if id != "" && id != item.ID {
			continue
		}
		if q.statuses[metadataItemKey(ws.ID, item.ID)].State == "pending" {
			if id != "" {
				return nil, errors.New("该网址正在获取信息")
			}
			continue
		}
		plan := planWebItem(ws.ID, item, groups[item.GroupID], id != "")
		if !plan.Fields.empty() {
			result = append(result, plan)
		}
	}
	if id != "" && len(result) == 0 {
		return nil, errors.New("找不到该网址收藏")
	}
	return result, nil
}

func (svc *service) scheduleSelection(ws categoryWorkspace, req metadataRequest) ([]string, error) {
	plans, err := svc.metadata.preview(ws, req.ID)
	if err != nil {
		return nil, err
	}
	if len(req.Selection) == 0 {
		return nil, errors.New("请选择需要获取的内容")
	}
	byID := map[string]metadataPlan{}
	for _, p := range plans {
		byID[p.ID] = p
	}
	sources := map[string]collectionItem{}
	for _, item := range ws.Items {
		if item.Target.Kind == "url" {
			sources[item.ID] = item
		}
	}
	jobs := make([]metadataJob, 0, len(req.Selection))
	ids := make([]string, 0, len(req.Selection))
	for _, pick := range req.Selection {
		plan, ok := byID[pick.ID]
		if !ok || plan.Version != pick.Version {
			return nil, errors.New("收藏已变化或正在解析，请重新预览")
		}
		f := pick.Fields
		if f.empty() || f.Title && !plan.Fields.Title || f.Icon && !plan.Fields.Icon {
			return nil, errors.New("请勿覆盖受保护的名称或图标")
		}
		delete(byID, pick.ID)
		jobs = append(jobs, metadataJob{categoryID: ws.ID, original: sources[pick.ID], fields: f})
		ids = append(ids, pick.ID)
	}
	svc.metadata.beginReport(true, time.Now())
	for _, job := range jobs {
		svc.enqueueMetadata(job)
	}
	svc.runMetadata()
	svc.changes.publish()
	return ids, nil
}
