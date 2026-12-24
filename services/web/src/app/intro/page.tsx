import Link from 'next/link'
import { Info, List, RefreshCw } from 'lucide-react'
import { RelationSentence } from '@/components/card/relation-sentence'
import { ExampleChart } from '@/components/intro/example-chart'
import { EXAMPLE_RELATION } from '@/components/intro/example-data'
import { PublicFrame } from '@/components/intro/public-frame'
import { Button } from '@/components/ui/button'
import { isSignedIn } from '@/server/oidc/http'

const POINTS = [
  {
    icon: RefreshCw,
    title: '저장해 두면 알아서 갱신해요',
    text: '매일 새 주가와 관심도를 받아 와요',
  },
  {
    icon: List,
    title: '근거를 함께 보여 드려요',
    text: '얼마나, 언제, 몇 번 같이 움직였는지 펼쳐 볼 수 있어요',
  },
  {
    icon: Info,
    title: '예측하지 않아요',
    text: '지난 기간의 기록만 보여 드려요',
  },
] as const

/** 로그인하지 않은 사람이 첫 화면(/)에서 보는 소개 */
export default async function IntroPage() {
  const signedIn = await isSignedIn()
  return (
    <PublicFrame signedIn={signedIn}>
      <h1 className="text-[32px] leading-[42px] font-semibold text-balance max-md:text-[28px]">
        사람들의 관심과 주가가 같이 움직였을까요?
      </h1>
      <p className="text-text-secondary mt-3 text-sm leading-[22px]">
        검색 관심도와 주가를 한 화면에 겹쳐 보고, 같이 움직였는지 한 문장으로
        알려 드려요. 무료예요.
      </p>
      <div className="mt-4 flex gap-2">
        <Button asChild className="max-md:h-11">
          <Link href={signedIn ? '/' : '/login'}>시작하기</Link>
        </Button>
        <Button variant="secondary" asChild className="max-md:h-11">
          <Link href="/example">예시 둘러보기</Link>
        </Button>
      </div>
      <section
        aria-labelledby="example"
        className="bg-card mt-8 rounded-lg border p-6 max-md:p-4"
      >
        <h2 id="example" className="text-xl leading-7 font-semibold">
          삼성전자와 반도체
        </h2>
        <RelationSentence relation={EXAMPLE_RELATION} className="mt-2" />
        <div className="mt-3">
          <ExampleChart />
        </div>
      </section>
      <ul className="mt-6 grid gap-4 md:grid-cols-3">
        {POINTS.map(({ icon: Icon, title, text }) => (
          <li key={title} className="bg-card rounded-lg border p-4">
            <Icon aria-hidden className="text-brand-text size-5" />
            <h2 className="mt-3 text-base leading-6 font-semibold">{title}</h2>
            <p className="text-text-secondary mt-2 text-[13px] leading-5">
              {text}
            </p>
          </li>
        ))}
      </ul>
    </PublicFrame>
  )
}
