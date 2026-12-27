package main

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"time"
)

// Source identity takes precedence over resolution or download speed.
const (
	priorityFavicon = iota
	priorityRoot
	priorityRootPNG
	priorityApple
	priorityManifest
	priorityLogo
	priorityExtra
	priorityGuess
	priorityAvatar
)

const (
	webIconFetchWorkers       = 4
	webManifestAcquireTimeout = 3 * time.Second
	webIconCandidateTimeout   = 3 * time.Second
)

type webIconFetchOutcome struct {
	ref       webIconRef
	candidate webIconCandidate
	hash      string
	err       error
}

func webIconQuality(ref webIconRef) int {
	if strings.EqualFold(ref.Sizes, "any") || strings.EqualFold(ref.MediaType, "image/svg+xml") || strings.HasSuffix(strings.ToLower(pathFromURL(ref.URL)), ".svg") {
		return 1024
	}
	return min(maxDeclaredIconSize(ref.Sizes), 512)
}

// Try the tab icons before even downloading a manifest. Automatic mode stops at the
// first verified image. Manual discovery streams the full deduplicated selection.
func (page webPage) icons(ctx context.Context, client *http.Client, auto bool, onCandidate webIconCandidateHandler) (webIconDiscoveryResult, error) {
	result := webIconDiscoveryResult{URL: page.url.String()}
	refs := append(page.refs, conventionalWebIconRefs(page.url, len(page.refs))...)
	if !auto {
		refs = append(refs, commonLogoPathRefs(page.url, len(refs))...)
	}
	seen := map[string]bool{}
	sorted := normalizeWebIconRefs(refs)
	split := 0
	for split < len(sorted) && sorted[split].Priority < priorityApple {
		split++
	}
	if err := result.collect(ctx, client, sorted[:split], seen, auto, true, onCandidate); err != nil {
		return result, err
	}
	if (auto && len(result.Candidates) > 0) || len(result.Candidates) >= maxWebIconCandidates {
		return result, nil
	}
	rest := sorted[split:]
	if page.manifest != "" {
		nested, cancel := context.WithTimeout(ctx, webManifestAcquireTimeout)
		manifest, warnings := discoverWebManifestIconRefs(nested, client, page.manifest, len(refs))
		cancel()
		result.Warnings = append(result.Warnings, warnings...)
		rest = normalizeWebIconRefs(append(rest, manifest...))
	}
	err := result.collect(ctx, client, rest, seen, auto, false, onCandidate)
	result.Warnings = limitStrings(result.Warnings, 8)
	return result, err
}

func filterPendingWebIconRefs(refs []webIconRef, seen map[string]bool, auto bool) []webIconRef {
	pending := make([]webIconRef, 0, len(refs))
	for _, ref := range refs {
		if auto && ref.Priority > priorityLogo {
			continue
		}
		address := normalizedWebIconRefKey(ref.URL)
		if address == "" || seen[address] {
			continue
		}
		seen[address] = true
		pending = append(pending, ref)
	}
	return pending
}

func fetchWebIconWithTimeout(ctx context.Context, client *http.Client, ref webIconRef) webIconFetchOutcome {
	sub, cancel := context.WithTimeout(ctx, webIconCandidateTimeout)
	candidate, hash, err := fetchWebIconCandidate(sub, client, ref)
	cancel()
	return webIconFetchOutcome{ref: ref, candidate: candidate, hash: hash, err: err}
}

func (result *webIconDiscoveryResult) recordOutcome(ctx context.Context, outcome webIconFetchOutcome, seen map[string]bool, onCandidate webIconCandidateHandler) (bool, error) {
	if outcome.err != nil {
		if ctx.Err() == nil {
			result.Warnings = append(result.Warnings, outcome.ref.Label+" 获取失败")
		}
		return false, nil
	}
	if seen[outcome.hash] {
		return false, nil
	}
	seen[outcome.hash] = true
	candidate := outcome.candidate
	if onCandidate != nil {
		var err error
		candidate, err = onCandidate(candidate)
		if err != nil {
			return false, err
		}
	}
	result.Candidates = append(result.Candidates, candidate)
	return true, nil
}

