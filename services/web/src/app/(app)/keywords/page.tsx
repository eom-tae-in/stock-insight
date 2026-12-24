import type { Metadata } from 'next'
import { CollectionPage } from '@/components/card/collection-page'

export const metadata: Metadata = { title: '내 키워드' }

export default function KeywordsPage() {
  return <CollectionPage collection="KEYWORDS" />
}
