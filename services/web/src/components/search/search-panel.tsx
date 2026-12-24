'use client'
import { useId, useState } from 'react'
import { useRouter } from 'next/navigation'
import { useCards, useStockSearch } from '@/lib/api/queries'
import type { Card } from '@/lib/types'
import { LoadError } from '@/components/common/load-error'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import {
  keywordOptions,
  NO_STOCK,
  OptionRow,
  optionHref,
  stockOption,
  type Option,
} from './options'
import { Kbd, SearchField } from './search-field'
import { useDebounced } from './use-debounced'

/** 처음에 보여 줄 종목의 수. 키워드가 화면 밖으로 밀리지 않게 한다. */
const FIRST_STOCKS = 4

const sameWord = (a: string, b: string) =>
  a.normalize('NFKC').trim().toLowerCase() ===
  b.normalize('NFKC').trim().toLowerCase()

function isSaved(option: Option, cards: readonly Card[]): boolean {
  return cards.some(card =>
    option.type === 'stock'
      ? card.collection === 'STOCKS' &&
        card.stock?.series_key === option.stock.series_key
      : card.collection === 'KEYWORDS' &&
        card.keyword?.provider === option.request.provider &&
        sameWord(card.keyword.label, option.request.keyword)
  )
}

/** 종목과 키워드를 한 칸에서 찾는다. 위아래 화살표와 Enter로도 고를 수 있다. */
export function SearchPanel({
  onDone,
  shortcut = false,
}: {
  readonly onDone?: () => void
  readonly shortcut?: boolean
}) {
  const router = useRouter()
  const listId = useId()
  const [text, setText] = useState('')
  const [active, setActive] = useState(0)
  const [all, setAll] = useState(false)
  const query = useDebounced(text.trim())
  const search = useStockSearch(query)
  const stocks = useCards('STOCKS')
  const keywords = useCards('KEYWORDS')
  const saved = [...(stocks.data ?? []), ...(keywords.data ?? [])]

  const matched = (search.data ?? []).map(stockOption)
  // 하나만 더 있으면 단추 대신 그 종목을 보여 준다.
  const folded = !all && matched.length > FIRST_STOCKS + 1
  const found = folded ? matched.slice(0, FIRST_STOCKS) : matched
  const words = query ? keywordOptions(query) : []
  const options = search.isSuccess ? [...found, ...words] : []

  const choose = (option: Option | undefined) => {
    if (!option) return
    router.push(optionHref(option))
    onDone?.()
  }
  const row = (option: Option, index: number) => (
    <OptionRow
      key={option.id}
      id={`${listId}-${index}`}
      option={option}
      selected={index === active}
      onHover={() => setActive(index)}
      onSelect={() => choose(option)}
      trailing={
        isSaved(option, saved) && (
          <span className="text-text-secondary text-xs">저장됨</span>
        )
      }
    />
  )

  return (
    <div className="flex min-h-0 flex-col gap-2">
      <SearchField
        autoFocus
        role="combobox"
        aria-expanded={options.length > 0}
        aria-controls={listId}
        aria-activedescendant={
          options.length > 0 ? `${listId}-${active}` : undefined
        }
        aria-label="종목이나 키워드 검색"
        placeholder="종목이나 키워드 검색"
        value={text}
        onChange={event => {
          setText(event.target.value)
          setActive(0)
          setAll(false)
        }}
        onKeyDown={event => {
          // 한글을 조합하는 동안의 Enter는 글자를 끝내는 것이지 고르는 것이 아니다.
          if (event.nativeEvent.isComposing || options.length === 0) return
          if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
            event.preventDefault()
            const step = event.key === 'ArrowDown' ? 1 : -1
            const next = (active + step + options.length) % options.length
            setActive(next)
            document
              .getElementById(`${listId}-${next}`)
              ?.scrollIntoView({ block: 'nearest' })
          } else if (event.key === 'Enter' && query === text.trim())
            choose(options[active])
        }}
        trailing={shortcut && <Kbd>⌘K</Kbd>}
      />
      {!query ? (
        <p className="text-text-secondary px-3 py-6 text-center text-sm">
          종목 이름이나 코드, 궁금한 키워드를 입력해 보세요
        </p>
      ) : search.isError ? (
        <LoadError
          error={search.error}
          title="검색 결과를 불러오지 못했어요"
          description="인터넷 연결을 확인하고 다시 시도해 주세요"
          onRetry={() => void search.refetch()}
        />
      ) : search.isPending ? (
        <div className="flex flex-col gap-2 p-3" aria-label="찾는 중">
          <Skeleton className="h-10" />
          <Skeleton className="h-10" />
          <Skeleton className="h-10" />
        </div>
      ) : (
        <div
          id={listId}
          role="listbox"
          aria-label="검색 결과"
          className="min-h-0 overflow-y-auto"
        >
          <Heading>종목</Heading>
          {found.length > 0 ? (
            found.map(row)
          ) : (
            <p className="text-text-secondary px-3 pb-3 text-sm">{NO_STOCK}</p>
          )}
          {folded && (
            <Button
              variant="ghost"
              size="sm"
              onClick={() => setAll(true)}
              className="text-text-secondary ml-1 max-md:h-10"
            >
              종목 {matched.length - FIRST_STOCKS}개 더 보기
            </Button>
          )}
          <Heading>
            {found.length > 0 ? '키워드' : '키워드로 볼 수 있어요'}
          </Heading>
          {words.map((option, index) => row(option, found.length + index))}
        </div>
      )}
    </div>
  )
}

function Heading({ children }: { readonly children: string }) {
  return (
    <p
      role="presentation"
      className="text-text-secondary px-3 pt-2 pb-1 text-xs font-medium"
    >
      {children}
    </p>
  )
}
