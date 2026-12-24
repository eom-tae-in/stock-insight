'use client'
import { useCallback } from 'react'
import { useRouter } from 'next/navigation'
import { interestLine } from '@/components/chart/model'
import { KeywordIcon } from '@/components/common/entity-icon'
import { LoadError } from '@/components/common/load-error'
import { queryString } from '@/lib/api/client'
import {
  useInterestKey,
  type AnySeries,
  type KeywordRequest,
} from '@/lib/api/queries'
import { describeConditions, providerName } from '@/lib/format'
import type { InterestSeries } from '@/lib/types'
import { KeywordConditions } from './keyword-conditions'
import { InterestNow, InterestYoy } from './metrics'
import { PreviewFrame } from './preview-frame'

export function KeywordPreview({
  request,
}: {
  readonly request: KeywordRequest
}) {
  const router = useRouter()
  const resolved = useInterestKey(request)
  const { keyword } = request
  const toLine = useCallback(
    (series: AnySeries) =>
      interestLine(series as InterestSeries, keyword, {
        color: 'interest',
        style: 'solid',
      }),
    [keyword]
  )
  if (resolved.isError)
    return (
      <LoadError
        error={resolved.error}
        title="키워드를 불러오지 못했어요"
        description="잠시 뒤 다시 시도해 주세요"
        onRetry={() => void resolved.refetch()}
      />
    )
  return (
    <PreviewFrame
      key={queryString(request)}
      subject={{
        collection: 'KEYWORDS',
        seriesKey: resolved.data?.series_key,
        name: keyword,
      }}
      icon={<KeywordIcon size="lg" />}
      subtitle={`${providerName(request.provider)} · ${describeConditions(request)}`}
      conditions={
        <KeywordConditions
          request={request}
          onChange={next =>
            router.replace(`/preview/keyword${queryString(next)}`)
          }
        />
      }
      metrics={series => (
        <>
          <InterestYoy series={series as InterestSeries} />
          <InterestNow series={series as InterestSeries} />
        </>
      )}
      toLine={toLine}
    />
  )
}
