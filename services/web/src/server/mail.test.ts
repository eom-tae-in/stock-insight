// @vitest-environment node
import { describe, expect, it } from 'vitest'
import { clientIp } from './mail'

describe('clientIp', () => {
  it.each([
    [{}, ''],
    [{ 'x-forwarded-for': '203.0.113.7' }, '203.0.113.7'],
    // 앞의 값은 브라우저가 적어 보낸 것이다.
    [{ 'x-forwarded-for': '1.1.1.1, 203.0.113.7' }, '203.0.113.7'],
    [
      {
        'cf-connecting-ip': '203.0.113.7',
        'x-forwarded-for': '1.1.1.1, 203.0.113.7, 10.42.0.5',
      },
      '203.0.113.7',
    ],
  ])('%j', (headers, expected) => {
    expect(clientIp(new Headers(headers as Record<string, string>))).toBe(
      expected
    )
  })
})
