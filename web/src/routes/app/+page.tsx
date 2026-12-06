import { useState, type FormEvent } from 'react'
import { Link, useLoaderData, useRevalidator } from 'react-router'
import { Plus } from 'lucide-react'
import { CopyButton } from '../../components/CopyButton'
import { api, captureUrl, errorMessage, type Endpoint } from '../../lib/api'
import { ago } from '../../lib/format'
import { getLocale, m } from '../../lib/i18n'

export async function load() {
  const { endpoints } = await api<{ endpoints: Endpoint[] }>('GET', '/api/endpoints')
  return endpoints
}

/** "1 request", "3 requests", by the plural rules of the page's language. */
function requests(count: number): string {
  const one = new Intl.PluralRules(getLocale()).select(count) === 'one'
  return one ? m.requests_one({ count }) : m.requests_other({ count })
}

export default function Endpoints() {
  const endpoints = useLoaderData<Endpoint[]>()
  const revalidator = useRevalidator()
  const [name, setName] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')

  async function create(e: FormEvent) {
    e.preventDefault()
    setBusy(true)
    setError('')
    try {
      await api('POST', '/api/endpoints', { name: name.trim() })
      setName('')
      await revalidator.revalidate()
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setBusy(false)
    }
  }

  return (
    <>
      <div className="page-head">
        <h1>{m.your_endpoint()}</h1>
        <p className="muted">{m.app_intro()}</p>
      </div>

      {endpoints.length === 0 && (
        <form className="card create" onSubmit={create}>
          <label className="field">
            <span>{m.name_optional()}</span>
            <input
              name="name"
              maxLength={60}
              placeholder={m.name_placeholder()}
              value={name}
              onChange={(e) => setName(e.target.value)}
            />
          </label>
          <button type="submit" className="btn btn-primary" disabled={busy}>
            <Plus size={18} aria-hidden="true" />
            {m.create_endpoint()}
          </button>
          {error && (
            <p className="alert" role="alert">
              {error}
            </p>
          )}
        </form>
      )}

      {endpoints.length === 0 ? (
        <p className="empty muted">{m.no_endpoint()}</p>
      ) : (
        <ul className="endpoints" aria-label={m.endpoints()}>
          {endpoints.map((e) => (
            <li key={e.id} className="card endpoint">
              <div className="endpoint-main">
                <Link to={`/e/${e.id}`} className="endpoint-name">
                  {e.name || m.untitled_endpoint()}
                </Link>
                <code className="endpoint-url">{captureUrl(e.id)}</code>
                <p className="muted small">
                  {requests(e.callback_count)}
                  {e.last_callback_at && ` · ${m.last_request({ time: ago(e.last_callback_at) })}`}
                </p>
              </div>
              <div className="endpoint-actions">
                <CopyButton text={captureUrl(e.id)} label={m.copy_url()} />
                <Link to={`/e/${e.id}`} className="btn btn-primary btn-sm">
                  {m.inspect()}
                </Link>
              </div>
            </li>
          ))}
        </ul>
      )}
    </>
  )
}
