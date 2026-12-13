import { test, expect } from '@playwright/test'

test.describe('login flow', () => {
  // Setup is assumed to be done by the setup-flow project dependency

  test('login with valid credentials', async ({ page, request }) => {
    // Ensure admin exists via API
    await request.post('/api/auth/setup', {
      data: { username: 'admin', password: 'testpassword123' },
    })

    await page.goto('/login')
    await page.fill('#username', 'admin')
    await page.fill('#password', 'testpassword123')
    await page.click('button[type="submit"]')

    await expect(page).toHaveURL(/\/admin/)
  })

  test('a tab from an older build still lands on the next page after login', async ({ page, request }) => {
    await request.post('/api/auth/setup', {
      data: { username: 'admin', password: 'testpassword123' },
    })
    await page.goto('/login')
    await page.locator('#username').fill('admin')
    await page.locator('#password').fill('testpassword123')
    // Gone after a full page load, kept by an in-page navigation.
    await page.evaluate(() => ((window as unknown as { stalePage: boolean }).stalePage = true))

    // After a deploy the next page's file is gone: the first script the
    // logged-in page asks for gets a 404, as the server answers for it.
    let blocked = 0
    await page.route(/\/assets\/[^/]*\.js$/, (route) =>
      blocked++ === 0 ? route.fulfill({ status: 404, body: '404 page not found' }) : route.continue(),
    )
    await page.locator('button[type="submit"]').click()

    // The app loads the page fresh; the admin session survives via its cookie.
    await expect(page).toHaveURL(/\/admin/)
    await expect(page.getByTestId('page-title')).toBeVisible()
    expect(await page.evaluate(() => (window as unknown as { stalePage?: boolean }).stalePage ?? false)).toBe(false)
  })

  test('a tab that comes back into view after a deploy keeps its input and loads the new build on the next page', async ({
    page,
    request,
  }) => {
    await request.post('/api/auth/setup', {
      data: { username: 'admin', password: 'testpassword123' },
    })
    await page.goto('/login')
    await page.locator('#username').fill('admin')
    await page.evaluate(() => ((window as unknown as { stalePage: boolean }).stalePage = true))

    // The server's page now names a different entry script: a new build.
    await page.route(
      (url) => url.pathname === '/',
      async (route) => {
        if (route.request().resourceType() !== 'fetch') return route.continue()
        const res = await route.fetch()
        const html = (await res.text()).replace(/\/assets\/index-[^"]+\.js/, '/assets/index-newbuild.js')
        return route.fulfill({ response: res, body: html })
      },
    )
    const checked = page.waitForResponse((res) => new URL(res.url()).pathname === '/' && res.request().resourceType() === 'fetch')
    await page.evaluate(() => document.dispatchEvent(new Event('visibilitychange')))
    await checked

    // Coming back to the tab does not reload it: what was typed stays.
    await expect(page.locator('#username')).toHaveValue('admin')
    expect(await page.evaluate(() => (window as unknown as { stalePage?: boolean }).stalePage)).toBe(true)

    // The next navigation loads the new build fresh.
    await page.locator('#password').fill('testpassword123')
    await page.locator('button[type="submit"]').click()
    await expect(page).toHaveURL(/\/admin/)
    await expect(page.getByTestId('page-title')).toBeVisible()
    await expect
      .poll(() => page.evaluate(() => (window as unknown as { stalePage?: boolean }).stalePage ?? false))
      .toBe(false)
  })

  test('login with invalid credentials shows error', async ({ page, request }) => {
    // Ensure admin exists
    await request.post('/api/auth/setup', {
      data: { username: 'admin', password: 'testpassword123' },
    })

    await page.goto('/login')
    await page.fill('#username', 'admin')
    await page.fill('#password', 'wrongpassword')
    await page.click('button[type="submit"]')

    await expect(page.locator('.text-destructive')).toBeVisible()
  })

  test('logout redirects to /login', async ({ page, request }) => {
    // Setup and login via API
    await request.post('/api/auth/setup', {
      data: { username: 'admin', password: 'testpassword123' },
    })

    await page.goto('/login')
    await page.fill('#username', 'admin')
    await page.fill('#password', 'testpassword123')
    await page.click('button[type="submit"]')
    await expect(page).toHaveURL(/\/admin/)

    // Click logout in sidebar
    await page.click('text=Sign out')
    await expect(page).toHaveURL(/\/login/)
  })

  test('accessing /admin/keys when logged out redirects to /login', async ({ page }) => {
    await page.goto('/admin/keys')
    await expect(page).toHaveURL(/\/login|\/setup/)
  })
})
