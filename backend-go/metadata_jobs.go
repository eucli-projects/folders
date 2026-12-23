package main

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"
)

// Queue state is protected by svc.mu, just like collection writes. Fetching never holds it.
// Only the desktop service starts workers; offline data readers and migrations do not fetch URLs.
const metadataWorkers = 3
const metadataTimeLimit = 16 * time.Second

type metadataFields struct {
	Title bool `json:"title"`
	Icon  bool `json:"icon"`
}

func (f metadataFields) empty() bool { return !f.Title && !f.Icon }

type metadataJob struct {
	ctx        context.Context
	categoryID string
	original   collectionItem
	fields     metadataFields
}

type metadataStatus struct {
	CategoryID string         `json:"categoryId,omitempty"`
	ID         string         `json:"id"`
	Name       string         `json:"name"`
	State      string         `json:"state"`
	Detail     string         `json:"detail,omitempty"`
	Retry      metadataFields `json:"retry"`
}

type metadataQueue struct {
	revision       uint64
	manual         bool
	lastSubmission time.Time
	cancel         map[string]context.CancelFunc
	ctx            context.Context
	wg             sync.WaitGroup
	waiting        []metadataJob
	running        int
	statuses       map[string]metadataStatus
}

func (svc *service) startMetadata() func() {
	ctx, cancel := context.WithCancel(context.Background())
	q := &svc.metadata
	q.ctx = ctx
	q.cancel = make(map[string]context.CancelFunc)
	q.statuses = make(map[string]metadataStatus)
	return func() { cancel(); svc.mu.Lock(); q.waiting = nil; svc.mu.Unlock(); q.wg.Wait() }
}

func (svc *service) queueNewURL(categoryID string, item collectionItem) {
	if item.Target.Kind != "url" || svc.metadata.ctx == nil {
		return
	}
	categoryID = metadataCategoryID(categoryID)
	svc.forgetMetadata(categoryID, item.ID)
	fields := metadataFields{Title: item.WebNameSource == webDomain, Icon: item.Icon == nil && item.WebIconSource != webManual}
	if !fields.empty() {
		svc.metadata.beginReport(false, time.Now())
		svc.enqueueMetadata(metadataJob{categoryID: categoryID, original: item, fields: fields})
		svc.runMetadata()
		svc.changes.publish()
	}
}

func (svc *service) forgetMetadata(categoryID, id string) {
	q := &svc.metadata
	key := metadataItemKey(categoryID, id)
	if cancel := q.cancel[key]; cancel != nil {
		cancel()
		delete(q.cancel, key)
	}
	if q.discard(categoryID, id) {
		svc.changes.publish()
	}
}

func (svc *service) enqueueMetadata(job metadataJob) {
	q := &svc.metadata
	item := job.original
	categoryID := metadataCategoryID(job.categoryID)
	job.categoryID = categoryID
	key := metadataItemKey(categoryID, item.ID)
	job.ctx, q.cancel[key] = context.WithCancel(q.ctx)
	q.record(metadataStatus{CategoryID: categoryID, ID: item.ID, Name: item.Name, State: "pending"})
	q.waiting = append(q.waiting, job)
}

func (svc *service) runMetadata() {
	q := &svc.metadata
	for q.running < metadataWorkers && len(q.waiting) > 0 && q.ctx.Err() == nil {
		task := q.waiting[0]
		q.waiting[0] = metadataJob{}
		q.waiting = q.waiting[1:]
		if task.ctx.Err() != nil {
			continue
		}
		q.running++
		q.wg.Add(1)
		go svc.executeMetadata(task)
	}
}

func (svc *service) executeMetadata(job metadataJob) {
	q := &svc.metadata
	defer q.wg.Done()
	ctx, cancel := context.WithTimeout(job.ctx, metadataTimeLimit)
	defer cancel()
	result := resolveMetadata(ctx, job.original.Target.URL, job.fields)
	svc.mu.Lock()
	defer svc.mu.Unlock()
	q.running--
	if job.ctx.Err() != nil {
		svc.runMetadata()
		return
	}
	key := metadataItemKey(job.categoryID, job.original.ID)
	if stop := q.cancel[key]; stop != nil {
		stop()
		delete(q.cancel, key)
	}
	status := svc.applyMetadata(job, result)
	if status.State == "removed" {
		q.discard(job.categoryID, job.original.ID)
	} else {
		q.record(status)
	}
	svc.changes.publish()
	svc.runMetadata()
}

