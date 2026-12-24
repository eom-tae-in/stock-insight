import { expect, test } from '@playwright/test'
import { signUp } from './support'

// 홈 화면에 추가할 수 있는지와 연결이 끊겼을 때의 화면

test('브라우저가 설치할 수 있는 앱으로 보고, 연결이 끊기면 안내한다', async ({
  page,
  context,
}) => {
  await page.goto('/')
  const devtools = await context.newCDPSession(page)
  await page.evaluate(() => navigator.serviceWorker.ready.then(() => true))
  const { errors, data } = await devtools.send('Page.getAppManifest')
  expect(errors).toEqual([])
  expect(JSON.parse(data ?? '{}').name).toBe('StockInsight')
  const { installabilityErrors } = await devtools.send(
    'Page.getInstallabilityErrors'
  )
  // 검사용 브라우저 창은 시크릿 창이라 그것 하나만 남아야 한다.
  expect(
    installabilityErrors
      .map(({ errorId }) => errorId)
      .filter(id => id !== 'in-incognito')
  ).toEqual([])

  await signUp(page)
  await context.setOffline(true)
  await page.goto('/keywords')
  await expect(
    page.getByRole('heading', { name: '인터넷 연결이 끊겼어요' })
  ).toBeVisible()
  await context.setOffline(false)
  // 연결되면 보려던 화면이 저절로 열린다.
  await expect(page.getByRole('heading', { name: '내 키워드' })).toBeVisible()
})

test('설정에서 홈 화면에 추가하는 방법을 알려 준다', async ({
  page,
  browser,
}) => {
  await signUp(page)
  await page.goto('/settings')
  await expect(page.getByRole('heading', { name: '화면 모드' })).toBeVisible()
  const guide = page.getByRole('heading', { name: '홈 화면에 추가' })
  await expect(guide).toHaveCount(0)
  // 화면의 코드가 이벤트를 듣기 시작한 때를 밖에서 알 수 없어, 받을 때까지 다시 보낸다.
  await expect(async () => {
    await page.evaluate(() =>
      window.dispatchEvent(
        Object.assign(new Event('beforeinstallprompt'), {
          prompt: () => (document.title = '설치 창'),
        })
      )
    )
    await expect(guide).toBeVisible({ timeout: 500 })
  }).toPass({ timeout: 10_000 })
  await page.getByRole('button', { name: '추가하기' }).click()
  await expect(page).toHaveTitle('설치 창')
  await expect(guide).toHaveCount(0)

  const iphone = await browser.newContext({
    baseURL: 'http://localhost:3000',
    storageState: await page.context().storageState(),
    userAgent:
      'Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.0 Mobile/15E148 Safari/604.1',
  })
  const phone = await iphone.newPage()
  await phone.goto('/settings')
  await expect(phone.getByText(/공유 버튼을 누르고/)).toBeVisible()
  await iphone.close()
})
