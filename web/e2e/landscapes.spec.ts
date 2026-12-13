import { test, expect } from '@playwright/test'

test.describe('landscapes page', () => {
  test.beforeEach(async ({ page, request }) => {
    await request.post('/api/auth/setup', {
      data: { username: 'admin', password: 'testpassword123' },
    })

    await page.goto('/login')
    await page.fill('#username', 'admin')
    await page.fill('#password', 'testpassword123')
    await page.click('button[type="submit"]')
    await expect(page).toHaveURL(/\/admin/)

    await page.click('text=Landscapes')
    await expect(page).toHaveURL(/\/admin\/landscapes/)
  })

  test('shows table headers', async ({ page }) => {
    await expect(page.locator('th:has-text("ID Type")')).toBeVisible()
    await expect(page.locator('th:has-text("ID Value")')).toBeVisible()
    await expect(page.locator('th:has-text("Release Date")')).toBeVisible()
    await expect(page.locator('th:has-text("Last Updated")')).toBeVisible()
    await expect(page.locator('th:has-text("Created")')).toBeVisible()
  })

  test('shows landscape count', async ({ page }) => {
    await expect(page.getByText(/\d+ landscapes? total/)).toBeVisible({ timeout: 15_000 })
  })

  test('has refresh button', async ({ page }) => {
    await expect(page.locator('button:has-text("Refresh")')).toBeVisible()
  })

  test('has pagination controls', async ({ page }) => {
    await expect(page.locator('button:has-text("Previous")')).toBeVisible()
    await expect(page.locator('button:has-text("Next")')).toBeVisible()
    await expect(page.locator('text=/Page \\d+ of \\d+/')).toBeVisible()
  })

  test('has fetch button', async ({ page }) => {
    await expect(page.locator('button:has-text("Fetch")')).toBeVisible()
  })

  test('fetch button opens modal with form', async ({ page }) => {
    await page.click('button:has-text("Fetch")')
    await expect(page.getByText('Fetch Landscape')).toBeVisible()
    const modal = page.getByRole('dialog')
    await expect(modal.getByText('ID Type')).toBeVisible()
    await expect(modal.getByText('ID Value')).toBeVisible()
    await expect(modal.getByTestId('fetch-id-type-select')).toBeVisible()
    await expect(modal.locator('input[placeholder="tt1234567"]')).toBeVisible()
  })

  test('fetch modal has correct id type options', async ({ page }) => {
    await page.click('button:has-text("Fetch")')
    const trigger = page.getByTestId('fetch-id-type-select')
    // Auto is the default: it reads the type from the id itself.
    await expect(trigger).toContainText('Auto')
    await trigger.click()
    await expect(page.getByRole('option', { name: 'Auto' })).toBeVisible()
    await expect(page.getByRole('option', { name: 'IMDb' })).toBeVisible()
    await expect(page.getByRole('option', { name: 'TMDb' })).toBeVisible()
    await expect(page.getByRole('option', { name: 'TVDB' })).toBeVisible()
    await page.keyboard.press('Escape')
  })

  test('fetch submit button is disabled when input is empty', async ({ page }) => {
    await page.click('button:has-text("Fetch")')
    const submitButton = page.locator('button[type="submit"]:has-text("Fetch")')
    await expect(submitButton).toBeDisabled()
  })

  test('fetch submit button is enabled when input has value', async ({ page }) => {
    await page.click('button:has-text("Fetch")')
    await page.fill('input[placeholder="tt1234567"]', 'tt0111161')
    const submitButton = page.locator('button[type="submit"]:has-text("Fetch")')
    await expect(submitButton).toBeEnabled()
  })
})
