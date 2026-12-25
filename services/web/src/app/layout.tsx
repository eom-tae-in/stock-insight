import type { Metadata, Viewport } from 'next'
import { headers } from 'next/headers'
import 'pretendard/dist/web/variable/pretendardvariable-dynamic-subset.css'
import './globals.css'
import { AppShortcut } from '@/components/providers/app-shortcut'
import { ThemeProvider } from '@/components/providers/theme-provider'
import { Toaster } from '@/components/ui/sonner'

export const metadata: Metadata = {
  title: { default: 'StockInsight', template: '%s | StockInsight' },
  description: '검색 관심도와 주가가 같이 움직였는지 비교해요',
  // iPhone의 홈 화면에서 앱처럼 연다.
  appleWebApp: { capable: true, title: 'StockInsight' },
}

export const viewport: Viewport = {
  themeColor: [
    { media: '(prefers-color-scheme: light)', color: '#f3f4f6' },
    { media: '(prefers-color-scheme: dark)', color: '#0b0d12' },
  ],
}

export default async function RootLayout({
  children,
}: Readonly<{ children: React.ReactNode }>) {
  const nonce = (await headers()).get('x-nonce') ?? undefined
  return (
    <html lang="ko" suppressHydrationWarning>
      <body className="antialiased">
        <AppShortcut />
        <ThemeProvider nonce={nonce}>
          {children}
          <Toaster
            position="bottom-center"
            // 휴대폰에서는 아래쪽 메뉴와 저장 단추를 가리지 않게 올린다.
            mobileOffset={{
              bottom: 'calc(140px + env(safe-area-inset-bottom))',
            }}
          />
        </ThemeProvider>
      </body>
    </html>
  )
}
