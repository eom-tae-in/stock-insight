import { notFound } from 'next/navigation'
import { StockPreview } from '@/components/preview/stock-preview'

export default async function Page({
  searchParams,
}: {
  readonly searchParams: Promise<{ key?: string; ticker?: string }>
}) {
  const { key, ticker } = await searchParams
  if (typeof key !== 'string' || typeof ticker !== 'string') notFound()
  return <StockPreview key={key} seriesKey={key} ticker={ticker} />
}
