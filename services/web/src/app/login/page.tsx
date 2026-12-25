import type { Metadata } from 'next'
import { CircleAlert, CircleCheck } from 'lucide-react'
import { Brand } from '@/components/layout/brand'
import { LegalLinks } from '@/components/legal/legal-links'
import { cn } from '@/lib/utils'
import { safeOidcNext } from '@/server/oidc/config'

export const metadata: Metadata = { title: '로그인' }

const PROVIDERS = [
  {
    id: 'google',
    label: 'Google로 계속하기',
    style: 'bg-white text-[#1f1f1f] border border-[#747775]',
    mark: (
      // eslint-disable-next-line @next/next/no-img-element -- 크기가 정해진 작은 SVG다
      <img src="/auth/google.svg" alt="" width={18} height={18} />
    ),
  },
  {
    id: 'kakao',
    label: '카카오로 계속하기',
    style: 'bg-[#fee500] text-black/85',
    mark: (
      <svg viewBox="0 0 18 18" width={18} height={18} fill="currentColor">
        <path d="M9 1.5C4.58 1.5 1 4.27 1 7.69c0 2.2 1.48 4.13 3.72 5.23l-.95 3.46c-.08.3.27.55.53.37l4.15-2.74c.18.01.36.02.55.02 4.42 0 8-2.77 8-6.34C17 4.27 13.42 1.5 9 1.5Z" />
      </svg>
    ),
  },
  {
    id: 'naver',
    label: '네이버로 계속하기',
    style: 'bg-[#03c75a] text-white',
    mark: (
      <svg viewBox="0 0 18 18" width={16} height={16} fill="currentColor">
        <path d="M12.2 9.64 5.6 0H0v18h5.8V8.36L12.4 18H18V0h-5.8v9.64Z" />
      </svg>
    ),
  },
] as const

const ERRORS: Readonly<Record<string, readonly [string, string]>> = {
  cancelled: [
    '로그인을 취소했어요',
    '다시 시도하거나 다른 방법으로 로그인해 주세요.',
  ],
  suspended: ['이용이 정지된 계정이에요', '이유가 궁금하면 문의해 주세요.'],
  auth_error: [
    '로그인하지 못했어요',
    '잠시 뒤 다시 시도하거나 다른 방법으로 로그인해 주세요.',
  ],
}

export default async function LoginPage({
  searchParams,
}: {
  readonly searchParams: Promise<{
    next?: string
    error?: string
    notice?: string
  }>
}) {
  const { next, error, notice } = await searchParams
  const target = safeOidcNext(typeof next === 'string' ? next : null)
  const failure = error ? (ERRORS[error] ?? ERRORS.auth_error) : undefined
  const contact = process.env.WEB_CONTACT_EMAIL
  return (
    <main className="flex min-h-dvh flex-col items-center justify-center gap-6 px-5 py-10">
      <Brand />
      <section className="bg-card flex w-full max-w-[400px] flex-col gap-5 rounded-xl border p-8 max-sm:p-6">
        <div className="flex flex-col gap-1 text-center">
          <h1 className="text-2xl leading-8 font-semibold">로그인</h1>
          <p className="text-text-secondary text-sm">
            처음이어도 여기서 바로 시작할 수 있어요
          </p>
        </div>
        {failure && (
          <div
            role="alert"
            className="bg-danger-subtle text-danger flex gap-2 rounded-md p-3 text-[13px] leading-5"
          >
            <CircleAlert aria-hidden className="mt-0.5 size-4 shrink-0" />
            <div>
              <p className="font-semibold">{failure[0]}</p>
              <p>
                {failure[1]}
                {error === 'suspended' && contact && (
                  <>
                    {' '}
                    <a href={`mailto:${contact}`} className="underline">
                      {contact}
                    </a>
                  </>
                )}
              </p>
            </div>
          </div>
        )}
        {notice === 'withdrawn' && (
          <div
            role="status"
            className="bg-surface-raised flex gap-2 rounded-md p-3 text-[13px] leading-5"
          >
            <CircleCheck aria-hidden className="mt-0.5 size-4 shrink-0" />
            <div>
              <p className="font-semibold">탈퇴했어요</p>
              <p>계정과 카드, 설정을 지웠어요. 그동안 고마웠어요.</p>
            </div>
          </div>
        )}
        <div className="flex flex-col gap-2.5">
          {PROVIDERS.map(({ id, label, style, mark }) => (
            // 로그인 시작은 쿠키를 만드는 API라 미리 불러오면 안 된다.
            <a
              key={id}
              href={`/api/auth/oidc/login?${new URLSearchParams({ provider: id, next: target })}`}
              className={cn(
                'relative flex h-12 items-center justify-center rounded-md text-[15px] font-medium transition hover:brightness-95',
                style
              )}
            >
              <span aria-hidden className="absolute left-4">
                {mark}
              </span>
              {label}
            </a>
          ))}
        </div>
        <p className="text-text-tertiary text-center text-xs leading-4">
          이메일이 같아도 로그인 방법이 다르면 다른 계정이에요
        </p>
      </section>
      <LegalLinks />
    </main>
  )
}
