import { useState, type FormEvent } from 'react'
import { Link, useLoaderData, useRevalidator } from 'react-router'
import { Plus } from 'lucide-react'
import { CopyButton } from '../../components/CopyButton'
import { api, ApiError, type Endpoint } from '../../lib/api'
import { ago } from '../../lib/format'

export async function load() {
  const { endpoints } = await api<{ endpoints: Endpoint[] }>('GET', '/api/endpoints')
  return endpoints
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
      setError(err instanceof ApiError ? err.message : 'Something went wrong. Try again.')
    } finally {
      setBusy(false)
    }
  }

  return (
    <>
      <div className="page-head">
        <h1>Your endpoint</h1>
        <p className="muted">
          Point any system's callback at your endpoint URL and watch what it sends. Anyone with the link can send to it
          and see what arrived. The free plan has one endpoint.
        </p>
      </div>

      {endpoints.length === 0 && (
        <form className="card create" onSubmit={create}>
          <label className="field">
            <span>Name (optional)</span>
            <input
              name="name"
              maxLength={60}
              placeholder="Stripe staging"
              value={name}
              onChange={(e) => setName(e.target.value)}
            />
          </label>
          <button type="submit" className="btn btn-primary" disabled={busy}>
            <Plus size={18} aria-hidden="true" />
            Create endpoint
          </button>
          {error && (
            <p className="alert" role="alert">
              {error}
            </p>
          )}
        </form>
      )}

      {endpoints.length === 0 ? (
        <p className="empty muted">No endpoint yet. Create it above to get a URL.</p>
      ) : (
        <ul className="endpoints" aria-label="Endpoints">
          {endpoints.map((e) => (
            <li key={e.id} className="card endpoint">
              <div className="endpoint-main">
                <Link to={`/e/${e.id}`} className="endpoint-name">
                  {e.name || 'Untitled endpoint'}
                </Link>
                <code className="endpoint-url">{e.url}</code>
                <p className="muted small">
                  {e.callback_count} {e.callback_count === 1 ? 'request' : 'requests'}
                  {e.last_callback_at && ` · last ${ago(e.last_callback_at)}`}
                </p>
              </div>
              <div className="endpoint-actions">
                <CopyButton text={e.url} label="Copy URL" />
                <Link to={`/e/${e.id}`} className="btn btn-primary btn-sm">
                  Inspect
                </Link>
              </div>
            </li>
          ))}
        </ul>
      )}
    </>
  )
}
