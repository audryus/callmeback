import { useEffect, useState } from 'react'
import { api } from './api'

// Browser delivery: a callback whose URL is on the user's own machine
// (localhost) can't be reached by our server, so the open app sends it.
// The server builds each request and decides what follows each attempt
// (http/browser.go); this only sends and reports.

/** How often the app asks for queued localhost requests. */
const claimEvery = 2000
/** One attempt's limit, as the server's own (forward.attemptTimeout). */
const attemptTimeout = 10_000
/** The longest response body kept, as the server's (MaxAttemptResponseBody). */
const maxResponseBody = 1024

type BrowserRequest = {
  id: string
  method: string
  url: string
  headers: [string, string][]
  body: string // base64
}

type Report = { status_code: number; error: string; response_body: string; duration_ms: number }

/**
 * Sends the signed-in user's queued localhost callbacks while the app is
 * open, and returns how many requests this tab has sent.
 */
export function useBrowserDelivery(): number {
  const [sent, setSent] = useState(0)
  useEffect(() => {
    let stopped = false
    let timer: ReturnType<typeof setTimeout>
    async function tick() {
      try {
        const data = await api<{ deliveries?: BrowserRequest[] } | null>('POST', '/api/deliveries/claim')
        for (const d of data?.deliveries ?? []) {
          if (stopped) return
          const report = await send(d)
          await api('POST', `/api/deliveries/${d.id}/attempts`, report)
          setSent((n) => n + 1)
        }
      } catch {
        // The server is unreachable or the session ended: try again later.
        // What was claimed comes back to the queue when its lease ends.
      }
      if (!stopped) timer = setTimeout(tick, claimEvery)
    }
    tick()
    return () => {
      stopped = true
      clearTimeout(timer)
    }
  }, [])
  return sent
}

/** Sends d once and says what happened, in the words the server keeps. */
async function send(d: BrowserRequest): Promise<Report> {
  const headers = new Headers()
  for (const [name, value] of d.headers) {
    // A header browsers don't let pages set (Host, Cookie…) is dropped by
    // fetch; one with a value it refuses would stop the request.
    try {
      headers.append(name, value)
    } catch {
      /* skipped */
    }
  }
  const body = d.method === 'GET' || d.method === 'HEAD' ? undefined : decode(d.body)
  const start = performance.now()
  const took = () => Math.round(performance.now() - start)
  try {
    const res = await fetch(d.url, {
      method: d.method,
      headers,
      body,
      mode: 'cors',
      credentials: 'omit',
      redirect: 'manual',
      signal: AbortSignal.timeout(attemptTimeout),
    })
    if (res.type === 'opaqueredirect') {
      return { status_code: 0, error: 'answered with a redirect, which is not followed', response_body: '', duration_ms: took() }
    }
    const text = await res.text().catch(() => '')
    return { status_code: res.status, error: '', response_body: text.slice(0, maxResponseBody), duration_ms: took() }
  } catch (err) {
    const timedOut = err instanceof DOMException && err.name === 'TimeoutError'
    return {
      status_code: 0,
      error: timedOut
        ? 'timed out'
        : `no answer the browser could read: the server is not running, or it does not allow CORS from ${location.origin}`,
      response_body: '',
      duration_ms: took(),
    }
  }
}

function decode(b64: string): Uint8Array<ArrayBuffer> {
  const bin = atob(b64)
  const bytes = new Uint8Array(bin.length)
  for (let i = 0; i < bin.length; i++) bytes[i] = bin.charCodeAt(i)
  return bytes
}
