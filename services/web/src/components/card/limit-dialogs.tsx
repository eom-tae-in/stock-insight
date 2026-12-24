'use client'
import Link from 'next/link'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogTitle,
} from '@/components/ui/dialog'
import { useUsage } from '@/lib/api/queries'
import { seriesKind } from '@/lib/series'
import type { DailyQuota, Usage } from '@/lib/types'

const LIMITS = {
  KR: { field: 'kr_stocks', name: '국내 종목', unit: '종목', pair: 'US' },
  US: { field: 'us_stocks', name: '미국 종목', unit: '종목', pair: 'KR' },
  naver: {
    field: 'naver_keywords',
    name: '네이버 키워드',
    unit: '키워드',
    pair: 'google',
  },
  google: {
    field: 'google_keywords',
    name: 'Google 키워드',
    unit: '키워드',
    pair: 'naver',
  },
} as const satisfies Record<
  string,
  { field: keyof Usage['saved']; name: string; unit: string; pair: string }
>
type LimitKind = keyof typeof LIMITS

const isLimitKind = (kind: string): kind is LimitKind => kind in LIMITS

/** 저장하려던 시계열 가운데 한도가 찬 종류. 둘 다 새것이면 먼저 찬 쪽을 알린다. */
export function fullKind(
  keys: readonly string[],
  usage: Usage | undefined
): LimitKind {
  const kinds = keys.map(seriesKind).filter(isLimitKind)
  return (
    kinds.find(kind => {
      const saved = usage?.saved[LIMITS[kind].field]
      return saved && saved.used >= saved.limit
    }) ??
    kinds[0] ??
    'KR'
  )
}

export function SaveLimitDialog({
  keys,
  onClose,
}: {
  readonly keys: readonly string[]
  readonly onClose: () => void
}) {
  const usage = useUsage()
  const limit = LIMITS[fullKind(keys, usage.data)]
  const other = LIMITS[limit.pair]
  const saved = usage.data?.saved[limit.field]
  const left = usage.data?.saved[other.field]
  const room = left ? left.limit - left.used : 0
  return (
    <Dialog open onOpenChange={open => !open && onClose()}>
      <DialogContent
        showCloseButton={false}
        className="bg-card sm:max-w-[400px]"
      >
        <DialogTitle className="leading-7">
          {limit.name} {saved ? `${saved.limit}개를 모두` : '저장 한도를 다'}{' '}
          채웠어요
        </DialogTitle>
        <DialogDescription className="leading-[22px]">
          쓰지 않는 {limit.unit}
          {limit.unit === '종목' ? '을' : '를'} 지우면 새로 저장할 수 있어요.
          {room > 0 &&
            ` ${other.name}${other.unit === '종목' ? '은' : '는'} ${room}개 더 저장할 수 있어요.`}
        </DialogDescription>
        <DialogFooter>
          <DialogClose asChild>
            <Button variant="secondary">닫기</Button>
          </DialogClose>
          <Button asChild>
            <Link
              href={limit.unit === '종목' ? '/stocks' : '/keywords'}
              onClick={onClose}
            >
              {limit.unit} 정리하기
            </Link>
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

export function DailyLimitDialog({
  quota,
  onClose,
}: {
  readonly quota?: DailyQuota
  readonly onClose: () => void
}) {
  return (
    <Dialog open onOpenChange={open => !open && onClose()}>
      <DialogContent
        showCloseButton={false}
        className="bg-card sm:max-w-[400px]"
      >
        <DialogTitle className="leading-7">
          오늘 새로 모을 수 있는 {quota ? `${quota.limit}번을` : '횟수를'} 다
          썼어요
        </DialogTitle>
        <DialogDescription className="leading-[22px]">
          이미 모은 종목과 키워드는 계속 볼 수 있어요. 내일 0시부터 다시 모을 수
          있어요.
        </DialogDescription>
        <DialogFooter>
          <DialogClose asChild>
            <Button variant="secondary">닫기</Button>
          </DialogClose>
          <Button asChild>
            <Link href="/stocks" onClick={onClose}>
              내 카드 보기
            </Link>
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
