'use client'
import { useState } from 'react'
import { Scissors } from 'lucide-react'
import { toast } from 'sonner'
import { LoadError } from '@/components/common/load-error'
import { Message } from '@/components/common/message'
import { SearchField } from '@/components/search/search-field'
import { useDebounced } from '@/components/search/use-debounced'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogTitle,
} from '@/components/ui/dialog'
import { Field, Input } from '@/components/ui/field'
import { Skeleton } from '@/components/ui/skeleton'
import { useDecideSplit, usePutSplit, useSplits } from '@/lib/api/admin'
import { useStockSearch } from '@/lib/api/queries'
import { longDate, marketName } from '@/lib/format'
import { today } from '@/lib/period'
import type { SplitRecord, Stock } from '@/lib/types'
import { ConfirmDialog } from './confirm-dialog'
import { Row, Rows, StateTag } from './rows'

const STATES = {
  REVIEW: { tone: 'warning', label: '확인 필요' },
  APPLIED: { tone: 'success', label: '반영됨' },
  CANCELLED: { tone: 'neutral', label: '취소됨' },
} as const

const SOURCES = { FSC: '금융위원회', YAHOO: 'Yahoo', ADMIN: '직접 등록' }

const ratio = ({ from, to }: SplitRecord) =>
  `${from.toLocaleString()}주 → ${to.toLocaleString()}주`

export function SplitsPage() {
  const [text, setText] = useState('')
  const splits = useSplits(useDebounced(text.trim(), 250))
  const decide = useDecideSplit()
  const [adding, setAdding] = useState(false)
  const [cancelling, setCancelling] = useState<SplitRecord | null>(null)

  const change = (split: SplitRecord, state: 'APPLIED' | 'CANCELLED') =>
    decide.mutate(
      { id: split.split_id, state },
      {
        onSuccess: () => {
          setCancelling(null)
          toast.success(`${split.name}의 가격을 다시 만들었어요`)
        },
        onError: () => toast.error('바꾸지 못했어요. 다시 시도해 주세요.'),
      }
    )

  return (
    <>
      <div className="flex items-center justify-between gap-3">
        <SearchField
          aria-label="분할 기록 찾기"
          placeholder="종목 이름이나 코드"
          value={text}
          onChange={event => setText(event.target.value)}
          className="max-w-[360px] min-w-0 flex-1"
        />
        <Button onClick={() => setAdding(true)}>직접 등록</Button>
      </div>
      {splits.error ? (
        <LoadError
          error={splits.error}
          title="분할 기록을 불러오지 못했어요"
          description="잠시 뒤 다시 시도해 주세요"
          onRetry={splits.refetch}
        />
      ) : !splits.data ? (
        <Skeleton className="h-40" />
      ) : splits.data.length === 0 ? (
        <Message icon={Scissors} title="분할 기록이 없어요" />
      ) : (
        <>
          <Rows
            label="분할 기록"
            columns={['종목', '날짜', '바뀐 수', '출처', '상태']}
          >
            {splits.data.map(split => (
              <Row
                key={split.split_id}
                name={split.name}
                cells={[
                  { label: '날짜', value: longDate(split.date) },
                  { label: '바뀐 수', value: ratio(split) },
                  { label: '출처', value: SOURCES[split.source] },
                  {
                    label: '상태',
                    value: (
                      <StateTag tone={STATES[split.state].tone}>
                        {STATES[split.state].label}
                      </StateTag>
                    ),
                  },
                ]}
                action={
                  <>
                    {split.state !== 'APPLIED' && (
                      <Button
                        variant="secondary"
                        size="sm"
                        aria-label={`${split.name} ${longDate(split.date)} 분할이 맞아요`}
                        disabled={decide.isPending}
                        onClick={() => change(split, 'APPLIED')}
                      >
                        맞아요
                      </Button>
                    )}
                    {split.state !== 'CANCELLED' && (
                      <Button
                        variant="danger"
                        size="sm"
                        aria-label={`${split.name} ${longDate(split.date)} 분할 취소`}
                        disabled={decide.isPending}
                        onClick={() => setCancelling(split)}
                      >
                        취소
                      </Button>
                    )}
                  </>
                }
              />
            ))}
          </Rows>
          {splits.data.length === 200 && (
            <p className="text-text-tertiary text-xs">
              200건만 보여요. 더 찾으려면 검색해 주세요.
            </p>
          )}
        </>
      )}
      {adding && <SplitForm onClose={() => setAdding(false)} />}
      {cancelling && (
        <ConfirmDialog
          title={`${cancelling.name}의 분할을 취소할까요?`}
          description="가격에서 이 분할을 빼고 관계도 다시 계산해요. 나중에 다시 반영할 수 있어요."
          confirm="분할 취소"
          busy={decide.isPending}
          onConfirm={() => change(cancelling, 'CANCELLED')}
          onClose={() => setCancelling(null)}
        />
      )}
    </>
  )
}

