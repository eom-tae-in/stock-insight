// @vitest-environment node
import { readFileSync } from 'node:fs'
import path from 'node:path'
import { expect, it } from 'vitest'
import { eventProblems, type EventSchema } from './event-compat.ts'

const load = (): EventSchema & { examples: { data: object }[] } =>
  JSON.parse(
    readFileSync(
      path.join(
        import.meta.dirname,
        '../market-data/events/prices.updated.schema.json'
      ),
      'utf8'
    )
  )
const data = (schema: EventSchema) => schema.properties!.data!.properties!

it('그대로거나 칸을 추가하면 통과한다', () => {
  expect(eventProblems(load(), load())).toEqual([])
  const added = load()
  data(added).source = { type: 'string' }
  Object.assign(added.examples[0]!.data, { source: 'yahoo' })
  expect(eventProblems(load(), added)).toEqual([])
})

it('칸을 지우거나 타입을 바꾸면 막는다', () => {
  const removed = load()
  delete data(removed).revision
  expect(eventProblems(load(), removed)).toEqual(['/data/revision이 없어졌다'])
  const changed = load()
  data(changed).revision = { type: 'string' }
  expect(eventProblems(load(), changed)).toHaveLength(1)
})

it('새 예시가 옛 스키마에 맞지 않으면 막는다', () => {
  const widened = load()
  Object.assign(widened.examples[0]!.data, { market: 'JP' })
  expect(eventProblems(load(), widened)).toHaveLength(1)
})
