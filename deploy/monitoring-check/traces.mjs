// 로그인한 사용자로 요청을 보내고, 거친 서비스가 추적 하나로 이어졌는지와 개인정보가 빠졌는지 본다.
// 먼저 load/users.mjs로 로그인한다.
import { readFileSync } from 'node:fs'

const TEMPO = 'http://localhost:3290'
const INTEREST = 'naver|추적확인|device=all|gender=all|age=all'
const STOCK = 'US|TRACE'
const started = Math.floor(Date.now() / 1000)
const [user] = JSON.parse(
  readFileSync(new URL('../../load/users.json', import.meta.url), 'utf8')
)

async function send(method, path, body) {
  const response = await fetch(`http://localhost:3000/api/v1/${path}`, {
    method,
    headers: {
      cookie: user.cookie,
      'x-csrf-token': user.csrf,
      origin: 'http://localhost:3000',
      'content-type': 'application/json',
    },
    body: body && JSON.stringify(body),
  })
  await response.body?.cancel()
  // 없는 종목이라 404가 정상이다. 데이터가 없어도 요청은 끝 서비스까지 간다.
  if (response.status >= 500 || response.status === 401)
    throw new Error(`${method} ${path}: HTTP ${response.status}`)
}

/** 추적 하나에 이 서비스들과 이 이름의 일이 모두 있는 것을 찾는다. */
async function find(services, name) {
  const query = [
    ...services.map(service => `{resource.service.name="${service}"}`),
    `{name="${name}"}`,
  ].join(' && ')
  for (let tries = 0; tries < 60; tries++) {
    const parameters = new URLSearchParams({
      q: query,
      start: started,
      end: Math.floor(Date.now() / 1000) + 1,
    })
    const response = await fetch(`${TEMPO}/api/search?${parameters}`)
    const { traces = [] } = response.ok ? await response.json() : {}
    if (traces.length) {
      const trace = await fetch(`${TEMPO}/api/v2/traces/${traces[0].traceID}`)
      return await trace.text()
    }
    await new Promise(resolve => setTimeout(resolve, 2000))
  }
  throw new Error(`이어진 추적이 없다: ${query}`)
}

const pair = new URLSearchParams({
  interest_series_key: INTEREST,
  stock_series_key: STOCK,
})
await send('POST', 'cards', {
  collection: 'KEYWORDS',
  interest_series_key: INTEREST,
  keyword_label: '추적확인',
  stock_series_key: STOCK,
})
await send('GET', `relations/evidence?${pair}`)
await send('POST', 'series-views', { series_keys: [STOCK] })

const found = [
  [
    '요청 하나가 web부터 끝 서비스까지 이어짐',
    await find(
      ['web', 'api-gateway', 'analysis', 'trend-data'],
      'POST /api/v1/cards'
    ),
  ],
  [
    'insight가 다른 서비스를 부른 것도 이어짐',
    await find(
      ['web', 'api-gateway', 'insight', 'market-data'],
      'GET /api/v1/relations/evidence'
    ),
  ],
  [
    '이벤트를 받은 서비스도 이어짐',
    await find(
      ['web', 'analysis', 'market-data', 'trend-data'],
      'process series.viewed'
    ),
  ],
]
for (const [description, trace] of found) {
  // 주소에 넣은 검색어, 로그인 쿠키, 요청을 보낸 프로그램은 운영에서도 밖으로 나가면 안 된다.
  for (const secret of [
    '추적확인',
    'TRACE',
    'interest_series_key',
    'user_agent',
    'url.full',
    'http.url',
    'http.target',
  ])
    if (trace.includes(secret) || trace.includes(encodeURIComponent(secret)))
      throw new Error(`추적에 남으면 안 되는 것이 있다: ${secret}`)
  console.log(`통과 ${description}`)
}
