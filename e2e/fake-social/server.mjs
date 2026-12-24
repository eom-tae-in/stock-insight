// Google, 카카오, 네이버 로그인을 흉내 낸다. 로컬과 자동 검사에서만 쓴다.
// 브라우저는 /<공급자>/authorize로 오고, auth 서버는 token, jwks, me를 부른다.
import { createServer } from 'node:http'
import { generateKeyPairSync, randomUUID, sign } from 'node:crypto'

const NAMES = { google: 'Google', kakao: '카카오', naver: '네이버' }
const ISSUERS = {
  google: 'https://accounts.google.com',
  kakao: 'https://kauth.kakao.com',
}
const { publicKey, privateKey } = generateKeyPairSync('rsa', {
  modulusLength: 2048,
})
const codes = new Map()
const people = new Map()

const encode = value => Buffer.from(JSON.stringify(value)).toString('base64url')
const escape = value =>
  String(value ?? '').replace(/[&<>"']/g, char => `&#${char.charCodeAt(0)};`)

function idToken({ provider, id, email, nonce, clientId }) {
  const now = Math.floor(Date.now() / 1000)
  const claims = {
    iss: ISSUERS[provider],
    aud: clientId,
    sub: id,
    iat: now,
    exp: now + 600,
    nonce,
    ...(email && { email, email_verified: true }),
  }
  const input = `${encode({ alg: 'RS256', kid: 'fake' })}.${encode(claims)}`
  return `${input}.${sign('RSA-SHA256', Buffer.from(input), privateKey).toString('base64url')}`
}

function loginPage(provider, query) {
  const hidden = ['client_id', 'redirect_uri', 'state', 'nonce']
    .map(
      name =>
        `<input type="hidden" name="${name}" value="${escape(query.get(name))}">`
    )
    .join('')
  return `<!doctype html><html lang="ko"><meta charset="utf-8">
<meta name="viewport" content="width=device-width"><title>가짜 ${NAMES[provider]} 로그인</title>
<body style="font-family:sans-serif;max-width:360px;margin:48px auto;padding:0 16px;line-height:2">
<h1>가짜 ${NAMES[provider]} 로그인</h1><p>개발용 화면이에요. 실제 ${NAMES[provider]}가 아니에요.</p>
<form action="/${provider}/approve">${hidden}
<label>사용자 번호 <input name="id" value="demo" required></label><br>
<label>이메일 <input name="email" type="email" placeholder="비우면 주지 않음"></label><br>
<button name="answer" value="yes">동의하고 계속하기</button>
<button name="answer" value="no" formnovalidate>취소</button></form>`
}

async function handle(request, response) {
  const url = new URL(request.url, 'http://fake-social')
  const [, provider, action] = url.pathname.split('/')
  const json = (status, body) =>
    response
      .writeHead(status, { 'Content-Type': 'application/json;charset=utf-8' })
      .end(JSON.stringify(body))

  if (url.pathname === '/health') return json(200, { status: 'UP' })
  if (!Object.hasOwn(NAMES, provider)) return json(404, {})

  if (action === 'authorize')
    return response
      .writeHead(200, { 'Content-Type': 'text/html;charset=utf-8' })
      .end(loginPage(provider, url.searchParams))

  if (action === 'approve') {
    const back = new URL(url.searchParams.get('redirect_uri'))
    back.searchParams.set('state', url.searchParams.get('state'))
    if (url.searchParams.get('answer') === 'yes') {
      const code = randomUUID()
      codes.set(code, {
        provider,
        id: url.searchParams.get('id'),
        email: url.searchParams.get('email'),
        nonce: url.searchParams.get('nonce') || undefined,
        clientId: url.searchParams.get('client_id'),
      })
      back.searchParams.set('code', code)
    } else back.searchParams.set('error', 'access_denied')
    return response.writeHead(302, { Location: back.href }).end()
  }

  if (action === 'token') {
    let body = ''
    for await (const chunk of request) body += chunk
    const code = new URLSearchParams(body).get('code')
    const person = codes.get(code)
    codes.delete(code)
    if (person?.provider !== provider)
      return json(400, { error: 'invalid_grant' })
    const accessToken = randomUUID()
    people.set(accessToken, person)
    return json(200, {
      access_token: accessToken,
      token_type: 'bearer',
      ...(provider === 'naver'
        ? { expires_in: '3600' }
        : { expires_in: 3600, scope: 'openid', id_token: idToken(person) }),
    })
  }

  if (action === 'jwks')
    return json(200, {
      keys: [
        {
          ...publicKey.export({ format: 'jwk' }),
          kid: 'fake',
          use: 'sig',
          alg: 'RS256',
        },
      ],
    })

  if (action === 'me') {
    const person = people.get(
      request.headers.authorization?.replace('Bearer ', '')
    )
    if (!person)
      return json(401, { resultcode: '024', message: 'Authentication failed' })
    return json(200, {
      resultcode: '00',
      message: 'success',
      response: { id: person.id, ...(person.email && { email: person.email }) },
    })
  }

  return json(404, {})
}

createServer((request, response) => {
  handle(request, response).catch(error => {
    console.error(error)
    response.writeHead(500).end()
  })
}).listen(8080, () => console.log('가짜 소셜 로그인이 켜졌다'))
