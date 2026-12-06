import { Check, Copy } from 'lucide-react'
import { useEffect, useState } from 'react'

type Method = 'GET' | 'POST' | 'PUT' | 'DELETE'

type DemoRequest = {
  id: number
  method: Method
  query?: string
  contentType: string
  size: string
  headers: [string, string][]
  body: string
}

const SAMPLE_ID = '7f3c9a2e-4b1d-4e8a-9c6f-2d5b8e1a0f47'

const SAMPLES: Omit<DemoRequest, 'id'>[] = [
  {
    method: 'POST',
    contentType: 'application/json',
    size: '412 B',
    headers: [
      ['content-type', 'application/json'],
      ['user-agent', 'PaymentsHook/2.1'],
      ['x-signature', 't=1733500000,v1=9a1f…'],
    ],
    body: JSON.stringify(
      { event: 'payment.succeeded', id: 'pay_8Hx2', amount: 4990, currency: 'USD' },
      null,
      2,
    ),
  },
  {
    method: 'GET',
    query: '?code=4/0AY0e&state=xyz',
    contentType: '-',
    size: '0 B',
    headers: [
      ['user-agent', 'Mozilla/5.0'],
      ['referer', 'https://auth.example.com/'],
    ],
    body: '',
  },
  {
    method: 'POST',
    contentType: 'application/x-www-form-urlencoded',
    size: '96 B',
    headers: [
      ['content-type', 'application/x-www-form-urlencoded'],
      ['user-agent', 'SmsGateway/1.4'],
    ],
    body: 'MessageSid=SM12ab&MessageStatus=delivered&To=%2B15550100',
  },
  {
    method: 'PUT',
    contentType: 'application/json',
    size: '188 B',
    headers: [
      ['content-type', 'application/json'],
      ['authorization', 'Bearer ••••••••'],
    ],
    body: JSON.stringify({ order: 1042, status: 'shipped', carrier: 'ACME' }, null, 2),
  },
  {
    method: 'DELETE',
    query: '?id=sub_77',
    contentType: '-',
    size: '0 B',
    headers: [['user-agent', 'Billing-Service/3.0']],
    body: '',
  },
]

function usePrefersReducedMotion() {
  const [reduced, setReduced] = useState(
    () => typeof window !== 'undefined' && !!window.matchMedia?.('(prefers-reduced-motion: reduce)').matches,
  )
  useEffect(() => {
    const mq = window.matchMedia?.('(prefers-reduced-motion: reduce)')
    if (!mq) return
    const on = () => setReduced(mq.matches)
    mq.addEventListener('change', on)
    return () => mq.removeEventListener('change', on)
  }, [])
  return reduced
}

/** Highlights JSON keys/strings/numbers; falls back to plain text. */
function Body({ text }: { text: string }) {
  if (!text) return <span className="demo-empty">(empty body)</span>
  if (!text.trimStart().startsWith('{')) return <>{text}</>
  const parts = text.split(/("(?:[^"\\]|\\.)*"(?=\s*:)|"(?:[^"\\]|\\.)*"|-?\d+(?:\.\d+)?)/g)
  return (
    <>
      {parts.map((p, i) => {
        if (i % 2 === 0) return p
        const isKey = /^\s*:/.test(parts[i + 1] ?? '')
        const cls = p.startsWith('"') ? (isKey ? 'syn-key' : 'syn-str') : 'syn-num'
        return (
          <span key={i} className={cls}>
            {p}
          </span>
        )
      })}
    </>
  )
}

const ago = (s: number) => (s < 60 ? `${s}s ago` : `${Math.floor(s / 60)}m ago`)

export function InspectorDemo() {
  const reduced = usePrefersReducedMotion()
  const [items, setItems] = useState<(DemoRequest & { at: number })[]>(() =>
    SAMPLES.slice(0, 3).map((s, i) => ({ ...s, id: i, at: Date.now() - (i + 1) * 47_000 })),
  )
  const [selected, setSelected] = useState(0)
  const [now, setNow] = useState(() => Date.now())
  const [copied, setCopied] = useState(false)

  const origin = typeof window !== 'undefined' ? window.location.origin : 'https://callmeback.dev'
  const url = `${origin}/c/${SAMPLE_ID}`

  // Simulate new callbacks arriving (skipped under reduced motion).
  useEffect(() => {
    if (reduced) return
    let next = 3
    const t = setInterval(() => {
      const sample = SAMPLES[next % SAMPLES.length]
      const id = next++
      setItems((prev) => [{ ...sample, id, at: Date.now() }, ...prev].slice(0, 5))
      setSelected(id)
    }, 4200)
    return () => clearInterval(t)
  }, [reduced])

  useEffect(() => {
    const t = setInterval(() => setNow(Date.now()), 1000)
    return () => clearInterval(t)
  }, [])

  const current = items.find((r) => r.id === selected) ?? items[0]

  const copy = async () => {
    try {
      await navigator.clipboard.writeText(url)
      setCopied(true)
      setTimeout(() => setCopied(false), 1600)
    } catch {
      /* clipboard unavailable: ignore */
    }
  }

  return (
    <figure className="demo" aria-label="Example: requests captured by a callmeback endpoint">
      <div className="demo-bar">
        <span className="demo-dots" aria-hidden="true">
          <i />
          <i />
          <i />
        </span>
        <div className="demo-url">
          <span className="demo-live" aria-hidden="true" />
          <code title={url}>
            <span className="demo-url-host">{origin.replace(/^https?:\/\//, '')}</span>/c/{SAMPLE_ID}
          </code>
        </div>
        <button type="button" className="demo-copy" onClick={copy} aria-label={copied ? 'Copied' : 'Copy endpoint URL'}>
          {copied ? <Check size={16} aria-hidden="true" /> : <Copy size={16} aria-hidden="true" />}
        </button>
      </div>

      <div className="demo-body">
        <ul className="demo-list" aria-label="Received requests">
          {items.map((r) => (
            <li key={r.id} className="demo-item-enter">
              <button
                type="button"
                className="demo-item"
                aria-pressed={r.id === current?.id}
                onClick={() => setSelected(r.id)}
              >
                <span className={`method m-${r.method.toLowerCase()}`}>{r.method}</span>
                <span className="demo-item-meta">
                  <span className="demo-item-type">{r.contentType === '-' ? 'no body' : r.contentType.replace('application/', '')}</span>
                  <span className="demo-item-time">{ago(Math.max(0, Math.round((now - r.at) / 1000)))}</span>
                </span>
              </button>
            </li>
          ))}
        </ul>

        {current && (
          <div className="demo-detail" aria-live="polite">
            <div className="demo-detail-head">
              <span className={`method m-${current.method.toLowerCase()}`}>{current.method}</span>
              <code className="demo-path">
                /c/{SAMPLE_ID.slice(0, 8)}…{current.query ?? ''}
              </code>
              <span className="demo-size">{current.size}</span>
            </div>
            <p className="demo-label">Headers</p>
            <dl className="demo-headers">
              {current.headers.map(([k, v]) => (
                <div key={k}>
                  <dt>{k}</dt>
                  <dd>{v}</dd>
                </div>
              ))}
            </dl>
            <p className="demo-label">Body</p>
            <pre className="demo-pre">
              <Body text={current.body} />
            </pre>
          </div>
        )}
      </div>
    </figure>
  )
}
