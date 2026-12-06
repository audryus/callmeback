import { useState, type FormEvent } from 'react'
import { Link, useLoaderData, useNavigate } from 'react-router'
import { ArrowRight, KeyRound, Plus, X } from 'lucide-react'
import { Alert } from '../../../components/Alert'
import { api, errorMessage, type Endpoint, type Forward } from '../../../lib/api'
import { m } from '../../../lib/i18n'

// The Go side's limits (forward.go).
const maxHeaders = 10
const defaultIdempotencyHeader = 'Idempotency-Key'

export async function load() {
  const [{ forwards }, { endpoints }] = await Promise.all([
    api<{ forwards: Forward[] }>('GET', '/api/forwards'),
    api<{ endpoints: Endpoint[] }>('GET', '/api/endpoints'),
  ])
  return { forwards, endpoints }
}

type HeaderRow = { key: number; name: string; value: string }

export default function Callbacks() {
  const { forwards, endpoints } = useLoaderData<typeof load>()
  const endpointName = (id: string) => endpoints.find((e) => e.id === id)?.name || m.untitled_endpoint()

  return (
    <>
      <div className="page-head">
        <h1>{m.your_callback()}</h1>
        <p className="muted">{m.callbacks_intro()}</p>
      </div>

      {endpoints.length === 0 ? (
        <div className="card notice">
          <p>{m.callback_needs_endpoint()}</p>
          <Link to="/app" className="btn btn-primary btn-sm">
            {m.go_to_endpoints()}
            <ArrowRight size={16} aria-hidden="true" />
          </Link>
        </div>
      ) : (
        forwards.length === 0 && <CreateForward endpoints={endpoints} />
      )}

      {forwards.length > 0 && (
        <ul className="endpoints" aria-label={m.callbacks()}>
          {forwards.map((f) => (
            <li key={f.id} className="card endpoint">
              <div className="endpoint-main">
                <Link to={`/app/callbacks/${f.id}`} className="endpoint-name">
                  {f.name || m.untitled_callback()}
                </Link>
                <code className="endpoint-url">{f.url}</code>
                <p className="muted small">{m.from_endpoint({ name: endpointName(f.endpoint_id) })}</p>
              </div>
              <div className="endpoint-actions">
                <Link to={`/app/callbacks/${f.id}`} className="btn btn-primary btn-sm">
                  {m.deliveries()}
                </Link>
              </div>
            </li>
          ))}
        </ul>
      )}
    </>
  )
}

/** The form for the user's one callback (free plan). */
function CreateForward({ endpoints }: { endpoints: Endpoint[] }) {
  const navigate = useNavigate()
  const [endpointId, setEndpointId] = useState(endpoints[0].id)
  const [name, setName] = useState('')
  const [url, setUrl] = useState('')
  const [idempotency, setIdempotency] = useState('')
  const [headers, setHeaders] = useState<HeaderRow[]>([])
  const [nextKey, setNextKey] = useState(0)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')

  function addHeader() {
    setHeaders((hs) => [...hs, { key: nextKey, name: '', value: '' }])
    setNextKey((k) => k + 1)
  }
  function setHeader(key: number, change: Partial<HeaderRow>) {
    setHeaders((hs) => hs.map((h) => (h.key === key ? { ...h, ...change } : h)))
  }

  async function create(e: FormEvent) {
    e.preventDefault()
    setBusy(true)
    setError('')
    try {
      const f = await api<Forward>('POST', '/api/forwards', {
        endpoint_id: endpointId,
        name: name.trim(),
        url: url.trim(),
        idempotency_header: idempotency.trim(),
        // A row left fully empty is one the user added and didn't need.
        headers: headers
          .filter((h) => h.name.trim() || h.value)
          .map((h) => ({ name: h.name.trim(), value: h.value })),
      })
      navigate(`/app/callbacks/${f.id}`)
    } catch (err) {
      setError(errorMessage(err))
      setBusy(false)
    }
  }

  return (
    <form className="card forward-form" onSubmit={create}>
      <h2>{m.create_callback()}</h2>
      <div className="form-row">
        <label className="field">
          <span>{m.source_endpoint()}</span>
          <select value={endpointId} onChange={(e) => setEndpointId(e.target.value)}>
            {endpoints.map((ep) => (
              <option key={ep.id} value={ep.id}>
                {ep.name || m.untitled_endpoint()}
              </option>
            ))}
          </select>
        </label>
        <label className="field">
          <span>{m.name_optional()}</span>
          <input
            maxLength={60}
            placeholder={m.callback_name_placeholder()}
            value={name}
            onChange={(e) => setName(e.target.value)}
          />
        </label>
      </div>
      <label className="field">
        <span>{m.target_url()}</span>
        <input
          type="url"
          required
          inputMode="url"
          autoComplete="off"
          spellCheck={false}
          maxLength={2048}
          placeholder="https://api.example.com/webhooks"
          value={url}
          onChange={(e) => setUrl(e.target.value)}
          aria-describedby="target-url-hint"
        />
        <small id="target-url-hint" className="hint">
          {m.target_url_hint()}
        </small>
      </label>
      <label className="field">
        <span>{m.idempotency_header()}</span>
        <input
          autoComplete="off"
          spellCheck={false}
          placeholder={defaultIdempotencyHeader}
          value={idempotency}
          onChange={(e) => setIdempotency(e.target.value)}
          aria-describedby="idempotency-hint"
        />
        <small id="idempotency-hint" className="hint">
          {m.idempotency_hint({ name: idempotency.trim() || defaultIdempotencyHeader })}
        </small>
      </label>

      <fieldset className="header-rows">
        <legend>{m.fixed_headers()}</legend>
        <p className="hint">
          <KeyRound size={14} aria-hidden="true" /> {m.fixed_headers_hint()}
        </p>
        {headers.map((h, i) => (
          <div key={h.key} className="header-row">
            <input
              aria-label={m.header_name_n({ n: i + 1 })}
              placeholder="Authorization"
              autoComplete="off"
              spellCheck={false}
              value={h.name}
              onChange={(e) => setHeader(h.key, { name: e.target.value })}
            />
            <input
              aria-label={m.header_value_n({ n: i + 1 })}
              placeholder="Bearer …"
              autoComplete="off"
              spellCheck={false}
              value={h.value}
              onChange={(e) => setHeader(h.key, { value: e.target.value })}
            />
            <button
              type="button"
              className="btn btn-icon"
              aria-label={m.remove_header_n({ n: i + 1 })}
              onClick={() => setHeaders((hs) => hs.filter((x) => x.key !== h.key))}
            >
              <X size={16} aria-hidden="true" />
            </button>
          </div>
        ))}
        {headers.length < maxHeaders && (
          <button type="button" className="btn btn-outline btn-sm add-header" onClick={addHeader}>
            <Plus size={16} aria-hidden="true" />
            {m.add_header()}
          </button>
        )}
      </fieldset>

      {error && <Alert>{error}</Alert>}
      <div>
        <button type="submit" className="btn btn-primary" disabled={busy}>
          <Plus size={18} aria-hidden="true" />
          {m.create_callback()}
        </button>
      </div>
    </form>
  )
}
