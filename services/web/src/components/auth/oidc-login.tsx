import { Button } from '@/components/ui/button'
import { LoginLayout } from './login-layout'

const PROVIDERS = [
  { id: 'google', name: 'Google' },
  { id: 'kakao', name: '카카오' },
  { id: 'naver', name: '네이버' },
] as const

const ERRORS: Readonly<Record<string, string>> = {
  auth_error: '로그인을 완료하지 못했어요. 다시 시도해주세요.',
  cancelled: '로그인을 취소했어요.',
}

export function OidcLogin({
  nextPath,
  error,
}: {
  readonly nextPath: string
  readonly error?: string
}) {
  const message = error ? ERRORS[error] : undefined
  return (
    <LoginLayout>
      <section aria-labelledby="login-title" className="space-y-6">
        <div className="space-y-3 text-center">
          <h1
            id="login-title"
            className="text-[32px] leading-[42px] font-bold tracking-tight"
          >
            로그인
          </h1>
          <p className="text-text-secondary text-sm leading-[22px]">
            로그인하고 저장한 종목과 키워드를 이어서 살펴봐요.
          </p>
        </div>
        {message && (
          <p role="alert" className="text-destructive text-sm">
            {message}
          </p>
        )}
        <div className="space-y-3">
          {/* 미리 불러오면 누르기 전에 로그인이 시작되므로 Link를 쓰지 않는다. */}
          {PROVIDERS.map(({ id, name }) => (
            <Button
              key={id}
              asChild
              size="lg"
              variant="outline"
              className="h-12 w-full text-base font-semibold"
            >
              <a
                href={`/api/auth/oidc/login?provider=${id}&next=${encodeURIComponent(nextPath)}`}
              >
                {name}로 로그인
              </a>
            </Button>
          ))}
        </div>
        <p className="text-muted-foreground text-sm">
          처음 오셨다면 동의를 받은 뒤 바로 가입돼요. 로그인 방법이 다르면 다른
          계정이 돼요.
        </p>
      </section>
    </LoginLayout>
  )
}
