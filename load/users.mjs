// 가짜 소셜 로그인으로 load-0, load-1, …에 로그인하고 세션 쿠키를 users.json에 적는다. 처음이면 가입한다.
// 세션은 8시간 뒤나 Redis를 다시 켜면 사라진다. 그때 다시 실행하면 같은 사용자로 로그인한다.
//   node users.mjs 200
import { writeFileSync } from 'node:fs'

const WEB = 'http://localhost:3000'
const count = Number(process.argv[2] ?? 200)

/** 브라우저처럼 쿠키를 들고 다닌다. localhost의 쿠키는 포트가 달라도 함께 간다. */
function browser() {
  const cookies = new Map()
  const send = async (url, init = {}) => {
    const response = await fetch(url, {
      ...init,
      redirect: 'manual',
      headers: {
        ...init.headers,
        cookie: [...cookies]
          .map(([name, value]) => `${name}=${value}`)
          .join('; '),
      },
    })
    for (const cookie of response.headers.getSetCookie()) {
      const [, name, value] = cookie.match(/^([^=]+)=([^;]*)/)
      if (value) cookies.set(name, value)
      else cookies.delete(name)
    }
    return response
  }
  /** until으로 시작하는 주소가 나올 때까지 따라간다. */
  const follow = async (response, from, until) => {
    let url = from
    while (response.headers.get('location')) {
      await response.body?.cancel()
      url = new URL(response.headers.get('location'), url).href
      if (until && url.startsWith(until)) return url
      response = await send(url)
    }
    return { response, url }
  }
  return { cookies, send, follow }
}

async function signIn(id) {
  const { cookies, send, follow } = browser()
  const start = `${WEB}/api/auth/oidc/login?provider=kakao`
  const authorize = new URL(
    await follow(await send(start), start, 'http://localhost:8090/')
  )
  authorize.pathname = '/kakao/approve'
  authorize.searchParams.set('id', id)
  authorize.searchParams.set('answer', 'yes')
  let page = await follow(await send(authorize), authorize.href)
  let html = await page.response.text()
  if (html.includes('name="terms_agreed"')) {
    const form = new URLSearchParams()
    for (const [input] of html.matchAll(/<input[^>]*>/g)) {
      const name = input.match(/name="([^"]*)"/)?.[1]
      if (name) form.set(name, input.match(/value="([^"]*)"/)?.[1] ?? '')
    }
    const agree = { method: 'POST', body: form }
    page = await follow(await send(page.url, agree), page.url)
    html = await page.response.text()
  }
  const csrf = html.match(/name="csrf-token" content="([^"]*)"/)?.[1]
  if (!csrf) throw new Error(`로그인하지 못했다: ${page.url}`)
  return {
    csrf,
    cookie: [...cookies].map(([name, value]) => `${name}=${value}`).join('; '),
  }
}

const users = []
let next = 0
await Promise.all(
  Array.from({ length: 4 }, async () => {
    while (next < count) users.push(await signIn(`load-${next++}`))
  })
)
writeFileSync(new URL('users.json', import.meta.url), JSON.stringify(users))
console.log(`${users.length}명이 로그인했다`)
