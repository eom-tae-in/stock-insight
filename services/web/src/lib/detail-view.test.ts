import { describe, expect, it } from 'vitest'
import { detailHref, detailQuery, parseDetailView } from './detail-view'

const parse = (query: string) => parseDetailView(new URLSearchParams(query))

describe('상세 화면의 주소', () => {
  it('카드에서 열면 상대 하나를 붙여 5년을 주 단위로 본다', () => {
    const href = detailHref('STOCKS', 'KR|005930', 'naver|반도체|ages=')
    expect(href.startsWith('/stocks/detail?')).toBe(true)
    expect(parse(href.split('?')[1])).toEqual({
      base: 'KR|005930',
      pair: 'naver|반도체|ages=',
      added: ['naver|반도체|ages='],
      layout: undefined,
      period: '5y',
      interval: 'week',
    })
  })

  it('붙인 것, 보기 방식, 기간을 담고 그대로 되살린다', () => {
    const today = new Date().toISOString().slice(0, 10)
    const from = `${Number(today.slice(0, 4)) - 1}-02-01`
    const view = {
      base: 'KR|005930',
      pair: 'naver|a',
      added: ['naver|a', 'google|b'],
      layout: 'list',
      period: { from, to: `${from.slice(0, 4)}-05-01` },
      interval: 'day',
    } as const
    expect(parse(detailQuery(view))).toEqual(view)
    const cleared = { ...view, added: [] }
    expect(parse(detailQuery(cleared))).toEqual(cleared)
  })

  it('틀린 값은 기본값으로 바꾸고, 4개째부터는 버린다', () => {
    expect(
      parse(
        'key=a&with=b&with=b&with=a&with=c&with=d&with=e&view=x&from=2025-13-01&to=2025-12-01&unit=year'
      )
    ).toEqual({
      base: 'a',
      pair: undefined,
      added: ['b', 'c', 'd'],
      layout: undefined,
      period: '5y',
      interval: 'week',
    })
    expect(parse('pair=b')).toBeNull()
  })
})
