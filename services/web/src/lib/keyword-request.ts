import { z } from 'zod'
import { AGES, GEOS } from './format'
import type { KeywordRequest } from './api/queries'

const ages = Object.keys(AGES) as (keyof typeof AGES)[]
const geos = Object.keys(GEOS) as (keyof typeof GEOS)[]
const keyword = z.string().trim().min(1).max(100)

const schema = z.discriminatedUnion('provider', [
  z.object({
    provider: z.literal('NAVER'),
    keyword,
    device: z.enum(['all', 'pc', 'mo']).default('all'),
    gender: z.enum(['all', 'm', 'f']).default('all'),
    ages: z
      .preprocess(
        value => (typeof value === 'string' ? [value] : value),
        z.array(z.enum(ages)).min(1)
      )
      .optional(),
  }),
  z.object({
    provider: z.literal('GOOGLE'),
    keyword,
    geo: z.enum(geos).default('WW'),
  }),
])

/** 주소의 조건. 하나라도 틀리면 null. */
export function parseKeywordRequest(input: object): KeywordRequest | null {
  const result = schema.safeParse(input)
  return result.success ? result.data : null
}
