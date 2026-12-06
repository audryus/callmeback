import { Link, NavLink, Outlet, redirect, useLoaderData, useNavigate, type LoaderFunctionArgs } from 'react-router'
import { Inbox, LogOut, Send } from 'lucide-react'
import { Logo } from '../../components/BrandIcons'
import { LanguageSwitch } from '../../components/LanguageSwitch'
import { api, ApiError, type User } from '../../lib/api'
import { m } from '../../lib/i18n'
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
            callmeback
          </Link>
          <span className="app-user muted" title={user.email}>
            {user.email}
          </span>
          <LanguageSwitch />
          <button type="button" className="btn btn-ghost" onClick={signOut}>
            <LogOut size={16} aria-hidden="true" />
            {m.sign_out()}
          </button>
        </div>
      </header>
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
          <Outlet />
        </main>
      </div>
    </>
  )
}
