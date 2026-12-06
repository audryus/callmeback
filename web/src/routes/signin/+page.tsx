import { useRef, useState, type FormEvent } from 'react'
import { redirect, redirectDocument, useNavigate, useSearchParams, type LoaderFunctionArgs } from 'react-router'
import { ArrowLeft, Mail } from 'lucide-react'
import { GithubIcon, GoogleIcon, Logo, MicrosoftIcon } from '../../components/BrandIcons'
import { Alert } from '../../components/Alert'
import { CodeInput } from '../../components/CodeInput'
import { LanguageSwitch } from '../../components/LanguageSwitch'
import { api, authErrorMessage, EMAIL_CODE_LENGTH, errorMessage, returnPath } from '../../lib/api'
import { deLocalizeHref, localizeHref, m } from '../../lib/i18n'
import '../app/app.css'

const providers = [
  { id: 'github', label: 'GitHub', Icon: GithubIcon },
  { id: 'google', label: 'Google', Icon: GoogleIcon },
  { id: 'microsoft', label: 'Microsoft', Icon: MicrosoftIcon },
] as const

function oauthHref(provider: string, returnTo: string): string {
  return `/api/auth/oauth/${provider}?return_to=${encodeURIComponent(returnTo)}`
}

// load sends ?method=<provider> (from the landing page) straight to the
// provider, and a signed-in visitor straight to where they were going.
// returnTo is the browser's path, language prefix included; the router adds
// its own prefix to a path, so it gets returnTo without one, and the
// provider an absolute URL it leaves alone.
export async function load({ request }: LoaderFunctionArgs) {
  const params = new URL(request.url).searchParams
  const returnTo = returnPath(params.get('return_to'))
  const method = params.get('method')
  if (providers.some((p) => p.id === method)) throw redirectDocument(window.location.origin + oauthHref(method!, returnTo))
  try {
    await api('GET', '/api/auth/me')
  } catch {
    return null
  }
  throw redirect(deLocalizeHref(returnTo))
}

export default function SignIn() {
  const [params] = useSearchParams()
  const navigate = useNavigate()
  const returnTo = returnPath(params.get('return_to'))
  const authError = params.get('auth_error')

  const [email, setEmail] = useState('')
  const [code, setCode] = useState('')
  const [sent, setSent] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState(authError ? authErrorMessage(authError) : '')

  const codeInput = useRef<HTMLInputElement>(null)

  function failed(err: unknown) {
    setError(errorMessage(err))
  }

  async function sendCode(e: FormEvent) {
    e.preventDefault()
    setBusy(true)
    setError('')
    try {
      await api('POST', '/api/auth/email', { email })
      setSent(true)
    } catch (err) {
      failed(err)
    } finally {
      setBusy(false)
    }
  }

  async function signIn(full: string) {
    if (busy || full.length !== EMAIL_CODE_LENGTH) return
    setBusy(true)
    setError('')
    try {
      await api('POST', '/api/auth/email/verify', { email, code: full })
      navigate(deLocalizeHref(returnTo), { replace: true })
    } catch (err) {
      failed(err)
      // Empty boxes, ready for another try.
      setCode('')
      setBusy(false)
      codeInput.current?.focus()
    }
  }

  return (
    <main className="signin">
      <div className="signin-lang">
        <LanguageSwitch />
      </div>
      <a href={localizeHref('/')} className="brand" aria-label={m.brand_home()}>
        <Logo width={28} height={28} aria-hidden="true" />
        callmeback
      </a>
      <div className="card signin-card">
        <h1>{m.sign_in()}</h1>
        <p className="muted">{m.signin_lead_page()}</p>

        {error && (
          <Alert>{error}</Alert>
        )}

        <form
          onSubmit={(e) => {
            if (!sent) return sendCode(e)
            e.preventDefault()
            signIn(code)
          }}
          className="stack"
        >
          {!sent ? (
            <label className="field">
              <span>{m.email()}</span>
              <input
                type="email"
                name="email"
                autoComplete="email"
                required
                autoFocus={params.get('method') === 'email'}
                value={email}
                onChange={(e) => setEmail(e.target.value)}
              />
            </label>
          ) : (
            <>
              <CodeInput
                length={EMAIL_CODE_LENGTH}
                label={m.code_sent_to({ email })}
                value={code}
                busy={busy}
                onChange={setCode}
                onComplete={signIn}
                inputRef={codeInput}
              />
              {/* Room kept for the line, so nothing jumps when it shows. */}
              <p className="code-status" aria-live="polite">
                {busy && m.checking()}
              </p>
            </>
          )}
          {!sent && (
            <button type="submit" className="btn btn-primary" disabled={busy}>
              <Mail size={18} aria-hidden="true" />
              {m.email_me_a_code()}
            </button>
          )}
          {sent && (
            <button
              type="button"
              className="btn btn-ghost"
              onClick={() => {
                setSent(false)
                setCode('')
                setError('')
              }}
            >
              <ArrowLeft size={16} aria-hidden="true" />
              {m.use_another_email()}
            </button>
          )}
        </form>

        <p className="divider">
          <span>{m.or_continue_with()}</span>
        </p>
        <div className="stack">
          {providers.map(({ id, label, Icon }) => (
            <a key={id} className="btn btn-outline" href={oauthHref(id, returnTo)}>
              <Icon width={18} height={18} aria-hidden="true" />
              {label}
            </a>
          ))}
        </div>
      </div>
    </main>
  )
}
