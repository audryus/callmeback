// Renders public/og.png, the 1200×630 link preview every landing page
// shares (http/seo.go). One English image for all languages. Run after
// changing the brand or the hero copy: node scripts/og-image.mjs
import { chromium } from '@playwright/test'
import { readFileSync } from 'node:fs'

const font = readFileSync(new URL('../src/assets/fonts/Montserrat-Alt1-Light.woff2', import.meta.url)).toString('base64')

const page = `<!doctype html>
<html><head>
<link rel="stylesheet" href="https://fonts.googleapis.com/css2?family=IBM+Plex+Sans:wght@400;600;700&family=JetBrains+Mono:wght@400;500&display=block">
<style>
@font-face { font-family: 'Montserrat Alt1'; font-weight: 300; src: url(data:font/woff2;base64,${font}) format('woff2'); }
* { margin: 0; box-sizing: border-box; }
body {
  width: 1200px; height: 630px; overflow: hidden; color: #ecfdf3;
  font-family: 'IBM Plex Sans', sans-serif; padding: 72px 80px;
  background: radial-gradient(700px 420px at 85% 15%, rgba(34,197,94,.22), transparent 70%), #04110b;
  display: grid; grid-template-columns: 1fr 440px; gap: 56px; align-items: center;
}
.brand { display: flex; align-items: center; gap: 14px; font: 300 30px/1 'Montserrat Alt1'; text-transform: uppercase; letter-spacing: -.01em; }
.eyebrow { margin-top: 56px; color: #4ade80; font: 500 20px 'JetBrains Mono', monospace; }
h1 { margin-top: 16px; font-size: 62px; line-height: 1.08; font-weight: 700; letter-spacing: -.02em; }
h1 span { color: #4ade80; }
.note { margin-top: 28px; color: #9db9a9; font-size: 22px; }
.card { background: #0a2016; border: 1px solid #2b5a42; border-radius: 16px; padding: 22px; font: 400 17px/1.5 'JetBrains Mono', monospace; box-shadow: 0 30px 80px rgba(0,0,0,.5); }
.row { display: flex; gap: 12px; align-items: center; padding: 10px 12px; border-radius: 10px; color: #9db9a9; }
.row.on { background: rgba(34,197,94,.12); color: #ecfdf3; }
.m { font-weight: 500; width: 58px; color: #4ade80; }
.t { margin-left: auto; color: #6f907f; }
pre { margin-top: 14px; padding: 16px; border-top: 1px solid #1c3d2c; font: inherit; color: #ecfdf3; white-space: pre; }
.k { color: #4ade80; } .s { color: #9db9a9; }
</style></head><body>
<div>
  <div class="brand">
    <svg width="48" height="48" viewBox="0 0 32 32"><rect width="32" height="32" rx="8" fill="#0e2a1d"/><path d="M9 20.5a7 7 0 0 1 0-9M23 11.5a7 7 0 0 1 0 9" fill="none" stroke="#22c55e" stroke-width="2.5" stroke-linecap="round"/><circle cx="16" cy="16" r="3" fill="#4ade80"/></svg>
    callmeback
  </div>
  <p class="eyebrow">Callback &amp; webhook inspector</p>
  <h1>See exactly what other systems <span>send you</span>.</h1>
  <p class="note">Free · Sign in with email, GitHub, Google or Microsoft</p>
</div>
<div class="card">
  <div class="row on"><span class="m">POST</span>/orders/42<span class="t">now</span></div>
  <div class="row"><span class="m">PUT</span>/payments<span class="t">12s</span></div>
  <div class="row"><span class="m">GET</span>/oauth/callback<span class="t">1m</span></div>
<pre>{
  <span class="k">"event"</span>: <span class="s">"order.paid"</span>,
  <span class="k">"id"</span>: 1042,
  <span class="k">"amount"</span>: 4990
}</pre>
</div>
</body></html>`

const browser = await chromium.launch()
const tab = await browser.newPage({ viewport: { width: 1200, height: 630 } })
await tab.setContent(page, { waitUntil: 'networkidle' })
await tab.evaluate(() => document.fonts.ready)
await tab.screenshot({ path: new URL('../public/og.png', import.meta.url).pathname })
await browser.close()
