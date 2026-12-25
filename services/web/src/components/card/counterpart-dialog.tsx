'use client'
import { useId, useState } from 'react'
import Link from 'next/link'
import { toast } from 'sonner'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogTitle,
} from '@/components/ui/dialog'
import { Skeleton } from '@/components/ui/skeleton'
import {
  keywordOptions,
  NO_STOCK,
  OptionRow,
  stockOption,
  type Option,
} from '@/components/search/options'
import { SearchField } from '@/components/search/search-field'
import { useDebounced } from '@/components/search/use-debounced'
import { ApiError } from '@/lib/api/client'
import {
  resolveKeyword,
  useAttachCounterpart,
  useCards,
  useCreateCard,
  useStockSearch,
} from '@/lib/api/queries'
import { discoverHref } from '@/lib/detail-view'
import { josa } from '@/lib/josa'
import type { Card, Collection, NewCard } from '@/lib/types'
import { SaveLimitDialog } from './limit-dialogs'

/** 카드의 주인공. 내 종목이면 종목, 내 키워드면 키워드다. */
export type Subject = {
  readonly collection: Collection
  readonly seriesKey: string
  readonly name: string
}

export const subjectOf = (card: Card): Subject => {
  const side = card.collection === 'STOCKS' ? card.stock : card.keyword
  if (!side) throw new Error('주인공이 없는 카드')
  return {
    collection: card.collection,
    seriesKey: side.series_key,
    name: 'name' in side ? side.name : side.label,
  }
}

type Chosen = { readonly key: string; readonly label?: string }

async function chosenSeries(option: Option): Promise<Chosen> {
  if (option.type === 'stock') return { key: option.stock.series_key }
  const label = option.request.keyword
  if (option.seriesKey) return { key: option.seriesKey, label }
  const { series_key } = await resolveKeyword(option.request)
  return { key: series_key, label }
}

function newCard(subject: Subject, chosen: Chosen | null): NewCard {
  return subject.collection === 'STOCKS'
    ? {
        collection: 'STOCKS',
        stock_series_key: subject.seriesKey,
        ...(chosen && {
          interest_series_key: chosen.key,
          keyword_label: chosen.label,
        }),
      }
    : {
        collection: 'KEYWORDS',
        interest_series_key: subject.seriesKey,
        keyword_label: subject.name,
        ...(chosen && { stock_series_key: chosen.key }),
      }
}

