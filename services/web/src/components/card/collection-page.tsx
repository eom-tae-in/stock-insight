'use client'
import { useState } from 'react'
import { useRouter } from 'next/navigation'
import { ChartLine, Hash, Plus } from 'lucide-react'
import { LoadError } from '@/components/common/load-error'
import { Message } from '@/components/common/message'
import { PageTitle } from '@/components/layout/page-title'
import { openSearch } from '@/components/search/open-search'
import { useMedia } from '@/lib/use-media'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { useCards, useRelations, useUsage } from '@/lib/api/queries'
import { sortCards } from '@/lib/relation'
import type { Card, Collection, Usage } from '@/lib/types'
import { CounterpartDialog, subjectOf } from './counterpart-dialog'
import { DeleteDialog } from './delete-dialog'
import { PairCard } from './pair-card'

const TEXTS = {
  STOCKS: {
    title: '내 종목',
    add: '종목 추가',
    icon: ChartLine,
    empty: '아직 저장한 종목이 없어요',
    hint: '종목을 검색해 저장하면 매일 알아서 갱신돼요',
    limits: (saved: Usage['saved']) =>
      [
        ['국내', saved.kr_stocks],
        ['미국', saved.us_stocks],
      ] as const,
  },
  KEYWORDS: {
    title: '내 키워드',
    add: '키워드 추가',
    icon: Hash,
    empty: '아직 저장한 키워드가 없어요',
    hint: '키워드를 검색해 저장하면 매일 알아서 갱신돼요',
    limits: (saved: Usage['saved']) =>
      [
        ['네이버', saved.naver_keywords],
        ['Google', saved.google_keywords],
      ] as const,
  },
} as const

export function CollectionPage({
  collection,
}: {
  readonly collection: Collection
}) {
  const text = TEXTS[collection]
  const cards = useCards(collection)
  const usage = useUsage()
  const relations = useRelations(cards.data)
  const [deleting, setDeleting] = useState<Card | null>(null)
  const [picking, setPicking] = useState<Card | null>(null)
  const search = useOpenSearch()

  const sorted = sortCards(cards.data ?? [], relations.relationOf)
  return (
    <>
      <PageTitle text={text.title} />
      <div className="flex items-end justify-between gap-4">
        <div>
          <h1 className="text-2xl leading-8 font-semibold">{text.title}</h1>
          <p className="text-text-secondary mt-0.5 min-h-5 text-[13px]">
            {usage.data &&
              text
                .limits(usage.data.saved)
                .map(([name, { used, limit }]) => `${name} ${used}/${limit}`)
                .join(' · ')}
          </p>
        </div>
        {sorted.length > 0 && (
          <Button onClick={search} className="max-md:h-11">
            <Plus /> {text.add}
          </Button>
        )}
      </div>
      <div className="mt-5">
        {cards.isError ? (
          <Panel>
            <LoadError
              error={cards.error}
              title="카드를 불러오지 못했어요"
              description="저장한 카드는 그대로 있어요. 잠시 뒤 다시 시도해 주세요."
              onRetry={() => void cards.refetch()}
            />
          </Panel>
        ) : cards.isPending ? (
          <Grid label="카드를 불러오는 중">
            {Array.from({ length: 6 }, (_, index) => (
              <Placeholder key={index} />
            ))}
          </Grid>
        ) : sorted.length === 0 ? (
          <Panel>
            <Message
              icon={text.icon}
              title={text.empty}
              description={text.hint}
              action={<Button onClick={search}>키워드나 종목 검색하기</Button>}
            />
          </Panel>
        ) : (
          <Grid label={text.title}>
            {sorted.map(card => (
              <PairCard
                key={card.card_id}
                card={card}
                relation={relations.relationOf(card)}
                onDelete={() => setDeleting(card)}
                onPick={() => setPicking(card)}
              />
            ))}
          </Grid>
        )}
      </div>
      {deleting && (
        <DeleteDialog card={deleting} onClose={() => setDeleting(null)} />
      )}
      {picking && (
        <CounterpartDialog
          subject={subjectOf(picking)}
          attachTo={
            picking.stock && picking.keyword ? undefined : picking.card_id
          }
          onClose={() => setPicking(null)}
        />
      )}
    </>
  )
}

/** PC는 검색 창을, 휴대폰은 검색 화면을 연다. */
export function useOpenSearch() {
  const router = useRouter()
  const narrow = useMedia('(max-width: 767px)')
  return () => (narrow ? router.push('/search') : openSearch())
}

function Grid({
  label,
  children,
}: {
  readonly label: string
  readonly children: React.ReactNode
}) {
  return (
    <section
      aria-label={label}
      className="grid grid-cols-1 gap-4 lg:grid-cols-2 xl:grid-cols-3"
    >
      {children}
    </section>
  )
}

function Panel({ children }: { readonly children: React.ReactNode }) {
  return <div className="bg-card rounded-lg border py-8">{children}</div>
}

function Placeholder() {
  return (
    <div className="bg-card flex h-[260px] flex-col gap-3 rounded-lg border p-4">
      <Skeleton className="h-9" />
      <Skeleton className="h-[30px]" />
      <Skeleton className="flex-1" />
      <Skeleton className="h-5 w-1/2" />
    </div>
  )
}
