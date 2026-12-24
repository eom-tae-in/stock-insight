'use client'
import { useState } from 'react'
import Link from 'next/link'
import { Brand } from '@/components/layout/brand'
import { Button } from '@/components/ui/button'

const TEXT = {
  confirm: {
    title: '주간 요약 메일을 받을까요?',
    description:
      '달라진 카드가 있는 주의 월요일 저녁에 요약을 보내 드려요. 언제든 끌 수 있어요.',
    button: '메일 받기',
    done: ['메일을 켰어요', '다음 월요일 저녁부터 보내요.'],
  },
  unsubscribe: {
    title: '메일을 그만 받을까요?',
    description: '주간 요약 메일을 끄고 메일 주소도 지워요. 카드는 그대로예요.',
    button: '그만 받기',
    done: ['메일을 껐어요', '더 보내지 않아요. 설정에서 다시 켤 수 있어요.'],
  },
} as const

/** 메일의 링크로 여는 화면. 메일 앱이 링크를 미리 열어 볼 수 있어 버튼을 눌러야 바뀐다. */
export function MailLink({
  action,
  token,
}: {
  readonly action: keyof typeof TEXT
  readonly token: string
}) {
  const text = TEXT[action]
  const [state, setState] = useState<
    'ASK' | 'BUSY' | 'DONE' | 'EXPIRED' | 'FAILED'
  >('ASK')

  async function press() {
    setState('BUSY')
    try {
      const response = await fetch(
        `/api/mail/${action}?token=${encodeURIComponent(token)}`,
        { method: 'POST' }
      )
      if (!response.ok) throw new Error(`메일 링크 ${response.status}`)
      const done =
        action === 'unsubscribe' ||
        ((await response.json()) as { confirmed: boolean }).confirmed
      setState(done ? 'DONE' : 'EXPIRED')
    } catch {
      setState('FAILED')
    }
  }

  const [title, description] =
    state === 'DONE'
      ? text.done
      : state === 'EXPIRED'
        ? [
            '링크가 더는 맞지 않아요',
            '24시간이 지났거나 주소를 바꿨어요. 설정에서 확인 메일을 다시 받아 주세요.',
          ]
        : [text.title, text.description]
  return (
    <main className="flex min-h-dvh flex-col items-center justify-center gap-6 px-5 py-10">
      <Brand />
      <section
        aria-live="polite"
        className="bg-card flex w-full max-w-[400px] flex-col gap-5 rounded-xl border p-8 text-center max-sm:p-6"
      >
        <div className="flex flex-col gap-1.5">
          <h1 className="text-xl leading-7 font-semibold">{title}</h1>
          <p className="text-text-secondary text-sm leading-[22px]">
            {description}
          </p>
        </div>
        {state === 'FAILED' && (
          <p role="alert" className="text-danger text-[13px] leading-5">
            처리하지 못했어요. 잠시 뒤 다시 눌러 주세요.
          </p>
        )}
        {state === 'DONE' || state === 'EXPIRED' ? (
          <Button asChild variant="secondary" className="h-11">
            <Link href="/">StockInsight로 가기</Link>
          </Button>
        ) : (
          <Button
            className="h-11"
            disabled={state === 'BUSY'}
            onClick={() => void press()}
          >
            {text.button}
          </Button>
        )}
      </section>
    </main>
  )
}
