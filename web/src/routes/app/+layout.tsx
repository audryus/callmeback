import { useState } from 'react'
import { Link, NavLink, Outlet, redirect, useLoaderData, useNavigate, type LoaderFunctionArgs } from 'react-router'
import { Inbox, Laptop, LogOut, Send } from 'lucide-react'
import { Logo } from '../../components/BrandIcons'
import { ConfirmDialog } from '../../components/Dialog'
import { LanguageSwitch } from '../../components/LanguageSwitch'
import { RepoLink } from '../../components/RepoLink'
import { api, ApiError, type User } from '../../lib/api'
import { useBrowserDelivery } from '../../lib/browserDelivery'
import { getLocale, m } from '../../lib/i18n'
import './app.css'

// load guards every page under /app: without a session it goes to sign-in,
// which comes back here afterwards. return_to is the browser's path, with
// its language prefix: after OAuth, the backend sends the browser there.
export async function load({ request }: LoaderFunctionArgs) {
  try {
    return await api<User>('GET', '/api/auth/me')
  } catch (err) {
    if (err instanceof ApiError && err.status === 401) {
      const url = new URL(request.url)
      throw redirect(`/signin?return_to=${encodeURIComponent(url.pathname + url.search)}`)
    }
    throw err
  }
}

export default function AppLayout() {
  const user = useLoaderData<User>()
  const navigate = useNavigate()
  // Localhost callbacks are sent by this tab while it's open.
  const sent = useBrowserDelivery()
  const [asking, setAsking] = useState(false)

  async function signOut() {
    await api('POST', '/api/auth/signout').catch(() => {})
    navigate('/', { replace: true })
  }

  return (
    <>
      <header className="app-nav">
        <div className="container app-nav-inner">
          <Link to="/app" className="brand" aria-label={m.your_endpoint()}>
            <Logo width={26} height={26} aria-hidden="true" />
            <span>callmeback</span>
          </Link>
          <span className="app-user muted" title={user.email}>
            {user.email}
          </span>
          {sent > 0 && (
            <span className="local-sending" role="status">
              <Laptop size={14} aria-hidden="true" />
              {new Intl.PluralRules(getLocale()).select(sent) === 'one'
                ? m.browser_sent_one({ count: sent })
                : m.browser_sent_other({ count: sent })}
            </span>
          )}
          <RepoLink />
          <LanguageSwitch />
          {/* A self-hosted server has no sign-in, so nothing to sign out of. */}
          {!user.self_hosted && (
            <button type="button" className="btn btn-ghost" onClick={() => setAsking(true)}>
              <LogOut size={16} aria-hidden="true" />
              {m.sign_out()}
            </button>
          )}
        </div>
      </header>
      <ConfirmDialog
        open={asking}
        title={m.sign_out()}
        confirmLabel={m.sign_out()}
        onConfirm={signOut}
        onClose={() => setAsking(false)}
      >
        {m.confirm_sign_out()}
      </ConfirmDialog>
      <div className="container app-shell">
        <nav className="app-menu" aria-label={m.nav_menu()}>
          <NavLink to="/app" end className="app-menu-item">
            <Inbox size={18} aria-hidden="true" />
            {m.endpoints()}
          </NavLink>
          <NavLink to="/app/callbacks" className="app-menu-item">
            <Send size={18} aria-hidden="true" />
            {m.callbacks()}
          </NavLink>
        </nav>
        <main className="app-main">
          <Outlet context={user} />
        </main>
      </div>
    </>
  )
}
