import type { components as Analysis } from '@/server/api/analysis'
import type { components as Auth } from '@/server/api/auth'
import type { components as Insight } from '@/server/api/insight'
import type { components as Market } from '@/server/api/market-data'
import type { components as Trend } from '@/server/api/trend-data'

// 약속서에서 만든 타입에 화면이 쓰는 이름을 붙인다. 손으로 다시 적지 않는다.
export type Account = Auth['schemas']['Account']
export type Card = Analysis['schemas']['Card']
export type CardPage = Analysis['schemas']['CardPage']
export type Collection = Analysis['schemas']['Collection']
export type NewCard = Analysis['schemas']['NewCard']
export type Usage = Analysis['schemas']['Usage']
export type Popular = Analysis['schemas']['Popular']
export type EvidenceDefault = Analysis['schemas']['EvidenceDefault']
export type DailyQuota = Analysis['schemas']['DailyQuota']
export type Stock = Market['schemas']['Stock']
export type PriceSeries = Market['schemas']['PriceSeries']
export type PricePoint = Market['schemas']['PricePoint']
export type Interval = Market['schemas']['Interval']
export type CollectionState = Market['schemas']['CollectionState']
export type InterestKey = Trend['schemas']['InterestKey']
export type InterestSeries = Trend['schemas']['InterestSeries']
export type InterestPoint = Trend['schemas']['InterestPoint']
export type InterestConditions = Trend['schemas']['InterestConditions']
export type Provider = Trend['schemas']['Provider']
export type Pair = Insight['schemas']['Pair']
export type Relation = Insight['schemas']['Relation']
export type Evidence = Insight['schemas']['Evidence']
export type Discovery = Insight['schemas']['Discovery']
export type DiscoveryTarget = Insight['schemas']['DiscoveryTarget']
export type DiscoveryResults = Insight['schemas']['DiscoveryResults']
export type DiscoveryItem = DiscoveryResults['items'][number]
export type StockFacts = Insight['schemas']['StockFacts']
export type Problem =
  | Analysis['schemas']['Problem']
  | Insight['schemas']['Problem']
  | Market['schemas']['Problem']
  | Trend['schemas']['Problem']
export type ProblemCode = Problem['code']