type metadataResult struct{ title, iconData, problem string }

func resolveMetadata(ctx context.Context, raw string, fields metadataFields) metadataResult {
	client := webIconHTTPClient(raw)
	defer client.CloseIdleConnections()
	page, err := loadWebPage(ctx, client, raw)
	var out metadataResult
	if err != nil {
		out.problem = "无法读取网页"
	}
	if fields.Title {
		out.title = page.title
	}
	if fields.Icon && page.url != nil {
		icons, iconErr := page.icons(ctx, client, true, nil)
		if iconErr != nil && ctx.Err() == nil {
			out.problem = "图标解析失败：" + iconErr.Error()
		}
		if len(icons.Candidates) > 0 {
			out.iconData = icons.Candidates[0].DataURL
		}
	}
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		out.problem = "网页解析超时"
	}
	return out
}

func (svc *service) applyMetadata(job metadataJob, result metadataResult) metadataStatus {
	old := job.original
	categoryID := metadataCategoryID(job.categoryID)
	status := metadataStatus{CategoryID: categoryID, ID: old.ID, Name: old.Name, State: "failed", Retry: job.fields}
	doc, err := svc.readCollections()
	if err != nil {
		status.Detail = "读取收藏失败：" + err.Error()
		return status
	}
	ws, wsIdx, err := workspaceByID(doc, categoryID)
	if err != nil {
		status.Detail = err.Error()
		return status
	}
	i := slices.IndexFunc(ws.Items, func(it collectionItem) bool { return it.ID == old.ID })
	if i < 0 {
		status.State = "removed"
		return status
	}
	item := &ws.Items[i]
	if item.Target.Kind != "url" || item.Target.URL != old.Target.URL || item.CreatedAtMS != old.CreatedAtMS {
		status.State = "skipped"
		status.Detail = "网址已更改，旧结果已忽略"
		status.Retry = metadataFields{}
		return status
	}
	saved := svc.mergeMetadata(item, job, result, &status)
	if saved {
		item.UpdatedAtMS = time.Now().UnixMilli()
		item.UpdatedAt = nowText()
		doc.Categories[wsIdx] = ws
		if err := svc.writeCollections(doc); err != nil {
			status.State = "failed"
			status.Detail = "保存失败：" + err.Error()
			status.Retry = job.fields
			return status
		}
	}
	status.Name = item.Name
	return status
}

func (svc *service) mergeMetadata(item *collectionItem, job metadataJob, result metadataResult, status *metadataStatus) bool {
	old := job.original
	var notes []string
	saved := false
	if job.fields.Title {
		switch {
		case item.Name != old.Name || item.WebNameSource != old.WebNameSource:
			status.Retry.Title = false
			notes = append(notes, "名称已改动，保留当前值")
		case result.title == "":
			notes = append(notes, "未取得标题")
		default:
			item.Name = result.title
			item.WebNameSource = webPageTitle
			status.Retry.Title = false
			saved = true
		}
	}
	if job.fields.Icon {
		switch {
		case !sameIcon(item.Icon, old.Icon) || item.WebIconSource != old.WebIconSource:
			status.Retry.Icon = false
			notes = append(notes, "图标已改动，保留当前值")
		case result.iconData == "":
			notes = append(notes, "未取得可用图标")
		default:
			asset, err := svc.importAsset("icon", "", result.iconData)
			if err != nil {
				notes = append(notes, fmt.Sprintf("图标保存失败：%v", err))
			} else {
				item.Icon = &desktopIcon{Kind: "image", AssetID: asset.ID}
				item.WebIconSource = webPageTitle
				status.Retry.Icon = false
				saved = true
			}
		}
	}
	if result.problem != "" && !status.Retry.empty() {
		notes = append(notes, result.problem)
	}
	status.Detail = strings.Join(notes, "；")
	switch {
	case len(notes) == 0:
		status.State = "done"
	case saved:
		status.State = "partial"
	case status.Retry.empty():
		status.State = "skipped"
	}
	return saved
}

func sameIcon(a, b *desktopIcon) bool { return a == b || a != nil && b != nil && *a == *b }
