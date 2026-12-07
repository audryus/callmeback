import { useEffect } from 'react'
import { isRouteErrorResponse, useRouteError } from 'react-router'
import { Logo } from './BrandIcons'
import { LanguageSwitch } from './LanguageSwitch'
import { localizeHref, m } from '../lib/i18n'
import '../routes/app/app.css'

// ErrorPage is the router's error element: a path no route matches shows
// "not found", anything else (a failed load, a crash) "something went wrong",
// with a way to try again. Laid out like the sign-in page.
export function ErrorPage() {
  const error = useRouteError()
  const notFound = isRouteErrorResponse(error) && error.status === 404
  // Logged once per error, after render: rendering must have no side effects.
  useEffect(() => {
    if (!notFound) console.error(error)
  }, [error, notFound])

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
        <h1>{notFound ? m.not_found_title() : m.error_title()}</h1>
        <p className="muted">{notFound ? m.not_found_lead() : m.error_lead()}</p>
        <div className="stack">
          {!notFound && (
            <button type="button" className="btn btn-primary" onClick={() => window.location.reload()}>
              {m.error_try_again()}
            </button>
          )}
          <a href={localizeHref('/')} className={notFound ? 'btn btn-primary' : 'btn btn-outline'}>
            {m.error_go_home()}
          </a>
        </div>
      </div>
    </main>
  )
}
