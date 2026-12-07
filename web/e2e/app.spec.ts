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
  callback_count: 1,
  last_callback_at: new Date().toISOString(),
  owner: true,
  keep: 10,
}
const first = {
  id: '0190a000-0000-7000-8000-000000000001',
  method: 'POST',
  path: '/',
  query: '',
  content_type: 'application/json',
  size: 17,
  received_at: new Date().toISOString(),
}

const json = (route: Route, body: unknown, status = 200) =>
  route.fulfill({ status, contentType: 'application/json', body: JSON.stringify(body) })

async function signedIn(page: Page, signed = true) {
  await page.route('**/api/auth/me', (r) =>
    signed ? json(r, user) : json(r, { error: { code: 'UNAUTHORIZED', message: 'no' } }, 401),
  )
}

test('a signed-out visitor is sent to sign-in and comes back after the email code', async ({ page }) => {
  let signed = false
  await page.route('**/api/auth/me', (r) =>
    signed ? json(r, user) : json(r, { error: { code: 'UNAUTHORIZED', message: 'no' } }, 401),
  )
  await page.route('**/api/auth/email', (r) => r.fulfill({ status: 204 }))
  await page.route('**/api/auth/email/verify', (r) => {
    expect(r.request().postDataJSON()).toEqual({ email: user.email, code: '12345678' })
    signed = true
    return json(r, user)
  })
  await page.route('**/api/endpoints', (r) => json(r, { endpoints: [] }))

  await page.goto('/app')
  await expect(page).toHaveURL(/\/signin\?return_to=%2Fapp$/)
  await page.getByLabel('Email').fill(user.email)
  await page.getByRole('button', { name: 'Email me a code' }).click()
  // Pasted with a space, as codes often are: the last digit signs in.
  await page.getByLabel(/Code sent to/).fill('1234 5678')

  await expect(page).toHaveURL(/\/app$/)
  await expect(page.getByRole('heading', { name: 'Your endpoint' })).toBeVisible()
})

test('a wrong code says so and keeps the visitor on sign-in', async ({ page }) => {
  await signedIn(page, false)
  await page.route('**/api/auth/email', (r) => r.fulfill({ status: 204 }))
  await page.route('**/api/auth/email/verify', (r) =>
    json(r, { error: { code: 'INVALID_CODE', message: 'The code is wrong or has expired.' } }, 401),
  )
  await page.goto('/signin')
  await page.getByLabel('Email').fill(user.email)
  await page.getByRole('button', { name: 'Email me a code' }).click()
  await page.getByLabel(/Code sent to/).fill('00000000')
  await expect(page.getByRole('alert')).toHaveText('The code is wrong or has expired.')
  // Empty and focused, ready for another try.
  await expect(page.getByLabel(/Code sent to/)).toHaveValue('')
  await expect(page.getByLabel(/Code sent to/)).toBeFocused()
  await expect(page).toHaveURL(/\/signin/)
})

test('provider sign-in keeps the return path', async ({ page }) => {
  await signedIn(page, false)
  await page.goto('/signin?return_to=%2Fapp%2Fe%2Fabc')
  await expect(page.getByRole('link', { name: 'GitHub' })).toHaveAttribute(
    'href',
    '/api/auth/oauth/github?return_to=%2Fapp%2Fe%2Fabc',
  )
})

test('sign-in refuses to return to another site', async ({ page }) => {
  await signedIn(page, false)
  await page.goto('/signin?return_to=%2F%2Fevil.example')
  await expect(page.getByRole('link', { name: 'Google' })).toHaveAttribute(
    'href',
    '/api/auth/oauth/google?return_to=%2Fapp',
  )
})

test('a failed provider sign-in is explained', async ({ page }) => {
  await signedIn(page, false)
  await page.goto('/signin?auth_error=SIGN_IN_FAILED')
  await expect(page.getByRole('alert')).toContainText('cancelled or failed')
})

test('a free user creates one endpoint, then the form goes away', async ({ page }) => {
  await signedIn(page)
  const endpoints: object[] = []
  await page.route('**/api/endpoints', async (r) => {
    if (r.request().method() === 'POST') {
      const created = { ...endpoint, name: r.request().postDataJSON().name, callback_count: 0, last_callback_at: null }
      endpoints.unshift(created)
      return json(r, created, 201)
    }
    return json(r, { endpoints })
  })

  await page.goto('/app')
  await expect(page.getByText('No endpoint yet')).toBeVisible()
  await page.getByLabel('Name (optional)').fill('Stripe staging')
  await page.getByRole('button', { name: 'Create endpoint' }).click()

  const item = page.getByRole('list', { name: 'Endpoints' }).getByRole('listitem')
  await expect(item).toHaveCount(1)
  await expect(item).toContainText('Stripe staging')
  await expect(item).toContainText(endpoint.url)
  await expect(page.getByRole('button', { name: 'Create endpoint' })).toBeHidden()
})

