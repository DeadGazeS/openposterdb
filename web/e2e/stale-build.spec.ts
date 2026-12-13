import { test, expect, type Page } from '@playwright/test'

// A tab left open across a deploy, already signed in: every navigation, not
// only the one after logging in, must reach its page on the new build.

type Marked = Window & { stalePage?: boolean }

async function signIn(page: Page) {
  await page.request.post('/api/auth/setup', { data: { username: 'admin', password: 'testpassword123' } })
  await page.goto('/login')
  await page.locator('#username').fill('admin')
  await page.locator('#password').fill('testpassword123')
  await page.locator('button[type="submit"]').click()
  await expect(page).toHaveURL(/\/admin/)
  await expect(page.getByTestId('page-title')).toBeVisible()
}

async function openGlobalImageSettings(page: Page) {
  await page.getByRole('button', { name: 'Settings', exact: true }).click()
  await page.getByRole('link', { name: 'Global Image Settings', exact: true }).click()
}

const marked = (page: Page) => page.evaluate(() => (window as Marked).stalePage ?? false)

test.describe('a signed-in tab from an older build', () => {
  test('a sidebar link whose page file is gone loads that page fresh', async ({ page }) => {
    await signIn(page)
    await page.evaluate(() => ((window as Marked).stalePage = true))

    // The deploy removed the settings page's file: the server answers 404.
    let blocked = 0
    await page.route(/\/assets\/SettingsView-[^/]*\.js$/, (route) =>
      blocked++ === 0 ? route.fulfill({ status: 404, body: '404 page not found' }) : route.continue(),
    )
    await openGlobalImageSettings(page)

    await expect(page).toHaveURL(/\/admin\/settings\/image/)
    await expect.poll(() => marked(page)).toBe(false)
    await expect(page.getByTestId('page-title')).toBeVisible()
    expect(blocked).toBeGreaterThan(0)
  })

  test('after the tab noticed a new build, a sidebar link loads its page fresh', async ({ page }) => {
    await signIn(page)
    await page.evaluate(() => ((window as Marked).stalePage = true))

    await page.route(
      (url) => url.pathname === '/',
      async (route) => {
        if (route.request().resourceType() !== 'fetch') return route.continue()
        const res = await route.fetch()
        const html = (await res.text()).replace(/\/assets\/index-[^"]+\.js/, '/assets/index-newbuild.js')
        return route.fulfill({ response: res, body: html })
      },
    )
    const checked = page.waitForResponse((r) => new URL(r.url()).pathname === '/' && r.request().resourceType() === 'fetch')
    await page.evaluate(() => document.dispatchEvent(new Event('visibilitychange')))
    await checked
    expect(await marked(page)).toBe(true)

    await openGlobalImageSettings(page)
    await expect(page).toHaveURL(/\/admin\/settings\/image/)
    await expect.poll(() => marked(page)).toBe(false)
    await expect(page.getByTestId('page-title')).toBeVisible()
  })
})
