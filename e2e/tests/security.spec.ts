import { expect, test } from '@playwright/test'
import { signUp } from './support'

// 브라우저가 우리 스크립트만 실행하는지(ADR-0036)

test('우리 화면은 막히지 않고, 끼워 넣은 스크립트는 실행되지 않는다', async ({
  page,
}) => {
  const blocked: string[] = []
  page.on('console', message => {
    if (message.text().includes('Content Security Policy'))
      blocked.push(message.text())
  })
  for (const path of ['/', '/example', '/terms', '/login'])
    await page.goto(path)
  await signUp(page)
  for (const path of ['/', '/stocks', '/keywords', '/search', '/settings']) {
    await page.goto(path)
    await expect(page.getByRole('main')).toBeVisible()
  }
  expect(blocked).toEqual([])

  await page.evaluate(() => {
    document.body.insertAdjacentHTML(
      'beforeend',
      '<img src="/none" onerror="document.title = \'뚫림\'">'
    )
  })
  await expect.poll(() => blocked.length).toBeGreaterThan(0)
  await expect(page).not.toHaveTitle('뚫림')
})

test('큰 본문은 받지 않는다', async ({ page }) => {
  await signUp(page)
  const token = await page
    .locator('meta[name=csrf-token]')
    .getAttribute('content')
  const response = await page.request.post('/api/v1/cards', {
    data: { keyword_label: 'x'.repeat(100_000) },
    headers: { 'x-csrf-token': token ?? '', origin: 'http://localhost:3000' },
  })
  expect(response.status()).toBe(413)
})
