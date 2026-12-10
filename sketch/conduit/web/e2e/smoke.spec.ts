import { expect, test } from '@playwright/test'

// The one smoke test (doc/way.md): sign up, write an article, see it in
// the list, and see the server's refusal of a blank title.
test('a new person writes an article and finds it in the list', async ({ page }) => {
  const name = `smoke${Date.now()}`
  await page.goto('/register')
  await page.fill('input[name="username"]', name)
  await page.fill('input[name="email"]', `${name}@example.com`)
  await page.fill('input[name="password"]', 'secret')
  await page.click('button[type="submit"]')
  await expect(page.locator(`a[href="/profile/${name}"]`)).toBeVisible()
  await page.goto('/editor')
  await page.click('button:has-text("Publish Article")')
  await expect(page.locator('.error-messages')).toHaveText("Title can't be blank.")
  await page.fill('input[name="title"]', `By ${name}`)
  await page.fill('input[name="description"]', 'A smoke test')
  await page.fill('textarea[name="body"]', 'It works.')
  await page.click('button:has-text("Publish Article")')
  await expect(page.locator('.article-page h1')).toHaveText(`By ${name}`)
  await page.click('a.nav-link:has-text("Home")')
  await expect(page.locator('.article-preview h1').first()).toHaveText(`By ${name}`)
})