export function CounterpartDialog({
  subject,
  attachTo,
  allowSingle = false,
  onClose,
  onSaved,
}: {
  readonly subject: Subject
  /** 상대를 붙일 단독 카드. 없으면 새 카드를 저장한다. */
  readonly attachTo?: string
  readonly allowSingle?: boolean
  readonly onClose: () => void
  readonly onSaved?: (card: Card) => void
}) {
  const listId = useId()
  const wantsKeyword = subject.collection === 'STOCKS'
  const other = wantsKeyword ? '키워드' : '종목'
  const [text, setText] = useState('')
  const [picked, setPicked] = useState<Option | null>(null)
  const [saving, setSaving] = useState(false)
  const [full, setFull] = useState<readonly string[] | null>(null)
  const query = useDebounced(text.trim())
  const search = useStockSearch(wantsKeyword ? '' : query)
  const mine = useSavedOptions(wantsKeyword, subject.seriesKey)
  const create = useCreateCard()
  const attach = useAttachCounterpart()

  const options = !query
    ? mine
    : wantsKeyword
      ? keywordOptions(query)
      : (search.data ?? []).map(stockOption)

  async function save(option: Option | null) {
    setSaving(true)
    const keys = [subject.seriesKey]
    try {
      const chosen = option && (await chosenSeries(option))
      if (chosen) keys.push(chosen.key)
      const card =
        attachTo && chosen
          ? await attach.mutateAsync({
              cardId: attachTo,
              counterpart_series_key: chosen.key,
              keyword_label: chosen.label,
            })
          : await create.mutateAsync(newCard(subject, chosen))
      toast.success(
        subject.collection === 'STOCKS'
          ? '내 종목에 저장했어요'
          : '내 키워드에 저장했어요'
      )
      onSaved?.(card)
      onClose()
    } catch (error: unknown) {
      if (!(error instanceof ApiError)) throw error
      if (error.code === 'SAVE_LIMIT_EXCEEDED') setFull(keys)
      else toast.error(saveError(error))
    } finally {
      setSaving(false)
    }
  }

  if (full) return <SaveLimitDialog keys={full} onClose={onClose} />
  return (
    <Dialog open onOpenChange={open => !open && onClose()}>
      <DialogContent className="bg-card flex max-h-[calc(100dvh-4rem)] flex-col sm:max-w-[480px]">
        <div className="flex flex-col gap-1 pr-6">
          <DialogTitle className="leading-7">
            {josa(subject.name, '과', '와')} 함께 볼 {other}
          </DialogTitle>
          <DialogDescription>
            하나를 고르면 둘이 같이 움직였는지 알려 드려요
          </DialogDescription>
        </div>
        <SearchField
          autoFocus
          aria-label={`${other} 검색`}
          placeholder={`${other} 검색`}
          aria-controls={listId}
          value={text}
          onChange={event => {
            setText(event.target.value)
            setPicked(null)
          }}
          onKeyDown={event => {
            // 한글을 조합하는 동안의 Enter는 글자를 끝내는 것이지 고르는 것이 아니다.
            if (event.nativeEvent.isComposing || options.length === 0) return
            const index = options.findIndex(({ id }) => id === picked?.id)
            if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
              event.preventDefault()
              const step = event.key === 'ArrowDown' ? 1 : -1
              const next =
                index < 0 && step < 0
                  ? options.length - 1
                  : (index + step + options.length) % options.length
              setPicked(options[next])
              document
                .getElementById(`${listId}-${next}`)
                ?.scrollIntoView({ block: 'nearest' })
            } else if (event.key === 'Enter' && query === text.trim()) {
              // 처음 누르면 맨 위를 고르고, 한 번 더 누르면 저장한다.
              event.preventDefault()
              if (!picked) setPicked(options[0])
              else if (!saving) void save(picked)
            }
          }}
        />
        <div
          id={listId}
          role="listbox"
          aria-label={query ? '검색 결과' : `저장한 ${other}`}
          className="min-h-0 flex-1 overflow-y-auto"
        >
          {search.isLoading ? (
            <Skeleton className="h-[58px]" />
          ) : options.length > 0 ? (
            options.map((option, index) => (
              <OptionRow
                key={option.id}
                id={`${listId}-${index}`}
                option={option}
                selected={picked?.id === option.id}
                onSelect={() => setPicked(option)}
              />
            ))
          ) : (
            <p className="text-text-secondary py-6 text-center text-sm">
              {search.isError
                ? '검색 결과를 불러오지 못했어요. 잠시 뒤 다시 시도해 주세요.'
                : query
                  ? NO_STOCK
                  : `함께 볼 ${josa(other, '을', '를')} 검색해 보세요`}
            </p>
          )}
        </div>
        <p className="text-text-secondary text-[13px] leading-5">
          무엇을 고를지 모르겠으면{' '}
          <Link
            href={discoverHref(subject.collection, subject.seriesKey)}
            prefetch={false}
            className="text-brand-text inline-flex items-center font-medium underline underline-offset-2 max-md:min-h-10"
          >
            관계 높은 {other} 찾기
          </Link>
        </p>
        <div className="flex justify-end gap-2">
          {allowSingle && (
            <Button
              variant="secondary"
              disabled={saving}
              onClick={() => void save(null)}
            >
              {other} 없이 저장
            </Button>
          )}
          <Button
            disabled={!picked || saving}
            onClick={() => picked && void save(picked)}
          >
            저장
          </Button>
        </div>
      </DialogContent>
    </Dialog>
  )
}

function saveError(error: ApiError): string {
  switch (error.code) {
    case 'CARD_ALREADY_EXISTS':
      return '이미 저장한 카드예요'
    case 'COUNTERPART_ALREADY_SET':
      return '이미 짝이 있는 카드예요. 화면을 새로 고쳐 주세요.'
    case 'RATE_LIMITED':
      return '짧은 시간에 요청이 많았어요. 1분 뒤에 다시 해 주세요.'
    case 'NETWORK':
      return '인터넷 연결이 끊겼어요. 연결되면 다시 해 주세요.'
    default:
      return '저장하지 못했어요. 잠시 뒤 다시 시도해 주세요.'
  }
}

/** 아무것도 치지 않았을 때 보일, 이미 저장한 키워드나 종목 */
function useSavedOptions(wantsKeyword: boolean, subjectKey: string): Option[] {
  const stocks = useCards('STOCKS')
  const keywords = useCards('KEYWORDS')
  const cards = [...(keywords.data ?? []), ...(stocks.data ?? [])]
  const paired = new Set(
    cards
      .filter(card =>
        wantsKeyword
          ? card.collection === 'STOCKS' &&
            card.stock?.series_key === subjectKey
          : card.collection === 'KEYWORDS' &&
            card.keyword?.series_key === subjectKey
      )
      .map(card =>
        wantsKeyword ? card.keyword?.series_key : card.stock?.series_key
      )
  )
  const options = new Map<string, Option>()
  for (const { keyword, stock } of cards) {
    if (wantsKeyword && keyword && !paired.has(keyword.series_key))
      options.set(keyword.series_key, {
        type: 'keyword',
        id: keyword.series_key,
        seriesKey: keyword.series_key,
        request: { provider: keyword.provider, keyword: keyword.label },
      })
    if (!wantsKeyword && stock && !paired.has(stock.series_key))
      options.set(stock.series_key, {
        type: 'stock',
        id: stock.series_key,
        stock: { ...stock, product_type: 'STOCK' },
      })
  }
  return [...options.values()].slice(0, 20)
}
