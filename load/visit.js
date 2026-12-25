// 로그인한 사람이 홈 → 내 키워드 → 상세 → 일 보기 → 검색 → 근거 보기를 하는 동안의 요청을 흉내 낸다.
// 브라우저가 실제로 보내는 요청과 순서를 따랐다. 그림과 스크립트 파일은 Cloudflare가 대신 주므로 뺐다.
//   k6 run -e PEOPLE=100 -e SECONDS=60 visit.js
import http from 'k6/http'
import exec from 'k6/execution'
import { check, sleep } from 'k6'
import { SharedArray } from 'k6/data'
import { Trend } from 'k6/metrics'

const WEB = 'http://localhost:3000'
const people = Number(__ENV.PEOPLE || 50)
const seconds = Number(__ENV.SECONDS || 60)
const users = new SharedArray('users', () => JSON.parse(open('./users.json')))

/** 화면에 필요한 데이터가 다 올 때까지 걸린 시간 */
const pages = Object.fromEntries(
  ['home', 'collection', 'detail', 'day', 'search', 'evidence'].map(name => [
    name,
    new Trend(`page_${name}`, true),
  ])
)

export const options = {
  scenarios: {
    visits: {
      executor: 'ramping-vus',
      startVUs: 0,
      stages: [
        { duration: '30s', target: people },
        { duration: `${seconds}s`, target: people },
      ],
      gracefulRampDown: '0s',
      gracefulStop: '0s',
    },
  },
  summaryTrendStats: ['med', 'p(95)', 'p(99)', 'max'],
  thresholds: {
    http_req_failed: ['rate<0.01'],
    page_home: ['p(95)<2000'],
    page_collection: ['p(95)<2000'],
    page_detail: ['p(95)<1000'],
    page_day: ['p(95)<1000'],
    page_search: ['p(95)<500'],
    page_evidence: ['p(95)<1000'],
  },
}

const think = () => sleep(3 + Math.random() * 6)
const pick = list => list[Math.floor(Math.random() * list.length)]
const chunks = keys =>
  Array.from({ length: Math.ceil(keys.length / 20) }, (_, i) =>
    keys.slice(i * 20, i * 20 + 20)
  )

export default function () {
  const user = users[(exec.vu.idInTest - 1) % users.length]
  const headers = { cookie: user.cookie }
  const get = (path, name, extra = {}) => ({
    method: 'GET',
    url: `${WEB}${path}`,
    params: { headers: { ...headers, ...extra }, tags: { name } },
  })
  const post = (path, body) => ({
    method: 'POST',
    url: `${WEB}/api/v1${path}`,
    body: JSON.stringify(body),
    params: {
      headers: {
        ...headers,
        origin: WEB,
        'x-csrf-token': user.csrf,
        'content-type': 'application/json',
      },
      tags: { name: path },
    },
  })
  const api = (path, name = path.split('?')[0]) => get(`/api/v1${path}`, name)
  const move = path =>
    get(path, `화면 이동 ${path.split('?')[0]}`, { rsc: '1' })
  const series = (kind, keys, interval) =>
    chunks([...new Set(keys)]).map(chunk =>
      api(
        `/${kind}-series?${chunk.map(key => `keys=${encodeURIComponent(key)}`).join('&')}&interval=${interval}`,
        `/${kind}-series ${interval}`
      )
    )
  const send = requests => {
    const responses = http.batch(requests)
    for (const response of responses)
      check(response, { '2xx로 답함': r => r.status >= 200 && r.status < 300 })
    return responses
  }
  /** page를 여는 데 걸린 시간을 적는다. */
  const open = (page, work) => {
    const start = Date.now()
    const result = work()
    pages[page].add(Date.now() - start)
    think()
    return result
  }
  const json = response => (response.status === 200 ? response.json() : null)

  const cards = open('home', () => {
    send([get('/', '홈 HTML')])
    const [keywords, stocks, popular] = send([
      api('/cards?collection=KEYWORDS&limit=500'),
      api('/cards?collection=STOCKS&limit=500'),
      api('/popular'),
      api('/account'),
      api('/notices/banner'),
    ])
      .slice(0, 3)
      .map(json)
    if (!keywords || !stocks) return null
    const all = [...keywords.items, ...stocks.items]
    send([
      ...series(
        'interest',
        all.map(card => card.keyword.series_key),
        'week'
      ),
      ...(popular ? series('interest', popular.keywords, 'week') : []),
      api('/weekly-mail'),
    ])
    // 이번 주 변화가 큰 카드 3장
    send(
      series(
        'price',
        all.slice(0, 3).map(card => card.stock.series_key),
        'week'
      )
    )
    return keywords.items
  })
  if (!cards || cards.length === 0) return

  const pairs = cards.map(card => ({
    interest_series_key: card.keyword.series_key,
    stock_series_key: card.stock.series_key,
  }))
  open('collection', () =>
    send([
      move('/keywords'),
      api('/usage'),
      post('/relations/lookup', { pairs }),
      ...series(
        'price',
        pairs.map(pair => pair.stock_series_key),
        'week'
      ),
    ])
  )

  const pair = pick(pairs)
  const query = `key=${encodeURIComponent(pair.interest_series_key)}&pair=${encodeURIComponent(pair.stock_series_key)}`
  open('detail', () =>
    send([
      move(`/keywords/detail?${query}`),
      post('/relations/lookup', { pairs: [pair] }),
      post('/series-views', { series_keys: Object.values(pair) }),
    ])
  )
  open('day', () =>
    send([
      ...series('interest', [pair.interest_series_key], 'day'),
      ...series('price', [pair.stock_series_key], 'day'),
    ])
  )
  open('search', () =>
    send([api(`/stocks?q=${Math.random().toString(16).slice(2, 5)}&limit=10`)])
  )
  open('evidence', () =>
    send([
      api('/evidence-default'),
      api(
        `/relations/evidence?interest_series_key=${encodeURIComponent(pair.interest_series_key)}&stock_series_key=${encodeURIComponent(pair.stock_series_key)}&return_basis=EXCESS`
      ),
    ])
  )
}
