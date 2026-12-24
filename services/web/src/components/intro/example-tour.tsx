'use client'
import { useState } from 'react'
import Link from 'next/link'
import { RelationSentence } from '@/components/card/relation-sentence'
import { Button } from '@/components/ui/button'
import { ExampleChart } from './example-chart'
import { EXAMPLE_RELATION } from './example-data'

const STEPS = [
  {
    title: '둘을 겹쳐 봐요',
    text: (
      <>
        보라색은 검색 관심도, <span className="dark:hidden">검은색</span>
        <span className="hidden dark:inline">흰색</span>은 주가예요
      </>
    ),
    layout: 'overlay',
    count: 2,
  },
  {
    title: '같이 움직였는지 한 문장으로 봐요',
    text: '시장 전체가 오른 영향은 빼고 계산해요',
    layout: 'split',
    count: 2,
  },
  {
    title: '세 개까지 더 붙여 봐요',
    text: '다른 키워드나 종목을 붙여 비교할 수 있어요',
    layout: 'overlay',
    count: 4,
  },
] as const

export function ExampleTour({ signedIn }: { readonly signedIn: boolean }) {
  const [index, setIndex] = useState(0)
  const step = STEPS[index]
  return (
    <>
      <div className="text-text-secondary flex justify-between text-[13px] leading-5">
        <p className="font-medium">예시로 둘러보기</p>
        <p>
          {index + 1} / {STEPS.length}
        </p>
      </div>
      <section className="bg-card mt-6 rounded-lg border p-6 max-md:p-4">
        <div aria-live="polite">
          <h1 className="text-xl leading-7 font-semibold">{step.title}</h1>
          <p className="text-text-secondary mt-1.5 text-sm leading-[22px]">
            {step.text}
          </p>
        </div>
        {step.layout === 'split' && (
          <RelationSentence relation={EXAMPLE_RELATION} className="mt-3" />
        )}
        <div className="mt-4">
          <ExampleChart layout={step.layout} count={step.count} />
        </div>
      </section>
      <div className="mt-6 flex justify-between">
        {index > 0 ? (
          <Button
            variant="secondary"
            onClick={() => setIndex(index - 1)}
            className="max-md:h-11"
          >
            이전
          </Button>
        ) : (
          <span />
        )}
        {index < STEPS.length - 1 ? (
          <Button onClick={() => setIndex(index + 1)} className="max-md:h-11">
            다음
          </Button>
        ) : (
          <Button asChild className="max-md:h-11">
            <Link href={signedIn ? '/' : '/login'}>시작하기</Link>
          </Button>
        )}
      </div>
    </>
  )
}
