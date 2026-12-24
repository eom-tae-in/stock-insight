import type { NextConfig } from 'next'

const nextConfig: NextConfig = {
  turbopack: {
    root: process.cwd(),
  },
  devIndicators: false,
  poweredByHeader: false,
  compress: true,
  // 제목과 manifest를 늘 head에 넣는다. 나중에 body로 보내면 Chrome이 설치할 수 있는 앱으로 보지 않는다.
  htmlLimitedBots: /.*/,
  // 쓰지 않는 이미지 변환 주소(/_next/image)를 닫는다.
  images: { unoptimized: true },
  experimental: {
    // 로그인하지 않은 요청의 본문도 middleware가 먼저 메모리에 담는다. 우리 한도(64KB)보다 조금 크게 둔다.
    middlewareClientMaxBodySize: '192kb',
    optimizePackageImports: ['lucide-react'],
  },
  async headers() {
    return [
      {
        source: '/(.*)',
        headers: [
          {
            key: 'X-Frame-Options',
            value: 'DENY',
          },
          {
            key: 'X-Content-Type-Options',
            value: 'nosniff',
          },
          {
            key: 'Referrer-Policy',
            value: 'origin-when-cross-origin',
          },
          {
            key: 'Strict-Transport-Security',
            value: 'max-age=31536000',
          },
        ],
      },
    ]
  },
}

export default nextConfig
