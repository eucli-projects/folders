package main

import "sync"

// A slow/disconnected window never blocks a successful external write. One pending event is sufficient.
type collectionChanges struct{ subscribers sync.Map }

func (bus *collectionChanges) subscribe(writer *connectionWriter) func() {
	pending := make(chan struct{}, 1)
	done := make(chan struct{})
	bus.subscribers.Store(pending, struct{}{})
	go func() {
		for {
			select {
			case <-done:
				return
			case <-pending:
				if err := writer.writeJSON(map[string]string{"type": "event", "event": "collections.changed"}); err != nil {
					return
				}
			}
		}
	}()
	return func() { bus.subscribers.Delete(pending); close(done) }
}

func (bus *collectionChanges) publish() {
	bus.subscribers.Range(func(k, _ any) bool {
		select {
		case k.(chan struct{}) <- struct{}{}:
		default:
		}
		return true
	})
}