test('the inspector shows a request and picks up new ones', async ({ page, context }) => {
  await signedIn(page)
  let pending = [] as (typeof first)[]
  await page.route(`**/api/endpoints/${endpoint.id}`, (r) => json(r, endpoint))
  await page.route(`**/api/endpoints/${endpoint.id}/callbacks*`, (r) => {
    const after = new URL(r.request().url()).searchParams.get('after')
    if (!after) return json(r, { callbacks: [first] })
    const fresh = pending
    pending = []
    return json(r, { callbacks: fresh })
  })
  await page.route(`**/api/endpoints/${endpoint.id}/callbacks/*`, (r) =>
    json(r, {
      ...first,
      headers: { 'Content-Type': ['application/json'], 'X-Signature': ['abc123'] },
      body: '{"hello":"world"}',
      body_encoding: 'utf8',
      remote_addr: '203.0.113.7',
    }),
  )

  await page.goto(`/e/${endpoint.id}`)
  const detail = page.getByRole('region', { name: 'Request detail' })
  await expect(detail).toContainText('X-Signature')
  // The body shows as it arrived; Format pretty-prints it, Copy always takes it formatted.
  await expect(detail.locator('pre')).toHaveText('{"hello":"world"}')
  await detail.getByRole('button', { name: 'Format' }).click()
  await expect(detail.locator('pre')).toHaveText('{\n  "hello": "world"\n}')
  await context.grantPermissions(['clipboard-read', 'clipboard-write'])
  await detail.getByRole('button', { name: 'Format' }).click()
  await detail.getByRole('button', { name: 'Copy' }).click()
  expect(await page.evaluate(() => navigator.clipboard.readText())).toBe('{\n  "hello": "world"\n}')

  pending = [{ ...first, id: '0190a000-0000-7000-8000-000000000002', method: 'PUT', path: '/orders' }]
  const requests = page.getByRole('list', { name: 'Received requests' }).getByRole('button')
  await expect(requests).toHaveCount(2)
  await expect(requests.first()).toContainText('PUT')
})

// The server keeps only an endpoint's newest 10 (MaxCallbacksPerEndpoint):
// the list must drop the ones it deleted instead of offering "request gone".
test('the inspector lists only the requests the server still keeps', async ({ page }) => {
  await signedIn(page)
  const id = (n: number) => `0190a000-0000-7000-8000-${String(n).padStart(12, '0')}`
  const kept = Array.from({ length: 10 }, (_, i) => ({ ...first, id: id(10 - i), path: `/${10 - i}` }))
  let pending = [] as (typeof first)[]
  await page.route(`**/api/endpoints/${endpoint.id}`, (r) => json(r, endpoint))
  await page.route(`**/api/endpoints/${endpoint.id}/callbacks*`, (r) => {
    if (!new URL(r.request().url()).searchParams.get('after')) return json(r, { callbacks: kept })
    const fresh = pending
    pending = []
    return json(r, { callbacks: fresh })
  })
  await page.route(`**/api/endpoints/${endpoint.id}/callbacks/*`, (r) =>
    json(r, { ...first, headers: {}, body: '{}', body_encoding: 'utf8', remote_addr: '203.0.113.7' }),
  )

  await page.goto(`/e/${endpoint.id}`)
  const requests = page.getByRole('list', { name: 'Received requests' }).getByRole('button')
  await expect(requests).toHaveCount(10)

  pending = [{ ...first, id: id(11), path: '/11' }]
  await expect(requests.first()).toContainText('/11')
  await expect(requests).toHaveCount(10)
  await expect(requests.last()).toContainText('/2')
})

test('anyone with the link sees the requests but cannot change the endpoint', async ({ page }) => {
  await signedIn(page, false)
  await page.route(`**/api/endpoints/${endpoint.id}`, (r) => json(r, { ...endpoint, owner: false }))
  await page.route(`**/api/endpoints/${endpoint.id}/callbacks*`, (r) => json(r, { callbacks: [first] }))
  await page.route(`**/api/endpoints/${endpoint.id}/callbacks/*`, (r) =>
    json(r, { ...first, headers: {}, body: '{}', body_encoding: 'utf8', remote_addr: '203.0.113.7' }),
  )

  await page.goto(`/e/${endpoint.id}`)
  await expect(page.getByRole('list', { name: 'Received requests' }).getByRole('button')).toHaveCount(1)
  await expect(page.getByRole('button', { name: 'Delete endpoint' })).toHaveCount(0)
  await expect(page.getByRole('button', { name: 'Clear requests' })).toHaveCount(0)
  await expect(page.getByRole('link', { name: 'Get your own endpoint' })).toBeVisible()
})

