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
  const answer = page.getByText(/Anyone with your endpoint's link/)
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

test('each language has its page, linking to the others', async ({ page }) => {
  await page.goto('/pt-BR/')
  await expect(page.locator('html')).toHaveAttribute('lang', 'pt-BR')
  await expect(page.getByRole('heading', { level: 1 })).toContainText('enviam para você')
  await expect(page.getByRole('link', { name: 'Crie seu endpoint' }).first()).toHaveAttribute('href', '/pt-BR/signin')

  // The switch sits in the top bar, closed until asked.
  const menu = page.getByRole('banner').getByRole('button', { name: 'Idioma: Português' })
  await expect(page.getByRole('link', { name: 'Deutsch' })).toBeHidden()
  await menu.click()
  await page.getByRole('link', { name: 'Deutsch' }).click()
  await expect(page).toHaveURL(/\/de\/$/)
  await expect(page.getByRole('heading', { level: 1 })).toContainText('dir schicken')
  await page.getByRole('button', { name: 'Sprache: Deutsch' }).click()
  await expect(page.getByRole('link', { name: 'English' })).toHaveAttribute('href', '/')
  await page.keyboard.press('Escape')
  await expect(page.getByRole('link', { name: 'English' })).toBeHidden()
})

// The default phone (412 px) hides overflow that narrower phones show: every
// language's top bar must fit the narrow ones too.
for (const width of [360, 390]) {
  for (const prefix of ['/', '/pt-BR/', '/de/']) {
    test(`the landing page fits a ${width} px phone at ${prefix}`, async ({ page }) => {
      await page.setViewportSize({ width, height: 800 })
      await page.goto(prefix)
      await page.evaluate(() => document.fonts.ready)
      const overflow = await page.evaluate(
        () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
      )
      expect(overflow).toBeLessThanOrEqual(0)
    })
  }
}

test('the sound toggle keeps its name on a phone', async ({ page }) => {
  await page.setViewportSize({ width: 360, height: 800 })
  const sound = page.getByRole('button', { name: 'Sound', exact: true })
  await expect(sound).toBeVisible()
  await expect(sound).toHaveAttribute('aria-pressed', 'false')
})

test('a returning visitor with sound on hears the first click', async ({ page }) => {
  // Browsers start an AudioContext made outside a click suspended; only
  // resume() from a click lets it play.
  await page.addInitScript(() => {
    localStorage.setItem('cmb_sound', 'on')
    const w = window as unknown as { resumed: number; AudioContext: unknown }
    w.resumed = 0
    const node = () => ({ connect: (n: unknown) => n, start() {}, stop() {}, frequency: param(), gain: param() })
    const param = () => ({ setValueAtTime() {}, exponentialRampToValueAtTime() {} })
    w.AudioContext = class {
      state = 'suspended'
      currentTime = 0
      destination = {}
      createOscillator = node
      createGain = node
      resume() {
        w.resumed++
        this.state = 'running'
        return Promise.resolve()
      }
    }
  })
  await page.reload()
  await page.getByRole('link', { name: /get started/i }).first().hover()
  await page.getByRole('button', { name: 'Sound', exact: true }).click()
  expect(await page.evaluate(() => (window as unknown as { resumed: number }).resumed)).toBeGreaterThan(0)
})

test('with reduced motion, the page shows its text at once', async ({ page }) => {
  await page.emulateMedia({ reducedMotion: 'reduce' })
  await page.reload()
  // The typed terminal's last line waited 3.3 s before its delays were dropped.
  const last = page.locator('.type .line').last()
  await last.scrollIntoViewIfNeeded()
  await expect(last).not.toHaveCSS('clip-path', 'inset(0px 100% 0px 0px)', { timeout: 1000 })
  await expect(page.locator('h1 .word').last()).toHaveCSS('opacity', '1', { timeout: 300 })
})

test('a chapter dot only reacts on the dot, not on the page beside it', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 })
  const link = page.locator('.chapters a').first()
  const dot = link.locator('.chapter-dot')
  const [a, d] = [await link.boundingBox(), await dot.boundingBox()]
  // The hidden label used to widen the link about 150 px over the content.
  expect(a!.width).toBeLessThanOrEqual(d!.width + 1)
})

test('only the landing page loads the display font', async ({ page }) => {
  const orbitron = page.locator('link[rel="stylesheet"][href*="Orbitron"]')
  await expect(orbitron).toHaveCount(1)
  await page.goto('/signin')
  await expect(page.getByRole('heading').first()).toBeVisible()
  await expect(orbitron).toHaveCount(0)
})

test('sound on without Web Audio stays silent instead of throwing', async ({ page }) => {
  await page.addInitScript(() => {
    localStorage.setItem('cmb_sound', 'on')
    ;(window as unknown as { AudioContext: unknown }).AudioContext = class {
      constructor() {
        throw new Error('no audio here')
      }
    }
  })
  const errors: string[] = []
  page.on('pageerror', (e) => errors.push(e.message))
  await page.reload()
  await page.getByRole('link', { name: /get started/i }).first().hover()
  await page.getByRole('button', { name: 'Sound', exact: true }).click()
  expect(errors).toEqual([])
})

test('the scene counter and the terminal title are translated', async ({ page }) => {
  await page.goto('/de/')
  await expect(page.locator('.scene-no').first()).toContainText('Szene')
  await expect(page.locator('.window-title').first()).toHaveText('Terminal')
})

test('the ticker loops without a jump', async ({ page }) => {
  // The animation moves the track by half its width: that must be exactly one copy.
  const [half, copy] = await page.locator('.ticker-track').evaluate((t) => {
    const s = [...t.children] as HTMLElement[]
    return [t.scrollWidth / 2, s[s.length / 2].offsetLeft - s[0].offsetLeft]
  })
  expect(Math.abs(half - copy)).toBeLessThanOrEqual(1)
})

test('a skipped intro stops counting', async ({ page }) => {
  await page.evaluate(() => sessionStorage.clear())
  await page.reload()
  const pct = page.locator('.intro-pct b')
  await page.locator('.intro').click()
  const at = await pct.textContent()
  await page.waitForTimeout(300)
  await expect(pct).toHaveText(at!)
})

test('the landing never redefines an animation the app uses', async ({ page }) => {
  // Keyframe names are global: the landing's stylesheet stays loaded after a
  // visit, and a same-named animation would replace the app's one.
  const names = await page.evaluate(() =>
    [...document.styleSheets]
      .filter((s) => !s.href || s.href.startsWith(location.origin))
      .flatMap((s) => [...s.cssRules])
      .filter((r) => r instanceof CSSKeyframesRule)
      .map((r) => (r as CSSKeyframesRule).name),
  )
  expect(names.filter((n, i) => names.indexOf(n) !== i)).toEqual([])
})
