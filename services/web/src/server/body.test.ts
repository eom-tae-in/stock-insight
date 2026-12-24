// @vitest-environment node
import { describe, expect, it } from 'vitest'
import { readBody } from './body'

const KB = 1024

function streamed(chunks: number, headers?: Record<string, string>) {
  let sent = 0
  const body = new ReadableStream<Uint8Array>(
    {
      pull(controller) {
        if (sent === chunks) return controller.close()
        sent += 1
        controller.enqueue(new Uint8Array(KB))
      },
    },
    { highWaterMark: 0 }
  )
  const request = new Request('http://localhost:3000', {
    method: 'POST',
    body,
    headers,
    duplex: 'half',
  } as RequestInit)
  return { request, sent: () => sent }
}

describe('readBody', () => {
  it('한도까지는 그대로 준다', async () => {
    expect((await readBody(streamed(64).request)).byteLength).toBe(64 * KB)
    const none = new Request('http://localhost:3000', { method: 'DELETE' })
    expect((await readBody(none)).byteLength).toBe(0)
  })

  it('길이를 적지 않아도 한도를 넘는 순간 그만 읽는다', async () => {
    const { request, sent } = streamed(10_000)
    await expect(readBody(request)).rejects.toMatchObject({ status: 413 })
    expect(sent()).toBeLessThan(70)
  })

  it('크다고 적은 요청은 읽지 않는다', async () => {
    const { request, sent } = streamed(100, {
      'content-length': String(100 * KB),
    })
    await expect(readBody(request)).rejects.toMatchObject({ status: 413 })
    expect(sent()).toBe(0)
  })
})
