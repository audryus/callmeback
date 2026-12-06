import { useState, type FormEvent } from 'react'
import { redirect, redirectDocument, useNavigate, useSearchParams, type LoaderFunctionArgs } from 'react-router'
import { ArrowLeft, Mail } from 'lucide-react'
import { GithubIcon, GoogleIcon, Logo, MicrosoftIcon } from '../../components/BrandIcons'
import { api, ApiError, authErrors, returnPath } from '../../lib/api'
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
export async function load({ request }: LoaderFunctionArgs) {
  const params = new URL(request.url).searchParams
  const returnTo = returnPath(params.get('return_to'))
  const method = params.get('method')
  if (providers.some((p) => p.id === method)) throw redirectDocument(oauthHref(method!, returnTo))
  try {
    await api('GET', '/api/auth/me')
  } catch {
    return null
  }
  throw redirect(returnTo)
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
  const [error, setError] = useState(authError ? (authErrors[authError] ?? authErrors.SIGN_IN_FAILED) : '')

  async function submit(e: FormEvent) {
    e.preventDefault()
    setBusy(true)
    setError('')
    try {
      if (!sent) {
        await api('POST', '/api/auth/email', { email })
        setSent(true)
      } else {
        await api('POST', '/api/auth/email/verify', { email, code: code.trim() })
        navigate(returnTo, { replace: true })
      }
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Something went wrong. Try again.')
    } finally {
      setBusy(false)
    }
  }

  return (
    <main className="signin">
      <a href="/" className="brand" aria-label="callmeback home">
        <Logo width={28} height={28} aria-hidden="true" />
        callmeback
      </a>
      <div className="card signin-card">
        <h1>Sign in</h1>
        <p className="muted">No password. We email you a code, or you use an account you already have.</p>

        {error && (
          <p className="alert" role="alert">
            {error}
          </p>
        )}

        <form onSubmit={submit} className="stack">
          {!sent ? (
            <label className="field">
              <span>Email</span>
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
            <label className="field">
              <span>Code sent to {email}</span>
              <input
                name="code"
                inputMode="numeric"
                autoComplete="one-time-code"
                pattern="[0-9]{6,10}"
                minLength={6}
                maxLength={10}
                required
                autoFocus
                value={code}
                onChange={(e) => setCode(e.target.value)}
              />
            </label>
          )}
          <button type="submit" className="btn btn-primary" disabled={busy}>
            <Mail size={18} aria-hidden="true" />
            {sent ? 'Sign in' : 'Email me a code'}
          </button>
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
              Use another email
            </button>
          )}
        </form>

        <p className="divider">
          <span>or continue with</span>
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
