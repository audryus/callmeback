import { expect, test, type Page, type Route } from '@playwright/test'

// The preview server has no backend: these tests answer /api themselves, as
// the Go server would.

const limits = {
  endpoints_per_user: 1,
  callbacks_per_user: 1,
  requests_per_endpoint: 10,
  request_retention: 7200,
  delivery_attempts: 3,
  delivery_retention: 86400,
  deleted_callback_retention: 86400,
}
const user = { id: 'u1', email: 'ada@example.com', self_hosted: false, limits }
const endpoint = {
  id: '6f1c2f0e-8a4b-4c39-9d2e-0b7a5e1f3c21',
  name: 'Stripe staging',
  url: 'http://localhost:4173/c/6f1c2f0e-8a4b-4c39-9d2e-0b7a5e1f3c21',
  created_at: new Date().toISOString(),
  callback_count: 0,
  last_callback_at: null,
  owner: true,
  keep: 10,
}
const forward = {
  id: '2b9d6f4e-1c3a-4e5f-8a7b-9c0d1e2f3a4b',
  name: 'Production',
  url: 'https://api.example.com/webhooks',
  idempotency_header: 'Idempotency-Key',
  header_names: ['Authorization'],
  created_at: new Date().toISOString(),
  deleted_at: null,
  via_browser: false,
}
const attempt = (status_code: number, error = '', body = '') => ({
  started_at: new Date().toISOString(),
  duration_ms: 120,
  status_code,
  error,
  body,
  body_encoding: 'utf8',
})
const failed = {
  id: 'd1',
  callback_id: '0190a000-0000-7000-8000-000000000001',
  method: 'POST',
  path: '/orders',
  received_at: new Date().toISOString(),
  status: 'failed',
  created_at: new Date().toISOString(),
  finished_at: new Date().toISOString(),
  attempts: [
    { ...attempt(0, 'dial tcp: connection refused'), started_at: '2026-12-06T10:00:00Z' },
    { ...attempt(503, '', 'upstream down'), started_at: '2026-12-06T10:00:01Z' },
    { ...attempt(500, '', 'boom'), started_at: '2026-12-06T10:00:03Z' },
  ],
}

const json = (route: Route, body: unknown, status = 200) =>
  route.fulfill({ status, contentType: 'application/json', body: JSON.stringify(body) })

async function signedIn(page: Page, endpoints = [endpoint]) {
  await page.route('**/api/auth/me', (r) => json(r, user))
  await page.route('**/api/endpoints', (r) => json(r, { endpoints }))
}

test('the menu moves between endpoints and callbacks and marks the current page', async ({ page }) => {
  await signedIn(page)
  await page.route('**/api/forwards', (r) => json(r, { forwards: [] }))
  await page.goto('/app')
  const menu = page.getByRole('navigation', { name: 'Menu' })

  await expect(menu.getByRole('link', { name: 'Endpoints' })).toHaveAttribute('aria-current', 'page')
  await menu.getByRole('link', { name: 'Callbacks' }).click()

  await expect(page).toHaveURL(/\/app\/callbacks$/)
  await expect(page.getByRole('heading', { name: 'Your callback' })).toBeVisible()
  await expect(menu.getByRole('link', { name: 'Callbacks' })).toHaveAttribute('aria-current', 'page')
  await expect(menu.getByRole('link', { name: 'Endpoints' })).not.toHaveAttribute('aria-current', 'page')
})

test('a free user creates one callback; its header values are sent once and never shown', async ({ page }) => {
  await signedIn(page)
  let created = false
  const posted: unknown[] = []
  await page.route('**/api/forwards', (r) => {
    if (r.request().method() === 'GET') return json(r, { forwards: created ? [forward] : [] })
    posted.push(r.request().postDataJSON())
    if (posted.length === 1)
      return json(r, { error: { code: 'INVALID_URL', message: 'The URL must be a public http or https address.' } }, 400)
    created = true
    return json(r, forward, 201)
  })
  await page.route(`**/api/forwards/${forward.id}`, (r) => json(r, { forward, deliveries: [] }))
  await page.goto('/app/callbacks')

  // Left empty, the idempotency header is the standard one, and the page says so.
  await expect(page.getByText('with its ID in Idempotency-Key')).toBeVisible()
  await page.getByLabel('Name (optional)').fill('Production')
  await page.getByLabel('Your URL').fill('http://10.0.0.5/hooks')
  await page.getByRole('button', { name: 'Add header' }).click()
  await page.getByLabel('Header 1 name').fill('Authorization')
  await page.getByLabel('Header 1 value').fill('Bearer top-secret')
  // A row added and left empty isn't sent.
  await page.getByRole('button', { name: 'Add header' }).click()
  await page.getByRole('button', { name: 'Create callback' }).click()

  await expect(page.getByRole('alert')).toHaveText('The URL must be a public http or https address, or localhost.')
  await page.getByLabel('Your URL').fill(forward.url)
  await page.getByRole('button', { name: 'Create callback' }).click()

  await expect(page).toHaveURL(new RegExp(`/app/callbacks/${forward.id}$`))
  expect(posted[1]).toEqual({
    name: 'Production',
    url: forward.url,
    idempotency_header: '',
    headers: [{ name: 'Authorization', value: 'Bearer top-secret' }],
  })
  await expect(page.getByRole('heading', { name: 'Production' })).toBeVisible()
  await expect(page.getByText('Authorization')).toBeVisible()
  await expect(page.getByText('top-secret')).toHaveCount(0)
  await expect(page.getByText('Nothing sent yet')).toBeVisible()

  // One callback on the free plan: the form is gone from the list.
  await page.getByRole('link', { name: 'Callbacks' }).first().click()
  await expect(page.getByRole('list', { name: 'Callbacks' }).getByRole('listitem')).toHaveCount(1)
  await expect(page.getByRole('button', { name: 'Create callback' })).toHaveCount(0)
})

