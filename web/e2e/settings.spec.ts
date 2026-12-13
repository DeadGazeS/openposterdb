import { test, expect, type Page } from '@playwright/test'
import { selectOption, resetGlobalSettings } from './helpers'

test.describe('settings', () => {
  test.beforeEach(async ({ page, request }) => {
    // Ensure admin exists and login
    await request.post('/api/auth/setup', {
      data: { username: 'admin', password: 'testpassword123' },
    })

    const loginRes = await request.post('/api/auth/login', {
      data: { username: 'admin', password: 'testpassword123' },
    })
    const { token } = await loginRes.json()

    // Reset settings to known defaults so tests start from a deterministic state
    await resetGlobalSettings(request, token)

    await page.goto('/login')
    await page.fill('#username', 'admin')
    await page.fill('#password', 'testpassword123')
    await page.click('button[type="submit"]')
    await expect(page).toHaveURL(/\/admin/)

    // Navigate to the Settings group (expand the sidebar collapsible)
    await page.click('text=Settings')
    await page.getByRole('link', { name: 'API', exact: true }).click()
    await expect(page).toHaveURL(/\/admin\/settings\/api/)
  })

  /** The settings form lives on the Image section. */
  async function goToImage(page: Page) {
    await page.getByRole('link', { name: 'Global Image Settings', exact: true }).click()
    await expect(page).toHaveURL(/\/admin\/settings\/image/)
  }

  test('settings page loads with heading', async ({ page }) => {
    await expect(page.getByTestId('page-title')).toContainText('API')

    // The Image section holds the actual settings form.
    await goToImage(page)
    await expect(page.getByTestId('page-title')).toContainText('Image')
    await expect(page.getByRole('heading', { name: 'Global Image Settings' })).toBeVisible()
  })

  test('artwork source list is visible', async ({ page }) => {
    await goToImage(page)
    await expect(page.getByTestId('artwork-source-f')).toBeVisible()
  })

  test('language and textless options are always enabled', async ({ page }) => {
    await goToImage(page)
    await expect(page.getByTestId('lang-select')).toBeVisible()
    await expect(page.getByTestId('lang-select')).toBeEnabled()
    // Textless sits with the artwork sources in the general image settings.
    await expect(page.getByTestId('textless-checkbox')).toBeVisible()
    await expect(page.getByTestId('textless-checkbox')).toBeEnabled()
  })

  test('changes are only saved when Save is clicked', async ({ page }) => {
    await goToImage(page)

    await page.getByTestId('artwork-up-f').click()

    // The form becomes dirty (Discard appears) but nothing persists on its own.
    await expect(page.getByTestId('discard-settings-button')).toBeVisible()
    await expect(page.locator('text=Saved')).toBeHidden()

    // Saving is explicit — the confirmation only appears after clicking Save.
    await page.getByTestId('save-settings-button').click()
    await expect(page.locator('text=Saved')).toBeVisible({ timeout: 5000 })
  })

  test('fanart options persist after save and reload', async ({ page }) => {
    await goToImage(page)

    // Move Fanart.tv above TMDB and tick textless. The reset leaves the
    // default order (t,f,v), so the move is what puts Fanart.tv first.
    await expect(page.getByTestId('artwork-source-f')).toContainText(/^2Fanart/)
    await page.getByTestId('artwork-up-f').click()
    await page.getByTestId('textless-checkbox').check()
    await page.getByTestId('save-settings-button').click()
    await expect(page.locator('text=Saved')).toBeVisible({ timeout: 5000 })

    // Reload page
    await page.reload()
    await expect(page.getByTestId('page-title')).toContainText('Image')

    // Fanart.tv first, textless still ticked
    await expect(page.getByTestId('artwork-source-f')).toContainText(/^1Fanart/)
    await expect(page.getByTestId('textless-checkbox')).toBeChecked()
  })

  test('refresh button is visible and clickable', async ({ page }) => {
    const refreshButton = page.locator('button:has-text("Refresh")')
    await expect(refreshButton).toBeVisible()

    await refreshButton.click()
    await expect(refreshButton).toBeVisible()
  })

  test('rating order and colour tabs are visible', async ({ page }) => {
    await goToImage(page)
    await page.getByTestId('form-tab-rating-order').click()
    await expect(page.getByRole('tabpanel').getByText('Rating Order', { exact: true })).toBeVisible()
    await page.getByTestId('form-tab-rating-colours').click()
    await expect(page.getByRole('tabpanel').getByText('Rating Colours', { exact: true })).toBeVisible()
  })

  test('ratings count is driven by the layout grid', async ({ page }) => {
    await goToImage(page)
    await page.getByTestId('form-tab-poster').click()

    // The default poster layout is 3 badges across one bottom row.
    const layoutEditor = page.getByTestId('poster-layout-editor')
    await expect(layoutEditor).toBeVisible()
    await expect(layoutEditor).toContainText('3 ratings shown')

    // Adding badges to another side increases the total.
    await page.getByTestId('poster-top-per-row').fill('2')
    await page.getByTestId('poster-top-rows').fill('1')
    await expect(layoutEditor).toContainText('5 ratings shown')
  })

  test('all rating sources are listed with an eye toggle', async ({ page }) => {
    await goToImage(page)
    await page.getByTestId('form-tab-rating-order').click()

    for (const key of ['imdb', 'tmdb', 'rt', 'rta', 'mc', 'trakt', 'lb', 'mal', 'mdblist', 'ebert']) {
      await expect(page.getByTestId(`exclude-${key}-eye`)).toBeVisible()
    }
  })

  test('layout grid changes persist after save and reload', async ({ page }) => {
    await goToImage(page)
    await page.getByTestId('form-tab-poster').click()

    await page.getByTestId('poster-top-per-row').fill('2')
    await page.getByTestId('poster-top-rows').fill('1')
    await page.getByTestId('save-settings-button').click()
    await expect(page.locator('text=Saved')).toBeVisible({ timeout: 5000 })

    // Reload
    await page.reload()
    await expect(page.getByTestId('page-title')).toContainText('Image')
    await page.getByTestId('form-tab-poster').click()

    // The layout should be preserved
    await expect(page.getByTestId('poster-top-per-row')).toHaveValue('2')
    await expect(page.getByTestId('poster-top-rows')).toHaveValue('1')
  })

  test('excluding a rating via the eye persists after save and reload', async ({ page }) => {
    await goToImage(page)
    await page.getByTestId('form-tab-rating-order').click()

    // aria-pressed means "shown": true for an included rating.
    const excludeRt = page.getByTestId('exclude-rt-eye')
    await expect(excludeRt).toHaveAttribute('aria-pressed', 'true')

    // Capture the save payload so we can verify ratings_exclude reaches the API.
    const captured: { payload: Record<string, unknown> | null } = { payload: null }
    await page.route('**/api/admin/settings', async (route) => {
      if (route.request().method() === 'PUT') {
        captured.payload = route.request().postDataJSON()
      }
      await route.continue()
    })

    // Exclude Rotten Tomatoes (Critics) — the scenario from issue #17
    await excludeRt.click()
    await expect(excludeRt).toHaveAttribute('aria-pressed', 'false')
    await page.getByTestId('save-settings-button').click()
    await expect(page.locator('text=Saved')).toBeVisible({ timeout: 5000 })
    expect(captured.payload?.ratings_exclude).toBe('rt')

    await page.reload()
    await expect(page.getByTestId('page-title')).toContainText('Image')
    await page.getByTestId('form-tab-rating-order').click()

    // Exclusion should be preserved across reload
    await expect(page.getByTestId('exclude-rt-eye')).toHaveAttribute('aria-pressed', 'false')
  })

  test('sidebar navigation to settings works', async ({ page }) => {
    // Navigate away
    await page.click('text=Dashboard')
    await expect(page).toHaveURL(/\/admin$/)

    // Navigate back via sidebar (expand the Settings group, then pick API)
    await page.click('text=Settings')
    await page.getByRole('link', { name: 'API', exact: true }).click()
    await expect(page).toHaveURL(/\/admin\/settings\/api/)
  })

  test('preview section is visible', async ({ page }) => {
    await goToImage(page)
    await page.getByTestId('form-tab-poster').click()

    await expect(page.locator('img[alt="Poster preview"]')).toHaveCount(1)
    await expect(page.getByTestId('poster-layout-editor')).toBeVisible()
  })

  test('preview updates when the layout grid changes', async ({ page }) => {
    // Track every poster preview request so we can assert the debounced refetch.
    const previewLayouts: (string | null)[] = []
    page.on('request', (req) => {
      // Previews send their settings as a POST body.
      if (req.url().includes('/api/admin/preview/poster')) {
        const body = req.postDataJSON() as Record<string, unknown> | null
        previewLayouts.push(typeof body?.layout === 'string' ? body.layout : null)
      }
    })

    await goToImage(page)

    // Change a per-row value → the preview refetches with the new layout.
    await page.getByTestId('form-tab-poster').click()
    await page.getByTestId('poster-top-per-row').fill('2')
    await page.getByTestId('poster-top-rows').fill('1')

    await expect.poll(() => previewLayouts[previewLayouts.length - 1], { timeout: 5000 }).toContain('"per_row":2')
  })

  test('label style dropdowns are visible with default official', async ({ page }) => {
    await goToImage(page)

    for (const [testId, tab] of [
      ['poster-label-style-select', 'poster'],
      ['logo-label-style-select', 'logo'],
      ['backdrop-label-style-select', 'backdrop'],
      ['landscape-label-style-select', 'landscape'],
    ] as const) {
      await page.getByTestId(`form-tab-${tab}`).click()
      const select = page.getByTestId(testId)
      await expect(select).toBeVisible()
      await expect(select).toContainText('Official')
    }
  })

  test('label style persists after change and reload', async ({ page }) => {
    await goToImage(page)
    await page.getByTestId('form-tab-poster').click()

    // Change poster label style to Text
    const labelSelect = page.getByTestId('poster-label-style-select')
    await selectOption(page, labelSelect, 'Text')

    await page.getByTestId('save-settings-button').click()
    await expect(page.locator('text=Saved')).toBeVisible({ timeout: 5000 })

    await page.reload()
    await expect(page.getByTestId('page-title')).toContainText('Image')
    await page.getByTestId('form-tab-poster').click()

    await expect(page.getByTestId('poster-label-style-select')).toContainText('Text')
  })

  test('landscape label style persists after change and reload', async ({ page }) => {
    await goToImage(page)
    await page.getByTestId('form-tab-landscape').click()
    await expect(page.getByTestId('landscape-hint')).toBeVisible()

    await selectOption(page, page.getByTestId('landscape-label-style-select'), 'Text')
    await page.getByTestId('save-settings-button').click()
    await expect(page.locator('text=Saved')).toBeVisible({ timeout: 5000 })

    await page.reload()
    await expect(page.getByTestId('page-title')).toContainText('Image')
    await page.getByTestId('form-tab-landscape').click()

    await expect(page.getByTestId('landscape-label-style-select')).toContainText('Text')
  })

  // The e2e backend has no TheTVDB key: TheTVDB numbering is stored (here
  // through the API) but can't be picked, and "renumbered" is saved off
  // once TMDB numbering is chosen.
  test('episode numbering without a TheTVDB key', async ({ page, request }) => {
    const { token } = await (await request.post('/api/auth/login', {
      data: { username: 'admin', password: 'testpassword123' },
    })).json()
    const auth = { Authorization: `Bearer ${token}` }
    expect((await request.put('/api/admin/settings', {
      headers: auth,
      data: { episode_numbering: 'tvdb-dvd', episode_seasons_renumbered: true },
    })).ok()).toBe(true)

    await goToImage(page)
    await page.reload()
    await page.getByTestId('form-tab-episode').click()
    await expect(page.getByTestId('episode-numbering-select')).toContainText('TheTVDB: DVD order')
    await expect(page.getByTestId('seasons-renumbered-checkbox')).toHaveAttribute('data-state', 'checked')
    await expect(page.getByTestId('episode-numbering-no-key')).toBeVisible()

    await page.getByTestId('episode-numbering-select').click()
    await expect(page.getByRole('option', { name: 'TheTVDB: Aired order', exact: true })).toBeDisabled()
    await page.getByRole('option', { name: 'TMDB', exact: true }).click()
    await expect(page.getByTestId('seasons-renumbered-checkbox')).toHaveCount(0)
    await page.getByTestId('save-settings-button').click()
    await expect(page.locator('text=Saved')).toBeVisible({ timeout: 5000 })

    const saved = await (await request.get('/api/admin/settings', { headers: auth })).json()
    expect(saved.episode_numbering).toBe('tmdb')
    expect(saved.episode_seasons_renumbered).toBe(false)
  })

  test('layout fill order and even distribution persist after save and reload', async ({ page }) => {
    await goToImage(page)
    await page.getByTestId('form-tab-poster').click()
    await page.getByTestId('poster-fill-order-top-up').click()
    await selectOption(page, page.getByTestId('poster-distribute'), 'Spread evenly over the sides')
    await page.getByTestId('save-settings-button').click()
    await expect(page.locator('text=Saved')).toBeVisible({ timeout: 5000 })

    await page.reload()
    await expect(page.getByTestId('page-title')).toContainText('Image')
    await page.getByTestId('form-tab-poster').click()
    await expect(page.getByTestId('poster-fill-order').locator('li').first()).toContainText('Top')
    await expect(page.getByTestId('poster-distribute')).toContainText('Spread evenly')
  })
})
