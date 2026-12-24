'use client'
import Link from 'next/link'
import { Check, Search } from 'lucide-react'
import { useOpenSearch } from '@/components/card/collection-page'
import { LoadError } from '@/components/common/load-error'
import { PageTitle } from '@/components/layout/page-title'
import { Kbd } from '@/components/search/search-field'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { shortDate } from '@/lib/format'
import { addDays } from '@/lib/period'
import { ChangeCard } from './change-card'
import { MailOffer } from './mail-offer'
import { Popular } from './popular'
import { useWeeklyChanges } from './use-weekly-changes'

export function HomePage() {
  const { cards, week, changes, error, refetch } = useWeeklyChanges()
  const first = cards?.length === 0
  return (
    <>
      <PageTitle text="홈" />
      {first ? (
        <FirstVisit />
      ) : (
        <>
          <h1 className="text-2xl leading-8 font-semibold">
            이번 주에 달라진 것
          </h1>
          <p className="text-text-secondary mt-0.5 text-[13px] leading-5">
            {shortDate(week)} ~ {shortDate(addDays(week, 6))} 주 기준
          </p>
          <section aria-label="이번 주에 달라진 것" className="mt-5">
            {error ? (
              <div className="bg-card rounded-lg border">
                <LoadError
                  error={error}
                  title="변화를 불러오지 못했어요"
                  description="잠시 뒤 다시 시도해 주세요. 저장한 카드는 그대로 있어요."
                  onRetry={refetch}
                />
              </div>
            ) : !changes ? (
              <div aria-label="변화를 찾는 중" className={GRID}>
                {[0, 1, 2].map(index => (
                  <Placeholder key={index} />
                ))}
              </div>
            ) : changes.length === 0 ? (
              <div className="bg-card flex items-center gap-3 rounded-lg border p-4">
                <Check aria-hidden className="text-success size-5 shrink-0" />
                <div>
                  <p className="font-semibold">이번 주는 큰 변화가 없어요</p>
                  <p className="text-text-secondary text-[13px] leading-5">
                    저장한 카드 {cards?.length}개를 모두 확인했어요
                  </p>
                </div>
              </div>
            ) : (
              <div className={GRID}>
                {changes.map(change => (
                  <ChangeCard key={change.card.card_id} change={change} />
                ))}
              </div>
            )}
          </section>
          {cards && <MailOffer />}
        </>
      )}
      <Popular />
    </>
  )
}

const GRID = 'grid grid-cols-1 gap-4 lg:grid-cols-3'

function Placeholder() {
  return (
    <div className="bg-card flex flex-col gap-3 rounded-lg border p-4">
      <Skeleton className="h-[22px] w-[72px]" />
      <Skeleton className="h-5" />
      <Skeleton className="h-4" />
      <Skeleton className="h-24" />
    </div>
  )
}

/** 저장한 카드가 없을 때. 무엇을 하면 되는지 먼저 알려 준다. */
function FirstVisit() {
  const search = useOpenSearch()
  return (
    <section className="bg-card rounded-lg border p-5 md:p-6">
      <h1 className="text-2xl leading-8 font-semibold text-balance">
        궁금한 키워드나 종목을 검색해 보세요
      </h1>
      <p className="text-text-secondary mt-1.5 text-sm leading-[22px]">
        검색 관심도와 주가를 겹쳐 보고, 같이 움직였는지 한 문장으로 알려 드려요.
        예측은 아니에요.
      </p>
      <div className="mt-5 flex gap-2 max-md:flex-col">
        <button
          type="button"
          onClick={search}
          className="bg-surface-raised text-text-secondary hover:border-border-strong flex h-[38px] flex-1 items-center gap-2.5 rounded-md border px-3 text-[13px] max-md:h-11 max-md:flex-none"
        >
          <Search aria-hidden className="size-4" />
          <span className="flex-1 text-left">예: 삼성전자, 반도체</span>
          <span className="max-md:hidden">
            <Kbd>⌘K</Kbd>
          </span>
        </button>
        <Button variant="secondary" asChild className="h-[38px] max-md:h-11">
          <Link href="/example">예시로 둘러보기</Link>
        </Button>
      </div>
    </section>
  )
}
