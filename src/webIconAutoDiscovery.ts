import type { IconAppearanceState } from './types'

const IPV4_PATTERN = /^\d{1,3}(?:\.\d{1,3}){3}$/
const TLD_LABEL_PATTERN = /^[a-zA-Z]{2,}$/

export function isAutoDiscoverableWebUrl(raw: string): boolean {
  const trimmed = raw.trim()
  if (!trimmed || !/^https?:\/\//i.test(trimmed)) return false
  let parsed: URL
  try {
    parsed = new URL(trimmed)
  } catch {
    return false
  }
  if (parsed.protocol !== 'http:' && parsed.protocol !== 'https:') return false
  if (parsed.username || parsed.password) return false
  const host = parsed.hostname.toLowerCase()
  if (!host) return false
  if (host === 'localhost' || host.startsWith('[') || IPV4_PATTERN.test(host)) return true
  const labels = host.split('.').filter(Boolean)
  if (labels.length < 2) return false
  return TLD_LABEL_PATTERN.test(labels[labels.length - 1] || '')
}

export function shouldTriggerImmediateAutoDiscovery(previousTarget: string, nextTarget: string): boolean {
  const prev = previousTarget.trim()
  const next = nextTarget.trim()
  if (!prev) return true
  return Math.abs(next.length - prev.length) > 2
}

export function stripWebIconCandidates(icon: IconAppearanceState): IconAppearanceState {
  const candidates = icon.candidates.filter(candidate => !candidate.id.startsWith('web-icon:'))
  const draftWasWebCandidate = Boolean(icon.draftCandidateId?.startsWith('web-icon:'))
  if (!draftWasWebCandidate) {
    if (candidates.length === icon.candidates.length) return icon
    return { ...icon, candidates }
  }
  return {
    draftIcon: null,
    draftCandidateId: undefined,
    draftDataUrl: undefined,
    candidates,
  }
}
