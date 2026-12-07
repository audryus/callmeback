import { useEffect, useState } from 'react'
import { Link, useLoaderData, useNavigate, useRevalidator, type LoaderFunctionArgs } from 'react-router'
import { ArrowLeft, CircleCheck, CircleX, LoaderCircle, Trash2 } from 'lucide-react'
import { Alert } from '../../../../components/Alert'
import { ConfirmDialog } from '../../../../components/Dialog'
import { CopyButton } from '../../../../components/CopyButton'
import { BrowserDeliveryPanel } from '../../../../components/BrowserDelivery'
import { api, forwardUrl, type Attempt, type Delivery, type Forward } from '../../../../lib/api'
import { ago, duration } from '../../../../lib/format'
import { useUser } from '../../../../lib/user'
import { getLocale, m } from '../../../../lib/i18n'

// pollEvery is how often the page reloads its deliveries: new requests and
// attempts show up without a refresh, as in the inspector.
const pollEvery = 2000

export async function load({ params }: LoaderFunctionArgs) {
  return api<{ forward: Forward; deliveries: Delivery[] }>('GET', `/api/forwards/${params.id}`)
}

const statusIcon = { pending: LoaderCircle, delivered: CircleCheck, failed: CircleX }
const statusLabel = { pending: m.status_pending, delivered: m.status_delivered, failed: m.status_failed }

/** "1 attempt", "3 attempts", by the plural rules of the page's language. */
function attempts(count: number): string {
  const one = new Intl.PluralRules(getLocale()).select(count) === 'one'
  return one ? m.attempts_one({ count }) : m.attempts_other({ count })
}

const ms = (n: number) =>
  new Intl.NumberFormat(getLocale(), { style: 'unit', unit: 'millisecond', unitDisplay: 'narrow' }).format(n)

export default function CallbackDetail() {
  const { forward, deliveries } = useLoaderData<typeof load>()
  const retention = duration(useUser().limits.deleted_callback_retention)
  const revalidator = useRevalidator()
  const navigate = useNavigate()
  const [asking, setAsking] = useState(false)
  const deleted = forward.deleted_at !== null

  useEffect(() => {
    // A deleted callback's row is removed once its outbox is empty: stop
    // polling so the page doesn't hit the 404 it leaves behind.
    if (deleted) return
    const timer = setInterval(() => {
      if (document.visibilityState === 'visible' && revalidator.state === 'idle') revalidator.revalidate()
    }, pollEvery)
    return () => clearInterval(timer)
  }, [revalidator, deleted])

  async function deleteForward() {
    await api('DELETE', `/api/forwards/${forward.id}`)
    navigate('/app/callbacks', { replace: true })
  }

  return (
    <>
      <Link to="/app/callbacks" className="btn btn-ghost back">
        <ArrowLeft size={16} aria-hidden="true" />
        {m.callbacks()}
      </Link>
      <div className="page-head inspector-head">
        <div>
          <h1>
            {forward.name || m.untitled_callback()}
            {forward.via_browser && <span className="badge">{m.via_browser_badge()}</span>}
          </h1>
          <code className="endpoint-url">{forwardUrl(forward.id)}</code>
        </div>
        {!deleted && (
          <button type="button" className="btn btn-danger btn-sm" onClick={() => setAsking(true)}>
            <Trash2 size={16} aria-hidden="true" />
            {m.delete_callback()}
          </button>
        )}
      </div>
      {deleted && <Alert tone="warning">{m.callback_deleted_notice({ retention })}</Alert>}
      <ConfirmDialog
        open={asking}
        title={m.delete_callback()}
        confirmLabel={m.delete_callback()}
        danger
        onConfirm={deleteForward}
        onClose={() => setAsking(false)}
      >
        {m.confirm_delete_callback({ retention })}
      </ConfirmDialog>

      {forward.via_browser && <BrowserDeliveryPanel url={forward.url} />}

      <dl className="card settings">
        <div>
          <dt>{m.receive_url()}</dt>
          <dd className="url-row">
            <code>{forwardUrl(forward.id)}</code>
            <CopyButton text={forwardUrl(forward.id)} label={m.copy_url()} />
          </dd>
        </div>
        <div>
          <dt>{m.target_url()}</dt>
          <dd>
            <code>{forward.url}</code>
          </dd>
        </div>
        <div>
          <dt>{m.idempotency_header()}</dt>
          <dd>
            <code>{forward.idempotency_header}</code> <span className="muted">{m.idempotency_value()}</span>
          </dd>
        </div>
        <div>
          <dt>{m.fixed_headers()}</dt>
          <dd>
            {forward.header_names.length === 0 ? (
              <span className="muted">{m.no_fixed_headers()}</span>
            ) : (
              <ul className="header-names">
                {forward.header_names.map((name) => (
                  <li key={name}>
                    <code>{name}</code>
                    <span className="secret" aria-label={m.value_hidden()} title={m.value_hidden()}>
                      ••••••
                    </span>
                  </li>
                ))}
              </ul>
            )}
          </dd>
        </div>
      </dl>

      <section aria-labelledby="deliveries-title">
        <h2 id="deliveries-title" className="section-title">
          {m.deliveries()}
        </h2>
        {deliveries.length === 0 ? (
          !deleted && (
            <div className="card waiting">
              <p className="muted">
                <span className="pulse" aria-hidden="true" />
                {m.no_deliveries()}
              </p>
            </div>
          )
        ) : (
          <ul className="deliveries" aria-label={m.deliveries()}>
            {deliveries.map((d) => (
              <DeliveryItem key={d.id} delivery={d} />
            ))}
          </ul>
        )}
      </section>
    </>
  )
}

function DeliveryItem({ delivery: d }: { delivery: Delivery }) {
  const Icon = statusIcon[d.status]
  return (
    <li className="card">
      <details className="delivery">
        <summary>
          <span className={`status status-${d.status}`}>
            <Icon size={16} aria-hidden="true" />
            {statusLabel[d.status]()}
          </span>
          <span className={`method m-${d.method.toLowerCase()}`}>{d.method}</span>
          <span className="request-path">{d.path || '/'}</span>
          <span className="muted small delivery-meta">
            {attempts(d.attempts.length)} · {ago(d.received_at)}
          </span>
        </summary>
        {d.attempts.length === 0 ? (
          <p className="muted small attempts-empty">{m.no_attempts()}</p>
        ) : (
          <ol className="attempts">
            {d.attempts.map((a) => (
              <AttemptItem key={a.started_at} attempt={a} />
            ))}
          </ol>
        )}
      </details>
    </li>
  )
}

function codeClass(code: number): string {
  if (code >= 200 && code < 300) return 'code-ok'
  if (code >= 500 || code === 0) return 'code-bad'
  return 'code-warn'
}

function AttemptItem({ attempt: a }: { attempt: Attempt }) {
  return (
    <li className="attempt">
      <div className="attempt-line">
        <span className={`attempt-code ${codeClass(a.status_code)}`}>{a.status_code || m.no_response()}</span>
        <span className="muted small">
          {new Date(a.started_at).toLocaleTimeString(getLocale())} · {ms(a.duration_ms)}
        </span>
      </div>
      {a.error && <p className="attempt-error">{a.error}</p>}
      {a.body_encoding === 'base64' && <p className="muted small">{m.body_binary()}</p>}
      {a.body && (
        <pre className="code attempt-body" aria-label={m.response_body()}>
          {a.body}
        </pre>
      )}
    </li>
  )
}
