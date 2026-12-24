import type { MetadataRoute } from 'next'

/** 휴대폰 홈 화면에 더했을 때의 이름, 아이콘, 여는 방식 */
export default function manifest(): MetadataRoute.Manifest {
  return {
    id: '/',
    name: 'StockInsight',
    short_name: 'StockInsight',
    description: '검색 관심도와 주가가 같이 움직였는지 비교해요',
    lang: 'ko',
    start_url: '/',
    scope: '/',
    display: 'standalone',
    background_color: '#f3f4f6',
    theme_color: '#f3f4f6',
    icons: [
      { src: '/icon-192.png', sizes: '192x192', type: 'image/png' },
      { src: '/icon-512.png', sizes: '512x512', type: 'image/png' },
      {
        src: '/icon-maskable-512.png',
        sizes: '512x512',
        type: 'image/png',
        purpose: 'maskable',
      },
    ],
  }
}
