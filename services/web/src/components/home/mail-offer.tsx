'use client'
import { useSyncExternalStore } from 'react'
import Link from 'next/link'
import { Mail, X } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { useWeeklyMail } from '@/lib/api/weekly-mail'

const CLOSED = 'weekly-mail-offer-closed'
const CHANGED = 'weekly-mail-offer'

function subscribe(onChange: () => void) {
  window.addEventListener(CHANGED, onChange)
  return () => window.removeEventListener(CHANGED, onChange)
}

function close() {
  localStorage.setItem(CLOSED, '1')
  window.dispatchEvent(new Event(CHANGED))
}

/** 카드를 저장한 뒤 주간 요약 메일을 켜라고 권한다. 켰거나 닫았으면 보이지 않는다. */
export function MailOffer() {
  const { data: mail } = useWeeklyMail()
  const closed = useSyncExternalStore(
    subscribe,
    () => localStorage.getItem(CLOSED) !== null,
    () => true
  )
  if (closed || mail !== null) return null
  return (
    <aside
      aria-label="주간 요약 메일"
      className="bg-card mt-4 flex items-center gap-3 rounded-lg border py-2 pr-2 pl-4"
    >
      <Mail aria-hidden className="text-text-secondary size-4 shrink-0" />
      <p className="flex-1 text-[13px] leading-5">
        달라진 카드를 월요일 저녁에 메일로 알려 드릴까요?
      </p>
      <Button asChild variant="secondary" className="max-md:h-11">
        <Link href="/settings">켜기</Link>
      </Button>
      <Button
        variant="ghost"
        size="icon"
        aria-label="메일 제안 닫기"
        className="max-md:size-11"
        onClick={close}
      >
        <X />
      </Button>
    </aside>
  )
}
