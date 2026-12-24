// @vitest-environment node
/**
 * 핵심 흐름을 약속서만으로 끝까지 따라갈 수 있는지 확인한다.
 *
 * - 요청과 응답, 이벤트가 약속서의 모양과 같다.
 * - 요청에 넣는 값은 사용자가 입력했거나, 앞 응답에서 받았거나, 약속서가 정한 선택지다.
 *   그래서 어디서 얻는지 알 수 없는 값이 필요하면 실패한다.
 */
import { readdirSync, readFileSync } from 'node:fs'
import path from 'node:path'
import Ajv from 'ajv'
import Ajv2020 from 'ajv/dist/2020'
import addFormats from 'ajv-formats'
import { describe, expect, it } from 'vitest'
import { parse } from 'yaml'

type Json = Record<string, unknown>
interface Schema extends Json {
  $ref?: string
  enum?: unknown[]
  type?: string
  items?: Schema
  properties?: Record<string, Schema>
}
interface Parameter {
  $ref?: string
  name: string
  in: 'query' | 'path' | 'header'
  required?: boolean
  schema: Schema
}
interface Response {
  $ref?: string
  headers?: Record<string, { required?: boolean; schema: Schema }>
  content?: Record<string, { schema: Schema }>
}
interface Operation {
  operationId: string
  security?: Record<string, string[]>[]
  parameters?: Parameter[]
  requestBody?: {
    required?: boolean
    content: Record<string, { schema: Schema }>
  }
  responses: Record<string, Response>
}
interface Step {
  client?: string
  uses?: string[]
  makes?: Json
  event?: string
  to?: string[]
  data?: Json
  call?: string
  from?: string
  token?: string
  credentials?: string
  path?: Json
  query?: Json
  body?: unknown
  expect?: { status: number; headers?: Record<string, string>; body?: unknown }
  save?: Record<string, string>
}
interface Flow {
  after?: string
  inputs?: Json
  steps: Step[]
  branches?: { name: string; steps: Step[] }[]
}

const root = path.resolve(import.meta.dirname, '..')
const services = ['auth', 'analysis', 'market-data', 'trend-data', 'insight']
const read = (file: string) => readFileSync(path.join(root, file), 'utf8')

const openapi = new Ajv({ strict: false, allErrors: true })
addFormats(openapi)
const operations = new Map<
  string,
  Operation & { service: string; url: string; method: string }
>()
const documents = new Map<string, Json>()

for (const service of services) {
  const document = parse(read(`${service}/api/openapi.yaml`)) as Json & {
    security?: Operation['security']
    paths: Record<string, Json & { parameters?: Parameter[] }>
  }
  documents.set(service, document)
  openapi.addSchema(document, service)
  for (const [url, item] of Object.entries(document.paths))
    for (const [method, value] of Object.entries(item)) {
      if (method === 'parameters') continue
      const operation = value as Operation
      operations.set(`${service}.${operation.operationId}`, {
        ...operation,
        security: operation.security ?? document.security,
        parameters: [
          ...(item.parameters ?? []),
          ...(operation.parameters ?? []),
        ],
        service,
        url,
        method,
      })
    }
}

function resolve<T extends { $ref?: string }>(service: string, node: T): T {
  if (!node.$ref) return node
  const found = node.$ref
    .slice(2)
    .split('/')
    .reduce<unknown>((at, key) => (at as Json)[key], documents.get(service))
  return resolve(service, found as T)
}

/** 약속서 안의 $ref가 풀리도록 문서 이름을 붙여 검사한다 */
function check(service: string, schema: Schema, value: unknown, where: string) {
  const absolute = JSON.parse(
    JSON.stringify(schema).replaceAll('"#/', `"${service}#/`)
  )
  const validate = openapi.compile(absolute)
  expect(
    validate(value) ? [] : validate.errors,
    `${where}: 약속서와 모양이 다릅니다`
  ).toEqual([])
}

function fill(node: unknown, known: Json, where: string): unknown {
  if (typeof node === 'string') {
    const whole = node.match(/^\$\{(\w+)\}$/)
    if (!whole) {
      expect(node, `${where}: 변수는 값 전체로만 씁니다`).not.toContain('${')
      return node
    }
    expect(known, `${where}: ${whole[1]}을 얻은 적이 없습니다`).toHaveProperty(
      whole[1]
    )
    return known[whole[1]]
  }
  if (Array.isArray(node)) return node.map(item => fill(item, known, where))
  if (node && typeof node === 'object')
    return Object.fromEntries(
      Object.entries(node).map(([key, item]) => [key, fill(item, known, where)])
    )
  return node
}

