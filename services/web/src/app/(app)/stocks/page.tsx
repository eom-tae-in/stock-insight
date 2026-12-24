import type { Metadata } from 'next'
import { CollectionPage } from '@/components/card/collection-page'

export const metadata: Metadata = { title: '내 종목' }

export default function StocksPage() {
  return <CollectionPage collection="STOCKS" />
}
