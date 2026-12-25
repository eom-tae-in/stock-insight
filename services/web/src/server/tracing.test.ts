// @vitest-environment node
import { createServer } from 'node:http'
import type { AddressInfo } from 'node:net'
import { SpanKind, trace } from '@opentelemetry/api'
import {
  InMemorySpanExporter,
  SimpleSpanProcessor,
} from '@opentelemetry/sdk-trace'
import { afterAll, beforeAll, expect, it, vi } from 'vitest'
import { logError, tracedFetch } from './tracing'
import { startTracing } from './tracing-start'

const kept = new InMemorySpanExporter()
const service = createServer((request, response) =>
  response.end(request.headers.traceparent)
)
let address: URL

beforeAll(async () => {
  startTracing(1, [new SimpleSpanProcessor({ exporter: kept })])
  await new Promise<void>(resolve => service.listen(0, '127.0.0.1', resolve))
  address = new URL(
    `http://127.0.0.1:${(service.address() as AddressInfo).port}`
  )
})
afterAll(() => service.close())

/** Next.js가 요청을 받을 때 하는 것과 같다. 다른 서비스가 받은 번호를 준다. */
const receive = (path: string) =>
  trace
    .getTracer('next.js')
    .startActiveSpan(
      `GET ${path}`,
      { kind: SpanKind.SERVER, attributes: { 'http.target': path } },
      async span => {
        logError('확인')
        const passed = await (await tracedFetch(address)).text()
        span.end()
        return { id: span.spanContext().traceId, passed }
      }
    )

it('API 요청을 남기고 추적 번호를 다른 서비스와 로그에 넘긴다', async () => {
  const log = vi.spyOn(console, 'error').mockImplementation(() => {})
  const { id, passed } = await receive('/api/v1/cards')
  expect(passed).toMatch(new RegExp(`^00-${id}-[0-9a-f]{16}-01$`))
  expect(log).toHaveBeenCalledWith(`확인 trace_id=${id}`)
  expect(
    kept.getFinishedSpans().map(span => span.spanContext().traceId)
  ).toEqual([id])
})

it('화면을 여는 요청은 남기지 않는다', async () => {
  vi.spyOn(console, 'error').mockImplementation(() => {})
  kept.reset()
  expect((await receive('/login')).passed).toMatch(/-00$/)
  expect(kept.getFinishedSpans()).toEqual([])
})

it('비율이 잘못되면 켜지 않는다', () => {
  expect(() => startTracing(Number('많이'))).toThrow()
})