/** 요청에 직접 적은 값은 약속서가 정한 선택지나 참·거짓이어야 한다 */
function checkSource(
  service: string,
  schema: Schema,
  node: unknown,
  where: string
) {
  const actual = resolve(service, schema)
  if (typeof node === 'boolean') return
  if (typeof node === 'string' && node.startsWith('${')) return
  if (Array.isArray(node)) {
    for (const item of node)
      checkSource(service, actual.items ?? {}, item, where)
  } else if (node && typeof node === 'object') {
    for (const [key, item] of Object.entries(node)) {
      const property = actual.properties?.[key]
      expect(property, `${where}: 약속서에 ${key}가 없습니다`).toBeDefined()
      checkSource(service, property as Schema, item, `${where}.${key}`)
    }
  } else {
    expect(
      actual.enum,
      `${where}: ${String(node)}을 어디서 얻는지 알 수 없습니다`
    ).toContain(node)
  }
}

function pick(from: string, body: unknown, headers: Record<string, string>) {
  if (from.startsWith('/'))
    return from
      .slice(1)
      .split('/')
      .reduce<unknown>((at, key) => (at as Json | undefined)?.[key], body)
  const [header, query] = from.split('?')
  const value = headers[header]
  return query ? new URL(value).searchParams.get(query) : value
}

const events = new Ajv2020({ strict: false, allErrors: true })
addFormats(events)
const eventSchemas = new Map<string, Json>(
  services.flatMap(service => {
    const folder = path.join(root, service, 'events')
    let files: string[] = []
    try {
      files = readdirSync(folder)
    } catch {
      // auth와 insight는 이벤트를 내지 않는다
    }
    return files.map(file => {
      const schema = JSON.parse(read(`${service}/events/${file}`)) as Json
      return [`${service}/${file.replace('.schema.json', '')}`, schema] as const
    })
  })
)

const called = new Set<string>()
const emitted = new Set<string>()

function runCall(step: Step, known: Json, where: string) {
  const operation = operations.get(step.call as string)
  if (!operation) throw new Error(`${where}: 약속서에 없는 API입니다`)
  called.add(step.call as string)
  const { service } = operation

  const schemes = (operation.security ?? []).flatMap(item => Object.keys(item))
  const isInternal = step.from !== 'web' && step.from !== 'browser'
  if (schemes.length === 0) {
    expect(
      step.token ?? step.credentials,
      `${where}: 인증이 필요 없습니다`
    ).toBe(undefined)
  } else if (schemes.includes('clientBasic')) {
    expect(step.credentials, `${where}: 클라이언트 인증이 필요합니다`).toBe(
      step.from
    )
  } else {
    expect(schemes, `${where}: 부를 수 없는 쪽이 부릅니다`).toContain(
      isInternal ? 'serviceToken' : 'userToken'
    )
    expect(step.token, `${where}: 토큰이 맞지 않습니다`).toBe(
      isInternal ? `\${${step.from}_token}` : '${access_token}'
    )
    fill(step.token, known, where)
  }

  for (const place of ['path', 'query'] as const) {
    const sent = step[place] ?? {}
    const allowed = (operation.parameters ?? [])
      .map(parameter => resolve(service, parameter))
      .filter(parameter => parameter.in === place)
    expect(
      allowed.map(parameter => parameter.name),
      `${where}: 약속서에 없는 매개변수입니다`
    ).toEqual(expect.arrayContaining(Object.keys(sent)))
    for (const { name, required, schema } of allowed) {
      if (!(name in sent)) {
        expect(required ?? false, `${where}: ${name}이 빠졌습니다`).toBe(false)
        continue
      }
      checkSource(service, schema, sent[name], `${where} ${name}`)
      check(service, schema, fill(sent[name], known, where), `${where} ${name}`)
    }
  }

  if (step.body !== undefined || operation.requestBody?.required) {
    const content = Object.values(operation.requestBody?.content ?? {})[0]
    if (!content) throw new Error(`${where}: 본문을 받지 않는 API입니다`)
    checkSource(service, content.schema, step.body, `${where} 본문`)
    check(
      service,
      content.schema,
      fill(step.body, known, where),
      `${where} 본문`
    )
  }

  if (!step.expect) throw new Error(`${where}: 기대하는 응답이 없습니다`)
  const { status, headers = {} } = step.expect
  const declared = operation.responses[String(status)]
  if (!declared) throw new Error(`${where}: 약속서에 ${status} 응답이 없습니다`)
  const response = resolve(service, declared)
  for (const [name, header] of Object.entries(response.headers ?? {})) {
    if (header.required) expect(headers, where).toHaveProperty(name)
    if (name in headers) check(service, header.schema, headers[name], where)
  }
  expect(Object.keys(response.headers ?? {}), where).toEqual(
    expect.arrayContaining(Object.keys(headers))
  )
  const content = Object.values(response.content ?? {})[0]
  expect(step.expect.body !== undefined, `${where}: 응답 본문의 유무`).toBe(
    content !== undefined
  )
  const body = fill(step.expect.body, known, where)
  if (content) check(service, content.schema, body, `${where} 응답`)

  for (const [name, from] of Object.entries(step.save ?? {})) {
    const value = pick(from, body, headers)
    expect(
      value ?? undefined,
      `${where}: ${from}이 응답에 없습니다`
    ).toBeDefined()
    known[name] = value
  }
}

