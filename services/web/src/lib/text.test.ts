import { expect, it } from 'vitest'
import {
  describeConditions,
  formatPercent,
  formatPrice,
  interestName,
} from './format'
import { josa } from './josa'
import { parseKeywordRequest } from './keyword-request'

it('받침에 맞는 조사를 붙인다', () => {
  expect(josa('반도체', '과', '와')).toBe('반도체와')
  expect(josa('삼성', '과', '와')).toBe('삼성과')
  expect(josa('HBM', '과', '와')).toBe('HBM과')
  expect(josa('AI', '과', '와')).toBe('AI와')
  expect(josa('알파벳 A(구글)', '을', '를')).toBe('알파벳 A(구글)을')
  expect(josa('씨 리미티드(쇼피)', '을', '를')).toBe('씨 리미티드(쇼피)를')
})

it('가격과 비율', () => {
  expect(formatPrice(79800, 'KRW')).toBe('₩79,800')
  expect(formatPrice(1234.5, 'USD')).toBe('$1,234.50')
  expect(formatPercent(4.23)).toBe('+4.2%')
  expect(formatPercent(-0.04)).toBe('0.0%')
})

it('조건 설명', () => {
  expect(describeConditions({ device: 'all', gender: 'all' })).toBe('전체')
  expect(
    describeConditions({ device: 'mo', gender: 'f', ages: ['4', '5'] })
  ).toBe('모바일 · 여성 · 25~29세, 30~34세')
  expect(describeConditions({ geo: 'WW' })).toBe('전 세계')
})

it('차트의 키워드 이름에 고른 조건을 붙인다', () => {
  expect(interestName('쿠션', 'NAVER', { gender: 'all', ages: [] })).toBe(
    '쿠션'
  )
  expect(interestName('쿠션', 'NAVER', { gender: 'f' })).toBe('쿠션 (여성)')
  expect(interestName('hbm', 'GOOGLE', { geo: 'WW' })).toBe('hbm')
  expect(interestName('hbm', 'NAVER', { device: 'all' }, true)).toBe(
    'hbm (네이버 · 전체)'
  )
})

it('주소의 키워드 조건을 확인한다', () => {
  expect(
    parseKeywordRequest({ provider: 'NAVER', keyword: ' 반도체 ', ages: '4' })
  ).toEqual({
    provider: 'NAVER',
    keyword: '반도체',
    device: 'all',
    gender: 'all',
    ages: ['4'],
  })
  expect(parseKeywordRequest({ provider: 'GOOGLE', keyword: 'ai' })).toEqual({
    provider: 'GOOGLE',
    keyword: 'ai',
    geo: 'WW',
  })
  expect(parseKeywordRequest({ provider: 'NAVER', keyword: '' })).toBeNull()
  expect(
    parseKeywordRequest({ provider: 'GOOGLE', keyword: 'ai', geo: 'XX' })
  ).toBeNull()
})
