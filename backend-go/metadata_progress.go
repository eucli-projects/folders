package main

import (
	"sort"
	"time"
)

// A completion belongs to the still-visible batch. A burst may contain URLs
// whose HTTP responses arrive before the next paste reaches the backend.
const metadataBurstWindow = 1500 * time.Millisecond

type metadataReport struct {
	Revision uint64           `json:"revision"`
	Manual   bool             `json:"manual"`
	Rows     []metadataStatus `json:"rows"`
}

// All operations on this in-memory report run under svc.mu. Revision guards the
// interval between rendering a result and acknowledging it from a fading toast.
func (q *metadataQueue) beginReport(manual bool, now time.Time) {
	if len(q.cancel) == 0 && (manual || q.manual || now.Sub(q.lastSubmission) > metadataBurstWindow) {
		clear(q.statuses)
	}
	q.manual = manual
	q.lastSubmission = now
}

func (q *metadataQueue) record(state metadataStatus) {
	state.CategoryID = metadataCategoryID(state.CategoryID)
	q.statuses[metadataItemKey(state.CategoryID, state.ID)] = state
	q.revision++
}

func (q *metadataQueue) discard(categoryID, id string) bool {
	key := metadataItemKey(categoryID, id)
	if _, ok := q.statuses[key]; !ok {
		return false
	}
	delete(q.statuses, key)
	q.revision++
	return true
}

func (q *metadataQueue) report() metadataReport {
	rows := make([]metadataStatus, 0, len(q.statuses))
	for _, state := range q.statuses {
		rows = append(rows, state)
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].CategoryID != rows[j].CategoryID {
			return rows[i].CategoryID < rows[j].CategoryID
		}
		return rows[i].ID < rows[j].ID
	})
	return metadataReport{Revision: q.revision, Manual: q.manual, Rows: rows}
}

func (q *metadataQueue) acknowledge(revision uint64) bool {
	if revision != q.revision || len(q.cancel) != 0 || len(q.statuses) == 0 {
		return false
	}
	clear(q.statuses)
	q.revision++
	return true
}
