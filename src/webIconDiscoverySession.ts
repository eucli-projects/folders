import * as React from 'react'
import type { WebIconDiscoveryProgress, WebIconDiscoveryStatus } from './types'

export type WebIconDiscoverySession = {
  id: number
  abortController: AbortController
  found: number
  automatic: boolean
}

const IDLE_PROGRESS: WebIconDiscoveryProgress = {
  active: false,
  found: 0,
  status: 'idle',
  automatic: false,
}

export function useWebIconDiscoverySession() {
  const [progress, setProgress] = React.useState<WebIconDiscoveryProgress>(IDLE_PROGRESS)
  const seqRef = React.useRef(0)
  const currentRef = React.useRef<WebIconDiscoverySession | null>(null)

  const cancel = React.useCallback(() => {
    const session = currentRef.current
    currentRef.current = null
    session?.abortController.abort()
    setProgress(IDLE_PROGRESS)
    return Boolean(session)
  }, [])

  const start = React.useCallback((automatic = false) => {
    cancel()
    const session: WebIconDiscoverySession = {
      id: ++seqRef.current,
      abortController: new AbortController(),
      found: 0,
      automatic,
    }
    currentRef.current = session
    setProgress({ active: true, found: 0, status: 'loading', automatic })
    return session
  }, [cancel])

  const isCurrent = React.useCallback((session: WebIconDiscoverySession) => currentRef.current?.id === session.id, [])

  const reportCandidate = React.useCallback((session: WebIconDiscoverySession) => {
    if (!isCurrent(session)) return false
    session.found += 1
    setProgress({ active: true, found: session.found, status: 'loading', automatic: session.automatic })
    return true
  }, [isCurrent])

  const finish = React.useCallback((
    session: WebIconDiscoverySession,
    outcome?: { status?: WebIconDiscoveryStatus; message?: string },
  ) => {
    if (!isCurrent(session)) return false
    currentRef.current = null
    const status: WebIconDiscoveryStatus = outcome?.status ?? (session.found > 0 ? 'found' : 'idle')
    setProgress({
      active: false,
      found: session.found,
      status,
      automatic: session.automatic,
      message: outcome?.message,
    })
    return true
  }, [isCurrent])

  React.useEffect(() => () => { currentRef.current?.abortController.abort(); currentRef.current = null }, [])

  return { progress, cancel, finish, isCurrent, reportCandidate, start }
}
