import { useEffect, useState } from 'react'
import { Link, useLoaderData, useNavigate, type LoaderFunctionArgs } from 'react-router'
import { ArrowLeft, Trash2 } from 'lucide-react'
import { Logo } from '../../../components/BrandIcons'
import { CopyButton } from '../../../components/CopyButton'
import { api, type Callback, type CallbackSummary, type Endpoint } from '../../../lib/api'
import { ago, bytes, prettyBody } from '../../../lib/format'
import '../../app/app.css'

// pollEvery is how often the page asks for callbacks newer than the newest
// it has.
const pollEvery = 2000

export async function load({ params }: LoaderFunctionArgs) {
  const [endpoint, { callbacks }] = await Promise.all([
    api<Endpoint>('GET', `/api/endpoints/${params.id}`),
    api<{ callbacks: CallbackSummary[] }>('GET', `/api/endpoints/${params.id}/callbacks`),
  ])
  return { endpoint, callbacks }
}

export default function Inspector() {
  const { endpoint, callbacks: initial } = useLoaderData<typeof load>()
  const navigate = useNavigate()
  const [callbacks, setCallbacks] = useState(initial)
  const [selected, setSelected] = useState<string | null>(initial[0]?.id ?? null)
  const base = `/api/endpoints/${endpoint.id}/callbacks`

  // Newest first: poll for anything after callbacks[0].
  const newest = callbacks[0]?.id
  useEffect(() => {
    const timer = setInterval(async () => {
      const q = newest ? `?after=${newest}` : ''
      const { callbacks: fresh } = await api<{ callbacks: CallbackSummary[] }>('GET', base + q).catch(() => ({
        callbacks: [],
      }))
      if (fresh.length === 0) return
      setCallbacks((cur) => [...fresh, ...cur].slice(0, 500))
      setSelected((cur) => cur ?? fresh[0].id)
    }, pollEvery)
    return () => clearInterval(timer)
  }, [base, newest])

  async function clearAll() {
    if (!confirm('Delete every request received by this endpoint?')) return
    await api('DELETE', base)
    setCallbacks([])
    setSelected(null)
  }

  async function deleteEndpoint() {
    if (!confirm('Delete this endpoint and its requests? Its URL stops working.')) return
    await api('DELETE', `/api/endpoints/${endpoint.id}`)
    navigate('/app', { replace: true })
  }

  // Public: anyone with the link sees this page. Only the owner gets the
  // buttons that change the endpoint.
  return (
    <>
      <header className="app-nav">
        <div className="container app-nav-inner">
          <Link to="/" className="brand" aria-label="callmeback home">
            <Logo width={26} height={26} aria-hidden="true" />
            callmeback
          </Link>
          {!endpoint.owner && (
            <Link to="/signin" className="btn btn-primary btn-sm nav-end">
              Get your own endpoint
            </Link>
          )}
        </div>
      </header>
      <main className="container app-main">
        {endpoint.owner && (
          <Link to="/app" className="btn btn-ghost back">
            <ArrowLeft size={16} aria-hidden="true" />
            Your endpoint
          </Link>
        )}
        <div className="page-head inspector-head">
          <div>
            <h1>{endpoint.name || 'Untitled endpoint'}</h1>
            <div className="url-row">
              <code className="endpoint-url">{endpoint.url}</code>
              <CopyButton text={endpoint.url} label="Copy URL" />
            </div>
          </div>
          {endpoint.owner && (
            <div className="endpoint-actions">
              <button type="button" className="btn btn-outline btn-sm" onClick={clearAll} disabled={!callbacks.length}>
                Clear requests
              </button>
              <button type="button" className="btn btn-danger btn-sm" onClick={deleteEndpoint}>
                <Trash2 size={16} aria-hidden="true" />
                Delete endpoint
              </button>
            </div>
          )}
        </div>

        {callbacks.length === 0 ? (
          <div className="card waiting">
            <p>
              <span className="pulse" aria-hidden="true" /> Waiting for the first request…
            </p>
            <p className="muted small">Send one to try it:</p>
            <pre className="code">{`curl -X POST ${endpoint.url} \\\n  -H 'Content-Type: application/json' \\\n  -d '{"hello":"world"}'`}</pre>
          </div>
        ) : (
          <div className="inspector">
            <ul className="card requests" aria-label="Received requests">
              {callbacks.map((cb) => (
                <li key={cb.id}>
                  <button
                    type="button"
                    className="request"
                    aria-pressed={cb.id === selected}
                    onClick={() => setSelected(cb.id)}
                  >
                    <span className={`method m-${cb.method.toLowerCase()}`}>{cb.method}</span>
                    <span className="request-path">
                      {cb.path}
                      {cb.query && `?${cb.query}`}
                    </span>
                    <span className="muted small">
                      {ago(cb.received_at)} · {bytes(cb.size)}
                    </span>
                  </button>
                </li>
              ))}
            </ul>
            {selected && <Detail key={selected} url={`${base}/${selected}`} />}
          </div>
        )}
      </main>
    </>
  )
}

function Detail({ url }: { url: string }) {
  const [cb, setCb] = useState<Callback | null>(null)
  const [failed, setFailed] = useState(false)
  useEffect(() => {
    api<Callback>('GET', url).then(setCb, () => setFailed(true))
  }, [url])

  if (failed) return <section className="card detail muted">This request is gone.</section>
  if (!cb)
    return (
      <section className="card detail muted" aria-busy="true">
        Loading…
      </section>
    )

  const headers = Object.entries(cb.headers).sort(([a], [b]) => a.localeCompare(b))
  return (
    <section className="card detail" aria-label="Request detail">
      <p className="detail-line">
        <span className={`method m-${cb.method.toLowerCase()}`}>{cb.method}</span>
        <code>
          {cb.path}
          {cb.query && `?${cb.query}`}
        </code>
      </p>
      <p className="muted small">
        {new Date(cb.received_at).toLocaleString()} · from {cb.remote_addr}
      </p>

      <h2>Headers</h2>
      <dl className="headers">
        {headers.map(([k, v]) => (
          <div key={k}>
            <dt>{k}</dt>
            <dd>{v.join(', ')}</dd>
          </div>
        ))}
      </dl>

      <h2>Body {cb.body_encoding === 'base64' && <span className="muted small">(binary, shown as base64)</span>}</h2>
      {cb.body ? (
        <pre className="code">{cb.body_encoding === 'utf8' ? prettyBody(cb.body, cb.content_type) : cb.body}</pre>
      ) : (
        <p className="muted small">Empty body.</p>
      )}
    </section>
  )
}
