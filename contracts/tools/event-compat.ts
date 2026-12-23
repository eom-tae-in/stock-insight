import Ajv2020 from 'ajv/dist/2020.js'
import addFormats from 'ajv-formats'

export interface EventSchema {
  [key: string]: unknown
  properties?: Record<string, EventSchema>
  items?: EventSchema
  examples?: unknown[]
}

/** 옛 스키마를 읽는 서비스가 새 메시지를 받아도 되는지 본다. 깨지는 이유를 돌려준다. */
export function eventProblems(before: EventSchema, after: EventSchema) {
  const problems = removedFields(before, after, '')
  if (!after.examples?.length) problems.push('예시 메시지가 없다')
  const ajv = new Ajv2020({ strict: false, allErrors: true })
  addFormats(ajv)
  const accepts = ajv.compile(before)
  for (const example of after.examples ?? [])
    if (!accepts(example))
      problems.push(
        `새 예시가 옛 스키마를 통과하지 못한다: ${ajv.errorsText(accepts.errors)}`
      )
  return problems
}

function removedFields(
  before: EventSchema,
  after: EventSchema,
  at: string
): string[] {
  const problems: string[] = []
  for (const key of ['type', 'const', 'format'])
    if (JSON.stringify(before[key]) !== JSON.stringify(after[key]))
      problems.push(`${at || '맨 위'}의 ${key}이 바뀌었다`)
  for (const [name, field] of Object.entries(before.properties ?? {})) {
    const next = after.properties?.[name]
    if (next) problems.push(...removedFields(field, next, `${at}/${name}`))
    else problems.push(`${at}/${name}이 없어졌다`)
  }
  if (before.items)
    problems.push(...removedFields(before.items, after.items ?? {}, `${at}[]`))
  return problems
}