func (result *webIconDiscoveryResult) collect(ctx context.Context, client *http.Client, refs []webIconRef, seen map[string]bool, auto bool, ordered bool, onCandidate webIconCandidateHandler) error {
	pending := filterPendingWebIconRefs(refs, seen, auto)
	if len(pending) == 0 {
		return ctx.Err()
	}
	if auto {
		return result.collectAuto(ctx, client, pending, seen, onCandidate)
	}
	if ordered {
		return result.collectOrdered(ctx, client, pending, seen, onCandidate)
	}
	return result.collectConcurrent(ctx, client, pending, seen, onCandidate)
}

func (result *webIconDiscoveryResult) collectAuto(ctx context.Context, client *http.Client, pending []webIconRef, seen map[string]bool, onCandidate webIconCandidateHandler) error {
	for start := 0; start < len(pending); start += webIconFetchWorkers {
		if err := ctx.Err(); err != nil {
			return err
		}
		end := min(start+webIconFetchWorkers, len(pending))
		chunk := pending[start:end]
		outcomes := make([]webIconFetchOutcome, len(chunk))
		var wg sync.WaitGroup
		for i, ref := range chunk {
			wg.Add(1)
			go func(index int, target webIconRef) {
				defer wg.Done()
				outcomes[index] = fetchWebIconWithTimeout(ctx, client, target)
			}(i, ref)
		}
		wg.Wait()
		for _, outcome := range outcomes {
			added, err := result.recordOutcome(ctx, outcome, seen, onCandidate)
			if err != nil {
				return err
			}
			if added {
				return nil
			}
		}
	}
	return ctx.Err()
}

func (result *webIconDiscoveryResult) collectOrdered(ctx context.Context, client *http.Client, pending []webIconRef, seen map[string]bool, onCandidate webIconCandidateHandler) error {
	phaseCtx, phaseCancel := context.WithCancel(ctx)
	outcomes := make([]webIconFetchOutcome, len(pending))
	done := make([]chan struct{}, len(pending))
	for i := range done {
		done[i] = make(chan struct{})
	}
	sem := make(chan struct{}, min(webIconFetchWorkers, len(pending)))
	var wg sync.WaitGroup
	defer func() {
		phaseCancel()
		wg.Wait()
	}()
	for i, ref := range pending {
		wg.Add(1)
		go func(index int, target webIconRef) {
			defer wg.Done()
			defer close(done[index])
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-phaseCtx.Done():
				outcomes[index] = webIconFetchOutcome{ref: target, err: phaseCtx.Err()}
				return
			}
			outcomes[index] = fetchWebIconWithTimeout(phaseCtx, client, target)
		}(i, ref)
	}
	for i := range pending {
		<-done[i]
		if _, err := result.recordOutcome(ctx, outcomes[i], seen, onCandidate); err != nil {
			return err
		}
		if len(result.Candidates) >= maxWebIconCandidates {
			return nil
		}
	}
	return ctx.Err()
}

func (result *webIconDiscoveryResult) collectConcurrent(ctx context.Context, client *http.Client, pending []webIconRef, seen map[string]bool, onCandidate webIconCandidateHandler) error {
	phaseCtx, phaseCancel := context.WithCancel(ctx)
	defer phaseCancel()

	workers := min(webIconFetchWorkers, len(pending))
	jobs := make(chan webIconRef, len(pending))
	outcomes := make(chan webIconFetchOutcome, len(pending))
	for _, ref := range pending {
		jobs <- ref
	}
	close(jobs)

	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for ref := range jobs {
				if phaseCtx.Err() != nil {
					return
				}
				outcomes <- fetchWebIconWithTimeout(phaseCtx, client, ref)
			}
		}()
	}
	go func() {
		wg.Wait()
		close(outcomes)
	}()

	var callbackErr error
	for outcome := range outcomes {
		if callbackErr != nil || len(result.Candidates) >= maxWebIconCandidates {
			continue
		}
		if _, err := result.recordOutcome(ctx, outcome, seen, onCandidate); err != nil {
			callbackErr = err
			phaseCancel()
			continue
		}
		if len(result.Candidates) >= maxWebIconCandidates {
			phaseCancel()
		}
	}
	if callbackErr != nil {
		return callbackErr
	}
	return ctx.Err()
}
