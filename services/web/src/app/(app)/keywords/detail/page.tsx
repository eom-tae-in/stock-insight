import { Suspense } from 'react'
import { DetailPage } from '@/components/detail/detail-page'
import { Skeleton } from '@/components/ui/skeleton'

export default function Page() {
  return (
    <Suspense fallback={<Skeleton className="h-[480px] rounded-lg" />}>
      <DetailPage collection="KEYWORDS" />
    </Suspense>
  )
}
