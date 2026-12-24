import { expect, it, vi } from 'vitest'
import { batchLoader } from './batch'

it('함께 부른 키를 모으고, 최대 개수마다 나눈다', async () => {
  const load = vi.fn(async (keys: readonly string[]) =>
    keys.map(key => ({ key }))
  )
  const get = batchLoader(load, item => item.key, { size: 2, delay: 0 })
  const results = await Promise.all(['a', 'b', 'a', 'c'].map(get))
  expect(results.map(item => item.key)).toEqual(['a', 'b', 'a', 'c'])
  expect(load.mock.calls).toEqual([[['a', 'b']], [['c']]])
})

it('한 묶음이 실패해도 다른 묶음은 온다', async () => {
  const get = batchLoader(
    async keys => {
      if (keys.includes('bad')) throw new Error('실패')
      return keys.map(key => ({ key }))
    },
    item => item.key,
    { size: 1, delay: 0 }
  )
  const [good, bad] = await Promise.allSettled([get('good'), get('bad')])
  expect(good.status).toBe('fulfilled')
  expect(bad.status).toBe('rejected')
})
