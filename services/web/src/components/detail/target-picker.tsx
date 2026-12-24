'use client'
import { useId, useState } from 'react'
import { Plus } from 'lucide-react'
import {
  keywordOptions,
  OptionRow,
  stockOption,
  type Option,
} from '@/components/search/options'
import { SearchField } from '@/components/search/search-field'
import { useDebounced } from '@/components/search/use-debounced'
import { Button } from '@/components/ui/button'
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from '@/components/ui/popover'
import { Skeleton } from '@/components/ui/skeleton'
import {
  useCards,
  useInterestKey,
  useStockSearch,
  useUsage,
  type KeywordRequest,
} from '@/lib/api/queries'
import { MAX_ADDED } from '@/lib/detail-view'
import { isInterestKey } from '@/lib/series'

export type Target = { readonly key: string; readonly label: string }

/** 함께 볼 대상 고르기. 저장하지 않은 것도 검색해서 붙인다. */
export function TargetPicker({
  shown,
  onAdd,
}: {
  /** 이미 차트에 있는 시계열 */
  readonly shown: readonly string[]
  readonly onAdd: (target: Target) => void
}) {
  const [open, setOpen] = useState(false)
  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger asChild>
        <Button variant="ghost" size="sm" className="max-md:h-10">
          <Plus /> 함께 보기
        </Button>
      </PopoverTrigger>
      <PopoverContent
        align="start"
        collisionPadding={16}
        aria-label="함께 볼 대상 고르기"
        className="w-80 max-w-[calc(100vw-2rem)] p-4"
      >
        <Choices
          shown={shown}
          onPick={target => {
            onAdd(target)
            setOpen(false)
          }}
        />
      </PopoverContent>
    </Popover>
  )
}

function Choices({
  shown,
  onPick,
}: {
  readonly shown: readonly string[]
  readonly onPick: (target: Target) => void
}) {
  const id = useId()
  const [text, setText] = useState('')
  const query = useDebounced(text.trim())
  const keywordsFull = shown.filter(isInterestKey).length >= MAX_ADDED
  const stocksFull =
    shown.filter(key => !isInterestKey(key)).length >= MAX_ADDED
  const search = useStockSearch(stocksFull ? '' : query, 5)
  const mine = useMyTargets()
  const usage = useUsage()
  const left = usage.data?.daily.collections.remaining

  const allowed = (key: string) =>
    !shown.includes(key) && !(isInterestKey(key) ? keywordsFull : stocksFull)
  const saved = mine.filter(option => allowed(option.id)).slice(0, 20)
  const found = (search.data ?? [])
    .map(stockOption)
    .filter(option => allowed(option.id))
  const requests =
    query && !keywordsFull
      ? keywordOptions(query).flatMap(option =>
          option.type === 'keyword' ? [option.request] : []
        )
      : []

  return (
    <div className="flex flex-col gap-2">
      <SearchField
        autoFocus
        aria-label="함께 볼 종목이나 키워드 검색"
        aria-controls={id}
        placeholder="종목이나 키워드 검색"
        value={text}
        onChange={event => setText(event.target.value)}
      />
      {!query && saved.length > 0 && (
        <p className="text-text-secondary mt-1 text-xs">내 카드에서</p>
      )}
      <div
        id={id}
        role="listbox"
        aria-label={query ? '검색 결과' : '내 카드에서'}
        className="-mx-1 max-h-[300px] overflow-y-auto"
      >
        {!query ? (
          saved.length > 0 ? (
            saved.map(option => (
              <Row key={option.id} option={option} onPick={onPick} />
            ))
          ) : (
            <p className="text-text-secondary py-4 text-center text-[13px]">
              함께 볼 종목이나 키워드를 검색해 보세요
            </p>
          )
        ) : (
          <>
            {search.isLoading && <Skeleton className="h-[58px]" />}
            {found.map(option => (
              <Row key={option.id} option={option} onPick={onPick} />
            ))}
            {requests.map(request => (
              <KeywordRow
                key={request.provider}
                request={request}
                shown={shown}
                onPick={onPick}
              />
            ))}
          </>
        )}
      </div>
      {(keywordsFull || stocksFull) && (
        <p className="text-text-secondary text-xs">
          {keywordsFull ? '키워드는' : '종목은'} 3개까지 한 차트에 놓을 수
          있어요
        </p>
      )}
      {query && left !== undefined && (
        <p className="text-text-secondary text-xs">
          오늘 새로 모을 수 있는 횟수가 {left}번 남았어요
        </p>
      )}
    </div>
  )
}

function Row({
  option,
  onPick,
}: {
  readonly option: Option
  readonly onPick: (target: Target) => void
}) {
  const id = useId()
  return (
    <OptionRow
      id={id}
      option={option}
      selected={false}
      onSelect={() =>
        onPick({
          key: option.id,
          label:
            option.type === 'stock'
              ? option.stock.name
              : option.request.keyword,
        })
      }
    />
  )
}

/** 친 말을 키워드로. 키와 수집 상태를 받아야 붙일 수 있는지 안다. */
function KeywordRow({
  request,
  shown,
  onPick,
}: {
  readonly request: KeywordRequest
  readonly shown: readonly string[]
  readonly onPick: (target: Target) => void
}) {
  const id = useId()
  const resolved = useInterestKey(request)
  const key = resolved.data?.series_key
  if (key && shown.includes(key)) return null
  const fresh = resolved.data?.state === 'NOT_COLLECTED'
  const blocked = fresh && request.provider === 'GOOGLE'
  return (
    <OptionRow
      id={id}
      option={{ type: 'keyword', id, request }}
      selected={false}
      disabled={!key || blocked}
      onSelect={() => key && onPick({ key, label: request.keyword })}
      trailing={
        fresh && (
          <span className="text-text-secondary shrink-0 text-xs">
            {blocked ? '해외는 저장한 것만' : '새로 모으기'}
          </span>
        )
      }
    />
  )
}

/** 두 보관함의 종목과 키워드. id가 시계열 키다. */
function useMyTargets(): Option[] {
  const stocks = useCards('STOCKS')
  const keywords = useCards('KEYWORDS')
  const options = new Map<string, Option>()
  for (const { keyword, stock } of [
    ...(stocks.data ?? []),
    ...(keywords.data ?? []),
  ]) {
    if (keyword)
      options.set(keyword.series_key, {
        type: 'keyword',
        id: keyword.series_key,
        seriesKey: keyword.series_key,
        request: { provider: keyword.provider, keyword: keyword.label },
      })
    if (stock)
      options.set(stock.series_key, {
        type: 'stock',
        id: stock.series_key,
        stock: { ...stock, product_type: 'STOCK' },
      })
  }
  return [...options.values()]
}