test('the owner deletes the endpoint only after confirming, and a failure is explained', async ({ page }) => {
  await signedIn(page)
  const deletes: number[] = []
  let failNext = true
  await page.route(`**/api/endpoints/${endpoint.id}`, (r) => {
    if (r.request().method() !== 'DELETE') return json(r, endpoint)
    deletes.push(1)
    if (failNext) {
      failNext = false
      return json(r, { error: { code: 'INTERNAL_ERROR', message: 'boom' } }, 500)
    }
    return r.fulfill({ status: 204 })
  })
  await page.route(`**/api/endpoints/${endpoint.id}/callbacks*`, (r) => json(r, { callbacks: [] }))
  await page.route('**/api/endpoints', (r) => json(r, { endpoints: [] }))

  await page.goto(`/e/${endpoint.id}`)
  const dialog = page.getByRole('dialog', { name: 'Delete endpoint' })

  // Cancel sends nothing.
  await page.getByRole('button', { name: 'Delete endpoint' }).click()
  await expect(dialog).toBeVisible()
  await dialog.getByRole('button', { name: 'Cancel' }).click()
  await expect(dialog).toBeHidden()
  expect(deletes).toHaveLength(0)

  // A failed delete keeps the dialog open and says why.
  await page.getByRole('button', { name: 'Delete endpoint' }).click()
  await dialog.getByRole('button', { name: 'Delete endpoint' }).click()
  await expect(dialog.getByRole('alert')).toBeVisible()
  await expect(dialog).toBeVisible()

  await dialog.getByRole('button', { name: 'Delete endpoint' }).click()
  await expect(page).toHaveURL(/\/app$/)
  expect(deletes).toHaveLength(2)
})

test('a German visitor signs in and stays in German', async ({ page }) => {
  let signed = false
  await page.route('**/api/auth/me', (r) =>
    signed ? json(r, user) : json(r, { error: { code: 'UNAUTHORIZED', message: 'no' } }, 401),
  )
  await page.route('**/api/auth/email', (r) => r.fulfill({ status: 204 }))
  await page.route('**/api/auth/email/verify', (r) => {
    signed = true
    return json(r, user)
  })
  await page.route('**/api/endpoints', (r) => json(r, { endpoints: [] }))

  await page.goto('/de/app')
  await expect(page).toHaveURL(/\/de\/signin\?return_to=%2Fde%2Fapp$/)
  await expect(page.locator('html')).toHaveAttribute('lang', 'de')
  await page.getByLabel('E-Mail').fill(user.email)
  await page.getByRole('button', { name: 'Code per E-Mail senden' }).click()
  await page.getByLabel(/Code gesendet an/).fill('12345678')

  await expect(page).toHaveURL(/\/de\/app$/)
  await expect(page.getByRole('heading', { name: 'Dein Endpoint' })).toBeVisible()
})

test('API errors are shown in the page language, not the API one', async ({ page }) => {
  await signedIn(page, false)
  await page.route('**/api/auth/email', (r) => r.fulfill({ status: 204 }))
  await page.route('**/api/auth/email/verify', (r) =>
    json(r, { error: { code: 'INVALID_CODE', message: 'The code is wrong or has expired.' } }, 401),
  )
  await page.goto('/pt-BR/signin')
  await page.getByLabel('E-mail').fill(user.email)
  await page.getByRole('button', { name: 'Enviar código por e-mail' }).click()
  await page.getByLabel(/Código enviado para/).fill('00000000')
  await expect(page.getByRole('alert')).toHaveText('O código está errado ou expirou.')
})

test('provider sign-in in Portuguese comes back to the Portuguese app', async ({ page }) => {
  await signedIn(page, false)
  await page.goto('/pt-BR/signin')
  await expect(page.getByRole('link', { name: 'GitHub' })).toHaveAttribute(
    'href',
    '/api/auth/oauth/github?return_to=%2Fpt-BR%2Fapp',
  )
})

test("a failed provider sign-in is explained in the visitor's language", async ({ page }) => {
  await signedIn(page, false)
  // Where the backend sends a failed sign-in that started on /pt-BR/.
  await page.goto('/pt-BR/signin?auth_error=SIGN_IN_FAILED&return_to=%2Fpt-BR%2Fapp')
  await expect(page.getByRole('alert')).toHaveText('O login foi cancelado ou falhou. Tente de novo.')
  await expect(page.getByRole('link', { name: 'GitHub' })).toHaveAttribute(
    'href',
    '/api/auth/oauth/github?return_to=%2Fpt-BR%2Fapp',
  )
})

