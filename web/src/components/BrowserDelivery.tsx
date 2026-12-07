import { Laptop } from 'lucide-react'
import { m } from '../lib/i18n'

// Texts for browser delivery (lib/browserDelivery.ts): a callback to
// localhost is sent by the user's open tab. It's a feature people don't
// expect, so the app says it plainly where callbacks are made and read.

/** Tells, where callbacks are made, that one may point at localhost. */
export function LocalhostPromo() {
  return (
    <aside className="card local-panel" aria-labelledby="local-promo-title">
      <h2 id="local-promo-title">
        <Laptop size={18} aria-hidden="true" />
        {m.local_promo_title()}
      </h2>
      <p>{m.local_promo_text()}</p>
    </aside>
  )
}

/** What a localhost callback needs to work, on its page. */
export function BrowserDeliveryPanel({ url }: { url: string }) {
  const origin = typeof window !== 'undefined' ? window.location.origin : ''
  return (
    <aside className="card local-panel" aria-labelledby="local-panel-title">
      <h2 id="local-panel-title">
        <Laptop size={18} aria-hidden="true" />
        {m.via_browser_title()}
      </h2>
      <p>{m.via_browser_text({ url })}</p>
      <ul>
        <li>
          {m.via_browser_cors()}
          <pre className="code">
            {`Access-Control-Allow-Origin: ${origin}\nAccess-Control-Allow-Methods: *\nAccess-Control-Allow-Headers: *`}
          </pre>
        </li>
        <li>{m.via_browser_permission()}</li>
        <li>{m.via_browser_headers()}</li>
      </ul>
    </aside>
  )
}
