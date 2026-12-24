import { notFound } from 'next/navigation'
import { KeywordPreview } from '@/components/preview/keyword-preview'
import { parseKeywordRequest } from '@/lib/keyword-request'

export default async function Page({
  searchParams,
}: {
  readonly searchParams: Promise<Record<string, string | string[] | undefined>>
}) {
  const request = parseKeywordRequest(await searchParams)
  if (!request) notFound()
  return <KeywordPreview request={request} />
}
