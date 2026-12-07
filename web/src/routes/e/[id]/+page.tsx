import { useEffect, useState } from 'react'
import { Link, useLoaderData, useNavigate, type LoaderFunctionArgs } from 'react-router'
import { ArrowLeft, Braces, Trash2 } from 'lucide-react'
import { Logo } from '../../../components/BrandIcons'
import { ConfirmDialog } from '../../../components/Dialog'
import { CopyButton } from '../../../components/CopyButton'
import { LanguageSwitch } from '../../../components/LanguageSwitch'
import { api, captureUrl, type Callback, type CallbackSummary, type Endpoint } from '../../../lib/api'
import { ago, bytes, prettyBody } from '../../../lib/format'
import { getLocale, m } from '../../../lib/i18n'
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
  const url = captureUrl(endpoint.id)

  // Newest first: poll for anything after callbacks[0].
  const newest = callbacks[0]?.id
  useEffect(() => {
    const timer = setInterval(async () => {
      const q = newest ? `?after=${newest}` : ''
      const { callbacks: fresh } = await api<{ callbacks: CallbackSummary[] }>('GET', base + q).catch(() => ({
        callbacks: [],
      }))
      if (fresh.length === 0) return
      // The server keeps only the newest endpoint.keep: older rows are gone,
      // so showing them would only lead to "request gone".
      setCallbacks((cur) => [...fresh, ...cur].slice(0, endpoint.keep))
      setSelected((cur) => cur ?? fresh[0].id)
    }, pollEvery)
    return () => clearInterval(timer)
  }, [base, newest, endpoint.keep])

  // Which confirmation is open, if any.
  const [asking, setAsking] = useState<'clear' | 'delete' | null>(null)

  async function clearAll() {
    await api('DELETE', base)
    setCallbacks([])
    setSelected(null)
  }

  async function deleteEndpoint() {
    await api('DELETE', `/api/endpoints/${endpoint.id}`)
    navigate('/app', { replace: true })
  }

  // Public: anyone with the link sees this page. Only the owner gets the
  // buttons that change the endpoint.
  return (
    <>
      <header className="app-nav">
        <div className="container app-nav-inner">
          <Link to="/" className="brand" aria-label={m.brand_home()}>
            <Logo width={26} height={26} aria-hidden="true" />
            <span>callmeback</span>
          </Link>
          <div className="nav-end app-nav-actions">
            <LanguageSwitch />
            {!endpoint.owner && (
              <Link to="/signin" className="btn btn-primary btn-sm">
                {m.get_your_own_endpoint()}
              </Link>
            )}
          </div>
        </div>
      </header>
      <main className="container app-main">
        {endpoint.owner && (
          <Link to="/app" className="btn btn-ghost back">
            <ArrowLeft size={16} aria-hidden="true" />
            {m.your_endpoint()}
          </Link>
        )}
        <div className="page-head inspector-head">
          <div>
            <h1>{endpoint.name || m.untitled_endpoint()}</h1>
            <div className="url-row">
              <code className="endpoint-url">{url}</code>
              <CopyButton text={url} label={m.copy_url()} />
            </div>
          </div>
          {endpoint.owner && (
            <div className="endpoint-actions">
              <button type="button" className="btn btn-outline btn-sm" onClick={() => setAsking('clear')} disabled={!callbacks.length}>
                {m.clear_requests()}
              </button>
              <button type="button" className="btn btn-danger btn-sm" onClick={() => setAsking('delete')}>
                <Trash2 size={16} aria-hidden="true" />
                {m.delete_endpoint()}
              </button>
            </div>
          )}
        </div>
        <ConfirmDialog
          open={asking === 'clear'}
          title={m.clear_requests()}
          confirmLabel={m.clear_requests()}
          danger
          onConfirm={clearAll}
          onClose={() => setAsking(null)}
        >
          {m.confirm_clear()}
        </ConfirmDialog>
        <ConfirmDialog
          open={asking === 'delete'}
          title={m.delete_endpoint()}
          confirmLabel={m.delete_endpoint()}
          danger
          onConfirm={deleteEndpoint}
          onClose={() => setAsking(null)}
        >
          {m.confirm_delete()}
        </ConfirmDialog>

        {callbacks.length === 0 ? (
          <div className="card waiting">
            <p>
              <span className="pulse" aria-hidden="true" /> {m.waiting()}
            </p>
            <p className="muted small">{m.send_one()}</p>
            <pre className="code">{`curl -X POST ${url} \\\n  -H 'Content-Type: application/json' \\\n  -d '{"hello":"world"}'`}</pre>
          </div>
        ) : (
          <div className="inspector">
            <ul className="card requests" aria-label={m.received_requests()}>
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

  if (failed) return <section className="card detail muted">{m.request_gone()}</section>
  if (!cb)
    return (
      <section className="card detail muted" aria-busy="true">
        {m.loading()}
      </section>
    )

  const headers = Object.entries(cb.headers).sort(([a], [b]) => a.localeCompare(b))
  return (
    <section className="card detail" aria-label={m.request_detail()}>
      <p className="detail-line">
        <span className={`method m-${cb.method.toLowerCase()}`}>{cb.method}</span>
        <code>
          {cb.path}
          {cb.query && `?${cb.query}`}
        </code>
      </p>
      <p className="muted small">
        {m.received_from({ time: new Date(cb.received_at).toLocaleString(getLocale()), addr: cb.remote_addr })}
      </p>

      <h2>{m.headers()}</h2>
      <dl className="headers">
        {headers.map(([k, v]) => (
          <div key={k}>
            <dt>{k}</dt>
            <dd>{v.join(', ')}</dd>
          </div>
        ))}
      </dl>

      <h2>
        {m.body()} {cb.body_encoding === 'base64' && <span className="muted small">{m.body_binary()}</span>}
      </h2>
      {cb.body ? (
        <Body body={cb.body} pretty={cb.body_encoding === 'utf8' ? prettyBody(cb.body, cb.content_type) : cb.body} />
      ) : (
        <p className="muted small">{m.empty_body()}</p>
      )}
    </section>
  )
}

/**
 * The body as it arrived, with Format and Copy floating in its top-right
 * corner. Copy always takes the formatted text; Format only shows when
 * formatting changes something (JSON).
 */
function Body({ body, pretty }: { body: string; pretty: string }) {
  const [formatted, setFormatted] = useState(false)
  const canFormat = pretty !== body
  return (
    <div className="code-block">
      <pre className="code">
        {/* Takes the buttons' place, so the first lines wrap around them. */}
        <span className={`code-tools-space${canFormat ? ' two' : ''}`} aria-hidden="true" />
        {formatted ? pretty : body}
      </pre>
      <div className="code-tools">
        {canFormat && (
          <button
            type="button"
            className="btn btn-icon"
            aria-pressed={formatted}
            aria-label={m.format()}
            title={m.format()}
            onClick={() => setFormatted((f) => !f)}
          >
            <Braces size={16} aria-hidden="true" />
          </button>
        )}
        <CopyButton text={pretty} iconOnly />
      </div>
    </div>
  )
}