function run(steps: Step[], known: Json, label: string) {
  steps.forEach((step, index) => {
    const where = `${label} ${index + 1}단계 ${step.call ?? step.event ?? ''}`
    if (step.call) return runCall(step, known, where)
    if (step.event) {
      const schema = eventSchemas.get(step.event)
      if (!schema) throw new Error(`${where}: 이벤트 형식이 없습니다`)
      emitted.add(step.event)
      const [example] = schema.examples as Json[]
      const validate = events.getSchema(schema.$id as string)
      const message = { ...example, data: fill(step.data, known, where) }
      expect(validate?.(message) ? [] : validate?.errors, where).toEqual([])
      return
    }
    expect(step.client, `${where}: 알 수 없는 단계입니다`).toBeTypeOf('string')
    for (const name of step.uses ?? [])
      expect(known, `${where}: ${name}을 얻은 적이 없습니다`).toHaveProperty(
        name
      )
    Object.assign(known, step.makes)
  })
}

const flows = new Map(
  readdirSync(path.join(root, 'flows'))
    .filter(file => file.endsWith('.yaml'))
    .sort()
    .map(file => [
      file.replace('.yaml', ''),
      parse(read(`flows/${file}`)) as Flow,
    ])
)

/** 앞 흐름부터 이어서 따라간다 */
function follow(name: string): Json {
  const flow = flows.get(name)
  if (!flow) throw new Error(`${name} 흐름이 없습니다`)
  const known = { ...(flow.after ? follow(flow.after) : {}), ...flow.inputs }
  run(flow.steps, known, name)
  return known
}

describe('이벤트 형식', () => {
  it.each([...eventSchemas])('%s 의 예시가 형식과 같다', (_name, schema) => {
    const validate = events.compile(schema)
    for (const example of schema.examples as unknown[])
      expect(validate(example) ? [] : validate.errors).toEqual([])
    expect(JSON.stringify(schema)).not.toContain('additionalProperties')
    expect(JSON.stringify(schema)).not.toContain('user_id')
  })
})

describe('핵심 흐름', () => {
  it('다섯 개가 모두 있다', () => expect(flows.size).toBe(5))

  it.each([...flows.keys()])('%s 을 끝까지 따라갈 수 있다', name => {
    follow(name)
  })

  const branches = [...flows].flatMap(([name, flow]) =>
    (flow.branches ?? []).map(branch => ({ name, title: branch.name, branch }))
  )
  it.each(branches)('$name: $title', ({ name, title, branch }) => {
    run(branch.steps, follow(name), `${name} (${title})`)
  })

  it('흐름이 지나가지 않는 API와 이벤트를 알고 있다', () => {
    expect([...operations.keys()].filter(name => !called.has(name))).toEqual([
      'auth.getOpenidConfiguration',
      'auth.withdraw',
      'auth.searchAccounts',
      'auth.suspendAccount',
      'auth.resumeAccount',
      'analysis.getUsage',
      'analysis.listPopular',
      'analysis.getEvidenceDefault',
      'analysis.setEvidenceDefault',
      'analysis.clearEvidenceDefault',
      'analysis.getWeeklyMail',
      'analysis.setWeeklyMail',
      'analysis.clearWeeklyMail',
      'analysis.confirmWeeklyMail',
      'analysis.unsubscribeWeeklyMail',
      'analysis.listNotices',
      'analysis.getNoticeBanner',
      'analysis.dismissNotice',
      'analysis.createNotice',
      'analysis.updateNotice',
      'analysis.deleteNotice',
      'analysis.countCards',
      'analysis.eraseUser',
      'analysis.listSubscriptionCounts',
      'analysis.listSubscriptions',
      'market-data.getPriceStatus',
      'market-data.listPriceFailures',
      'market-data.recollectPrice',
      'market-data.listSplits',
      'market-data.putSplit',
      'market-data.decideSplit',
      'trend-data.getInterestStatus',
      'trend-data.listInterestFailures',
      'trend-data.recollectInterest',
      'insight.getDiscoveryBudget',
    ])
    expect([...eventSchemas.keys()].filter(name => !emitted.has(name))).toEqual(
      ['market-data/split.detected']
    )
  })
})
