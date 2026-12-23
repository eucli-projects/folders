package main

import (
	"context"
	"testing"
	"time"
)

func TestReportRetainsFinishedURLsUntilAcknowledged(t *testing.T) {
	svc := metadataService(t)
	q := &svc.metadata
	start := time.Unix(1000, 0)
	q.beginReport(false, start)
	q.record(metadataStatus{ID: "one", State: "pending"})
	q.record(metadataStatus{ID: "one", State: "done"})
	stale := q.report()
	q.beginReport(false, start.Add(250*time.Millisecond))
	q.record(metadataStatus{CategoryID: "url", ID: "two", State: "pending"})
	q.cancel[metadataItemKey("url", "two")] = context.CancelFunc(func() {})
	current := q.report()
	if len(current.Rows) != 2 || current.Rows[0].State != "done" || current.Rows[1].State != "pending" {
		t.Fatal(current)
	}
	if q.acknowledge(current.Revision) {
		t.Fatal("cleared active batch")
	}
	delete(q.cancel, metadataItemKey("url", "two"))
	q.record(metadataStatus{CategoryID: "url", ID: "two", State: "partial"})
	if q.acknowledge(stale.Revision) || len(q.report().Rows) != 2 {
		t.Fatal("stale toast cleared a new result")
	}
	if !q.acknowledge(q.report().Revision) || len(q.report().Rows) != 0 {
		t.Fatal("completed report not cleared")
	}
}

func TestReportSeparatesRetryAndLaterPastes(t *testing.T) {
	svc := metadataService(t)
	q := &svc.metadata
	now := time.Unix(1000, 0)
	q.beginReport(false, now)
	q.record(metadataStatus{ID: "old", State: "failed"})
	q.beginReport(true, now)
	q.record(metadataStatus{ID: "retry", State: "done"})
	if r := q.report(); len(r.Rows) != 1 || !r.Manual || r.Rows[0].ID != "retry" {
		t.Fatal(r)
	}
	q.beginReport(false, now)
	q.record(metadataStatus{ID: "fresh", State: "done"})
	if r := q.report(); len(r.Rows) != 1 || r.Manual || r.Rows[0].ID != "fresh" {
		t.Fatal(r)
	}
	q.beginReport(false, now.Add(2*metadataBurstWindow))
	q.record(metadataStatus{ID: "later", State: "done"})
	if r := q.report(); len(r.Rows) != 1 || r.Rows[0].ID != "later" {
		t.Fatal(r)
	}
}

func TestAutoMetadataTerminalIsObservable(t *testing.T) {
	site := metadataFixture(t, nil, nil)
	svc := metadataService(t)
	addWeb(t, svc, "auto", site.URL+"/doc", "", nil)
	waitMetadata(t, svc)
	result, err := metadataCall(svc, "collections.metadata.status", metadataRequest{})
	if err != nil {
		t.Fatal(err)
	}
	report := result.(metadataReport)
	if len(report.Rows) != 1 || report.Rows[0].State != "done" || report.Rows[0].Name != "示例文章 /doc" {
		t.Fatal(report)
	}
	ack, err := metadataCall(svc, "collections.metadata.dismiss", metadataRequest{Revision: report.Revision})
	if err != nil || ack != true {
		t.Fatal(ack, err)
	}
}

func TestCancelLastItemNotifiesProgressReader(t *testing.T) {
	svc := metadataService(t)
	changed := make(chan struct{}, 1)
	svc.changes.subscribers.Store(changed, struct{}{})
	defer svc.changes.subscribers.Delete(changed)
	svc.metadata.record(metadataStatus{CategoryID: "url", ID: "cancel", State: "pending"})
	svc.forgetMetadata("url", "cancel")
	select {
	case <-changed:
	default:
		t.Fatal("last task canceled without notifying UI")
	}
	if len(svc.metadata.report().Rows) != 0 {
		t.Fatal("canceled task still visible")
	}
}
