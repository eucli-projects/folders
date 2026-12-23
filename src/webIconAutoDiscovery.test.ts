import { describe, expect, it } from 'vitest'
import { defaultIconCandidate } from './iconAppearanceModel'
import {
  isAutoDiscoverableWebUrl,
  shouldTriggerImmediateAutoDiscovery,
  stripWebIconCandidates,
} from './webIconAutoDiscovery'
import type { IconAppearanceState } from './types'

describe('webIconAutoDiscovery', () => {
  it('recognizes complete http/https URLs while ignoring partial hostnames and credentials', () => {
    expect(isAutoDiscoverableWebUrl('https://github.com')).toBe(true)
    expect(isAutoDiscoverableWebUrl('http://127.0.0.1:18766/form')).toBe(true)
    expect(isAutoDiscoverableWebUrl('http://localhost:3000/docs')).toBe(true)
    expect(isAutoDiscoverableWebUrl('https://[::1]:8080/')).toBe(true)

    expect(isAutoDiscoverableWebUrl('')).toBe(false)
    expect(isAutoDiscoverableWebUrl('https://g')).toBe(false)
    expect(isAutoDiscoverableWebUrl('https://example.c')).toBe(false)
    expect(isAutoDiscoverableWebUrl('ftp://example.com')).toBe(false)
    expect(isAutoDiscoverableWebUrl('https://user:pass@example.com')).toBe(false)
    expect(isAutoDiscoverableWebUrl('E:\\Projects\\Demo')).toBe(false)
  })

  it('triggers immediate discovery on paste/bulk fill and debounces single-char typing', () => {
    expect(shouldTriggerImmediateAutoDiscovery('', 'https://example.com')).toBe(true)
    expect(shouldTriggerImmediateAutoDiscovery('https://a.com', 'https://example.com/docs')).toBe(true)
    expect(shouldTriggerImmediateAutoDiscovery('https://example.co', 'https://example.com')).toBe(false)
    expect(shouldTriggerImmediateAutoDiscovery('https://example.com/a', 'https://example.com/ab')).toBe(false)
  })

  it('strips stale web-icon candidates while preserving manual colors and imported icons', () => {
    const withWebSelection: IconAppearanceState = {
      draftIcon: { kind: 'image', assetId: 'icons/web.png' },
      draftCandidateId: 'web-icon:abc123',
      candidates: [
        defaultIconCandidate,
        { id: 'web-icon:abc123', label: 'Favicon', icon: { kind: 'image', assetId: 'icons/web.png' } },
        { id: 'image-icon:icons/manual.png', label: '导入图片', icon: { kind: 'image', assetId: 'icons/manual.png' } },
      ],
    }
    const strippedWeb = stripWebIconCandidates(withWebSelection)
    expect(strippedWeb.draftIcon).toBeNull()
    expect(strippedWeb.draftCandidateId).toBeUndefined()
    expect(strippedWeb.candidates.map(candidate => candidate.id)).toEqual([
      defaultIconCandidate.id,
      'image-icon:icons/manual.png',
    ])

    const withManualColor: IconAppearanceState = {
      draftIcon: { kind: 'color', color: '#8FA99B' },
      candidates: [
        defaultIconCandidate,
        { id: 'web-icon:abc123', label: 'Favicon', icon: { kind: 'image', assetId: 'icons/web.png' } },
      ],
    }
    const strippedManual = stripWebIconCandidates(withManualColor)
    expect(strippedManual.draftIcon).toEqual({ kind: 'color', color: '#8FA99B' })
    expect(strippedManual.candidates.map(candidate => candidate.id)).toEqual([defaultIconCandidate.id])
  })
})
