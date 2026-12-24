/**
 * 짧은 시간에 들어온 키를 모아 한 번에 부른다. 카드마다 따로 부르면 요청 한도(분당 120번)를 금방 넘는다.
 * 계약의 한 번 최대 개수(size)를 넘으면 나눠 부른다.
 */
export function batchLoader<T>(
  load: (keys: readonly string[]) => Promise<readonly T[]>,
  keyOf: (item: T) => string,
  { size = 20, delay = 10 } = {}
): (key: string) => Promise<T> {
  type Waiter = {
    readonly resolve: (item: T) => void
    readonly reject: (error: unknown) => void
  }
  let waiting = new Map<string, Waiter[]>()

  async function flush() {
    const batch = waiting
    waiting = new Map()
    const keys = [...batch.keys()]
    const chunks: string[][] = []
    for (let i = 0; i < keys.length; i += size)
      chunks.push(keys.slice(i, i + size))
    await Promise.all(
      chunks.map(async chunk => {
        try {
          const items = await load(chunk)
          const found = new Map(items.map(item => [keyOf(item), item]))
          for (const key of chunk) {
            const item = found.get(key)
            for (const waiter of batch.get(key) ?? [])
              if (item === undefined)
                waiter.reject(new Error(`응답에 없는 키: ${key}`))
              else waiter.resolve(item)
          }
        } catch (error: unknown) {
          for (const key of chunk)
            for (const waiter of batch.get(key) ?? []) waiter.reject(error)
        }
      })
    )
  }

  return key =>
    new Promise<T>((resolve, reject) => {
      if (waiting.size === 0) setTimeout(() => void flush(), delay)
      waiting.set(key, [...(waiting.get(key) ?? []), { resolve, reject }])
    })
}
