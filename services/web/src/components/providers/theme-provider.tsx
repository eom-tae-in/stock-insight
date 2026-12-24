'use client'
import type { ReactNode } from 'react'
import { ThemeProvider as NextThemesProvider } from 'next-themes'

export function ThemeProvider({
  nonce,
  children,
}: {
  /** 화면 모드를 먼저 정하는 스크립트에 붙인다. 없으면 브라우저가 실행하지 않는다. */
  readonly nonce: string | undefined
  readonly children: ReactNode
}) {
  return (
    <NextThemesProvider
      attribute="class"
      defaultTheme="system"
      enableSystem
      disableTransitionOnChange
      nonce={nonce}
    >
      {children}
    </NextThemesProvider>
  )
}
