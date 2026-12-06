import { expect, test } from '@playwright/test'

test.beforeEach(async ({ page }) => {
  await page.goto('/')
})

test('hero explains the product and leads to sign-in', async ({ page }) => {
  await expect(page).toHaveTitle(/callmeback/)
  await expect(page.getByRole('heading', { level: 1 })).toContainText('send you')
  const cta = page.getByRole('link', { name: 'Create your endpoint' }).first()
  await expect(cta).toHaveAttribute('href', '/signin')
})

test('offers every sign-in method', async ({ page }) => {
  for (const method of ['email', 'github', 'google', 'microsoft']) {
    await expect(page.locator(`a[href="/signin?method=${method}"]`)).toBeVisible()
  }
})

test('demo inspector shows the selected request', async ({ page }) => {
  // Freeze the simulated feed so the selection isn't replaced mid-test.
  await page.emulateMedia({ reducedMotion: 'reduce' })
  await page.reload()

  const requests = page.getByRole('list', { name: 'Received requests' }).getByRole('button')
  await expect(requests).toHaveCount(3)
  await requests.nth(1).click()
  await expect(requests.nth(1)).toHaveAttribute('aria-pressed', 'true')
  await expect(page.locator('.demo-detail')).toContainText('GET')
})

test('FAQ answers open on click', async ({ page }) => {
  const question = page.getByText('Who can see my requests?')
  const answer = page.getByText(/Only you, after you sign in/)
  await expect(answer).toBeHidden()
  await question.click()
  await expect(answer).toBeVisible()
})

test('page never scrolls sideways', async ({ page }) => {
  const overflow = await page.evaluate(
    () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
  )
  expect(overflow).toBeLessThanOrEqual(0)
})
