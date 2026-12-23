import { render, screen } from '@testing-library/react'
import { it, expect, vi } from 'vitest'
import { OidcLogin } from './oidc-login'
vi.mock('@/components/shared/theme-toggle', () => ({ ThemeToggle: () => null }))
it('retains the OIDC login target and error while exposing public guide links', () => {
  render(<OidcLogin nextPath="/trends-jobs" error="auth_error" />)
  expect(screen.getByRole('alert')).toHaveTextContent(
    '로그인을 완료하지 못했어요'
  )
  for (const [name, provider] of [
    ['Google로 로그인', 'google'],
    ['카카오로 로그인', 'kakao'],
    ['네이버로 로그인', 'naver'],
  ] as const)
    expect(screen.getByRole('link', { name })).toHaveAttribute(
      'href',
      `/api/auth/oidc/login?provider=${provider}&next=%2Ftrends-jobs`
    )
  expect(
    screen.getByRole('link', { name: /사용법을 알아봐요/ })
  ).toHaveAttribute('href', '/guide')
  expect(
    screen.getByRole('link', { name: /새로워질 모습을 살펴봐요/ })
  ).toHaveAttribute('href', '/renewal')
})
