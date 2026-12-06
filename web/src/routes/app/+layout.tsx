import { Link, Outlet, redirect, useLoaderData, useNavigate, type LoaderFunctionArgs } from 'react-router'
import { LogOut } from 'lucide-react'
import { Logo } from '../../components/BrandIcons'
import { api, ApiError, type User } from '../../lib/api'
import './app.css'

// load guards every page under /app: without a session it goes to sign-in,
// which comes back here afterwards.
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
          <Link to="/app" className="brand" aria-label="Your endpoints">
            <Logo width={26} height={26} aria-hidden="true" />
            callmeback
          </Link>
          <span className="app-user muted" title={user.email}>
            {user.email}
          </span>
          <button type="button" className="btn btn-ghost" onClick={signOut}>
            <LogOut size={16} aria-hidden="true" />
            Sign out
          </button>
        </div>
      </header>
      <main className="container app-main">
        <Outlet />
      </main>
    </>
  )
}