function SplitForm({ onClose }: { readonly onClose: () => void }) {
  const put = usePutSplit()
  const [stock, setStock] = useState<Stock | null>(null)
  const [date, setDate] = useState('')
  const [to, setTo] = useState('')
  const shares = Number(to)
  const ready =
    stock !== null &&
    date !== '' &&
    date <= today() &&
    to.trim() !== '' &&
    shares > 0 &&
    shares <= 100_000 &&
    shares !== 1
  return (
    <Dialog open onOpenChange={open => !open && !put.isPending && onClose()}>
      <DialogContent className="bg-card max-h-[calc(100dvh-2rem)] overflow-y-auto sm:max-w-[480px]">
        <DialogTitle className="leading-7">분할 직접 등록</DialogTitle>
        <DialogDescription className="leading-[22px]">
          같은 날의 기록이 있으면 이 값으로 바뀌어요
        </DialogDescription>
        <form
          className="flex flex-col gap-4"
          onSubmit={event => {
            event.preventDefault()
            if (!ready) return
            put.mutate(
              { series_key: stock.series_key, date, from: 1, to: shares },
              {
                onSuccess: () => {
                  onClose()
                  toast.success(`${stock.name}의 가격을 다시 만들었어요`)
                },
                onError: () =>
                  toast.error('등록하지 못했어요. 다시 시도해 주세요.'),
              }
            )
          }}
        >
          <StockChoice stock={stock} onChange={setStock} />
          <div className="flex gap-3 max-sm:flex-col">
            <Field label="날짜" hint="바뀐 가격으로 거래한 첫날">
              <Input
                type="date"
                value={date}
                max={today()}
                onChange={event => setDate(event.target.value)}
              />
            </Field>
            <Field label="1주가 몇 주로" hint="합쳐졌다면 0.5처럼 적어요">
              <Input
                inputMode="decimal"
                value={to}
                onChange={event => setTo(event.target.value)}
              />
            </Field>
          </div>
          <DialogFooter>
            <DialogClose asChild>
              <Button variant="secondary" disabled={put.isPending}>
                취소
              </Button>
            </DialogClose>
            <Button type="submit" disabled={!ready || put.isPending}>
              등록
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}

function StockChoice({
  stock,
  onChange,
}: {
  readonly stock: Stock | null
  readonly onChange: (stock: Stock | null) => void
}) {
  const [text, setText] = useState('')
  const found = useStockSearch(useDebounced(text.trim(), 250), 5)
  if (stock)
    return (
      <div className="flex items-center justify-between gap-3 text-sm">
        <span className="min-w-0 break-words">
          <span className="font-semibold">{stock.name}</span>{' '}
          <span className="text-text-tertiary">
            {stock.ticker} · {marketName(stock.market)}
          </span>
        </span>
        <Button
          type="button"
          variant="secondary"
          size="sm"
          onClick={() => onChange(null)}
        >
          바꾸기
        </Button>
      </div>
    )
  return (
    <div className="flex flex-col gap-1.5">
      <Field label="종목">
        <Input
          value={text}
          placeholder="이름이나 코드"
          autoComplete="off"
          onChange={event => setText(event.target.value)}
        />
      </Field>
      {text.trim() && found.data && (
        <ul className="divide-border-subtle divide-y rounded-md border">
          {found.data.map(item => (
            <li key={item.series_key}>
              <button
                type="button"
                className="hover:bg-surface-raised flex w-full items-center justify-between gap-3 px-3 py-2.5 text-left text-sm"
                onClick={() => onChange(item)}
              >
                {item.name}
                <span className="text-text-tertiary text-xs">
                  {item.ticker}
                </span>
              </button>
            </li>
          ))}
          {found.data.length === 0 && (
            <li className="text-text-secondary px-3 py-2.5 text-sm">
              찾는 종목이 없어요
            </li>
          )}
        </ul>
      )}
    </div>
  )
}