test('a self-hosted server opens the app without sign-in and offers no sign-out', async ({ page }) => {
  await page.route('**/api/auth/me', (r) => json(r, { id: 'local', email: '', self_hosted: true, limits }))
  await page.route('**/api/endpoints', (r) => json(r, { endpoints: [] }))
  await page.goto('/app')
  await expect(page).toHaveURL(/\/app$/)
  await expect(page.getByRole('button', { name: 'Sign out' })).toHaveCount(0)
})

test('the app states the limits the server is configured with', async ({ page }) => {
  const custom = { ...limits, endpoints_per_user: 3, requests_per_endpoint: 500, request_retention: 7 * 86400 }
  await page.route('**/api/auth/me', (r) => json(r, { ...user, limits: custom }))
  await page.route('**/api/endpoints', (r) => json(r, { endpoints: [] }))
  await page.goto('/app')
  await expect(page.getByText('Endpoints per account: 3 · Requests kept per endpoint: 500 · Kept for: 7 days')).toBeVisible()
})

test('an unknown address shows a not-found page with a way home', async ({ page }) => {
  await page.goto('/.env')
  await expect(page.getByRole('heading', { name: 'Page not found' })).toBeVisible()
  await expect(page.getByRole('link', { name: 'Go to the home page' })).toHaveAttribute('href', '/')
})

test('a server failure shows an error page that offers to try again', async ({ page }) => {
  await page.route('**/api/auth/me', (r) =>
    json(r, { error: { code: 'INTERNAL_ERROR', message: 'internal error' } }, 500),
  )
  await page.goto('/app')
  await expect(page.getByRole('heading', { name: 'Something went wrong' })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Try again' })).toBeVisible()
})

test('signing out asks first, and cancelling keeps the user signed in', async ({ page }) => {
  await signedIn(page)
  await page.route('**/api/endpoints', (r) => json(r, { endpoints: [] }))
  let signedOut = false
  await page.route('**/api/auth/signout', (r) => {
    signedOut = true
    return r.fulfill({ status: 204 })
  })

  await page.goto('/app')
  await page.getByRole('button', { name: 'Sign out' }).click()
  const dialog = page.getByRole('dialog', { name: 'Sign out' })
  await dialog.getByRole('button', { name: 'Cancel' }).click()
  await expect(dialog).toBeHidden()
  expect(signedOut).toBe(false)

  await page.getByRole('button', { name: 'Sign out' }).click()
  await dialog.getByRole('button', { name: 'Sign out' }).click()
  await expect(page).toHaveURL(/\/$/)
  expect(signedOut).toBe(true)
})

for (const width of [360, 390]) {
  test(`the app's top bar fits a ${width} px phone`, async ({ page }) => {
    await signedIn(page)
    await page.route('**/api/endpoints', (r) => json(r, { endpoints: [] }))
    await page.setViewportSize({ width, height: 800 })
    await page.goto('/app')
    await expect(page.getByRole('button', { name: 'Sign out' })).toBeVisible()
    await page.evaluate(() => document.fonts.ready)
    const overflow = await page.evaluate(
      () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
    )
    expect(overflow).toBeLessThanOrEqual(0)
  })
}

for (const prefix of ['', '/pt-BR', '/de']) {
  for (const owner of [true, false]) {
    test(`the shared endpoint page fits a 360 px phone at ${prefix || '/'} (${owner ? 'owner' : 'visitor'})`, async ({ page }) => {
      await signedIn(page, owner)
      await page.route(`**/api/endpoints/${endpoint.id}`, (r) => json(r, { ...endpoint, owner }))
      await page.route(`**/api/endpoints/${endpoint.id}/callbacks*`, (r) => json(r, { callbacks: [first] }))
      await page.route(`**/api/endpoints/${endpoint.id}/callbacks/*`, (r) =>
        json(r, { ...first, headers: {}, body: '{}', body_encoding: 'utf8', remote_addr: '203.0.113.7' }),
      )
      await page.setViewportSize({ width: 360, height: 800 })
      await page.goto(`${prefix}/e/${endpoint.id}`)
      await expect(page.getByRole('heading', { level: 1 })).toBeVisible()
      await page.evaluate(() => document.fonts.ready)
      const overflow = await page.evaluate(
        () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
      )
      expect(overflow).toBeLessThanOrEqual(0)
    })
  }
}
