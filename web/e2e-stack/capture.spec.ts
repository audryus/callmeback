import { execFileSync } from 'node:child_process'
import { expect, test } from '@playwright/test'

// A request sent to /c/{id} goes through the Go server into Postgres and
// shows up in the public inspector, exactly as it was sent.

const db = process.env.CALLMEBACK_TEST_DATABASE_URL ?? ''

function sql(query: string): string {
  return execFileSync('psql', [db, '-tAqc', query], { encoding: 'utf8' }).trim()
}

let id = ''

test.beforeAll(() => {
  // Signing in goes through Supabase, so the endpoint is made in the database.
  id = sql(
    "INSERT INTO callmeback.endpoints (id, user_id, name) VALUES (gen_random_uuid(), gen_random_uuid(), 'e2e') RETURNING id",
  )
})

test.afterAll(() => {
  if (id) sql(`DELETE FROM callmeback.endpoints WHERE id = '${id}'`)
})

test('a callback sent to the endpoint shows up in the inspector as it was sent', async ({ page, request }) => {
  await page.goto(`/e/${id}`)
  await expect(page.getByText('Waiting for the first request')).toBeVisible()

  const sent = await request.post(`/c/${id}/orders?source=e2e`, {
    data: { order: 42, paid: true },
    headers: { 'X-Signature': 'sig-abc123' },
  })
  expect(sent.status()).toBe(200)

  // The page polls for new requests.
  const requests = page.getByRole('list', { name: 'Received requests' }).getByRole('button')
  await expect(requests).toHaveCount(1)
  await expect(requests.first()).toContainText('POST')
  await expect(requests.first()).toContainText('/orders?source=e2e')

  const detail = page.getByRole('region', { name: 'Request detail' })
  await expect(detail).toContainText('X-Signature')
  await expect(detail).toContainText('sig-abc123')
  await expect(detail.locator('pre')).toHaveText('{"order":42,"paid":true}')

  // Seen by a visitor, not the owner: nothing to change it with.
  await expect(page.getByRole('button', { name: 'Delete endpoint' })).toHaveCount(0)
})