test('a failed delivery shows every kept attempt with its answer or error', async ({ page }) => {
  await signedIn(page)
  await page.route(`**/api/forwards/${forward.id}`, (r) => json(r, { forward, deliveries: [failed] }))
  await page.goto(`/app/callbacks/${forward.id}`)

  const delivery = page.getByRole('list', { name: 'Deliveries' }).getByRole('listitem').first()
  await expect(delivery).toContainText('Failed')
  await expect(delivery).toContainText('3 attempts')
  await delivery.getByText('/orders').click()

  const attempts = delivery.getByRole('listitem')
  await expect(attempts).toHaveCount(3)
  await expect(attempts.nth(0)).toContainText('No response')
  await expect(attempts.nth(0)).toContainText('connection refused')
  await expect(attempts.nth(1)).toContainText('503')
  await expect(attempts.nth(1)).toContainText('upstream down')
})

test('the callback is deleted only after confirming', async ({ page }) => {
  await signedIn(page)
  let deleted = false
  await page.route(`**/api/forwards/${forward.id}`, (r) => {
    if (r.request().method() === 'DELETE') {
      deleted = true
      return r.fulfill({ status: 204 })
    }
    return json(r, { forward, deliveries: [] })
  })
  const softDeleted = { ...forward, deleted_at: new Date().toISOString() }
  await page.route('**/api/forwards', (r) => json(r, { forwards: deleted ? [softDeleted] : [forward] }))
  await page.goto(`/app/callbacks/${forward.id}`)

  const dialog = page.getByRole('dialog', { name: 'Delete callback' })
  await page.getByRole('button', { name: 'Delete callback' }).click()
  await dialog.getByRole('button', { name: 'Cancel' }).click()
  expect(deleted).toBe(false)

  await page.getByRole('button', { name: 'Delete callback' }).click()
  await dialog.getByRole('button', { name: 'Delete callback' }).click()
  await expect(page).toHaveURL(/\/app\/callbacks$/)
  expect(deleted).toBe(true)
  // It stays listed, marked Deleted, and the limit is free for a new one.
  await expect(page.getByText('Deleted', { exact: true })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Create callback' })).toBeVisible()
})

test('a deleted callback is read-only', async ({ page }) => {
  await signedIn(page)
  const softDeleted = { ...forward, deleted_at: new Date().toISOString() }
  await page.route(`**/api/forwards/${forward.id}`, (r) => json(r, { forward: softDeleted, deliveries: [failed] }))
  await page.goto(`/app/callbacks/${forward.id}`)

  await expect(page.getByRole('button', { name: 'Delete callback' })).toHaveCount(0)
  await expect(page.getByRole('status')).toContainText('This callback was deleted')
  await expect(page.getByRole('list', { name: 'Deliveries' })).toBeVisible()
})

test('a localhost callback is sent by the open app, and the page says so', async ({ page }) => {
  const local = { ...forward, url: 'http://localhost:3999/hooks', via_browser: true }
  await signedIn(page)
  await page.route(`**/api/forwards/${local.id}`, (r) => json(r, { forward: local, deliveries: [] }))
  let claimed = false
  await page.route('**/api/deliveries/claim', (r) => {
    const deliveries = claimed
      ? []
      : [
          {
            id: 'd9',
            method: 'POST',
            url: 'http://localhost:3999/hooks/orders?x=1',
            headers: [
              ['Content-Type', 'application/json'],
              ['Idempotency-Key', 'cb1'],
            ],
            body: btoa('{"ok":true}'),
          },
        ]
    claimed = true
    return json(r, { deliveries })
  })
  // The developer's server, answering CORS as the page asks it to.
  const cors = { 'Access-Control-Allow-Origin': '*', 'Access-Control-Allow-Headers': '*', 'Access-Control-Allow-Methods': '*' }
  let received: { method: string; body: string | null; key: string | undefined } | undefined
  await page.route('http://localhost:3999/**', (r) => {
    const req = r.request()
    if (req.method() === 'OPTIONS') return r.fulfill({ status: 204, headers: cors })
    received = { method: req.method(), body: req.postData(), key: req.headers()['idempotency-key'] }
    return r.fulfill({ status: 201, headers: cors, body: 'created' })
  })
  let report: unknown
  await page.route('**/api/deliveries/d9/attempts', (r) => {
    report = r.request().postDataJSON()
    return json(r, { status: 'delivered' })
  })

  await page.goto(`/app/callbacks/${local.id}`)

  await expect(page.getByRole('heading', { name: /Delivered to your machine by your browser/ })).toBeVisible()
  await expect(page.getByText('Access-Control-Allow-Origin:')).toBeVisible()
  await expect(page.getByRole('status').filter({ hasText: '1 request sent to localhost' })).toBeVisible()
  expect(received).toEqual({ method: 'POST', body: '{"ok":true}', key: 'cb1' })
  expect(report).toMatchObject({ status_code: 201, error: '', response_body: 'created' })
})

test('creating a callback tells that it may point at localhost', async ({ page }) => {
  await signedIn(page)
  await page.route('**/api/forwards', (r) => json(r, { forwards: [] }))
  await page.goto('/app/callbacks')
  await expect(page.getByRole('heading', { name: 'Testing on your machine? Point it at localhost.' })).toBeVisible()
})
