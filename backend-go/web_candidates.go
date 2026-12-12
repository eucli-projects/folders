package main

import (
	"context"
	"net/http"
	"strings"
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
	for split < len(sorted) && sorted[split].Priority < priorityManifest {
		split++
	}
	if err := result.collect(ctx, client, sorted[:split], seen, auto, onCandidate); err != nil {
		return result, err
	}
	if (auto && len(result.Candidates) > 0) || len(result.Candidates) >= maxWebIconCandidates {
		return result, nil
	}
	rest := sorted[split:]
	if page.manifest != "" {
		nested, cancel := context.WithTimeout(ctx, 3*time.Second)
		manifest, warnings := discoverWebManifestIconRefs(nested, client, page.manifest, len(refs))
		cancel()
		result.Warnings = append(result.Warnings, warnings...)
		rest = normalizeWebIconRefs(append(rest, manifest...))
	}
	err := result.collect(ctx, client, rest, seen, auto, onCandidate)
	result.Warnings = limitStrings(result.Warnings, 8)
	return result, err
}

func (result *webIconDiscoveryResult) collect(ctx context.Context, client *http.Client, refs []webIconRef, seen map[string]bool, auto bool, onCandidate webIconCandidateHandler) error {
	for _, ref := range refs {
		if auto && ref.Priority > priorityLogo {
			continue
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		address := normalizedWebIconRefKey(ref.URL)
		if seen[address] {
			continue
		}
		seen[address] = true
		sub, cancel := context.WithTimeout(ctx, 3*time.Second)
		candidate, hash, err := fetchWebIconCandidate(sub, client, ref)
		cancel()
		if err != nil {
			result.Warnings = append(result.Warnings, ref.Label+" 获取失败")
			continue
		}
		if seen[hash] {
			continue
		}
		seen[hash] = true
		if onCandidate != nil {
			candidate, err = onCandidate(candidate)
			if err != nil {
				return err
			}
		}
		result.Candidates = append(result.Candidates, candidate)
		if auto || len(result.Candidates) >= maxWebIconCandidates {
			return nil
		}
	}
	return ctx.Err()
}
