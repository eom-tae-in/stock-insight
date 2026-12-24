import { Suspense } from 'react'
import { DiscoveryPage } from '@/components/discovery/discovery-page'
import { Skeleton } from '@/components/ui/skeleton'

export default function Page() {
  return (
    <Suspense fallback={<Skeleton className="h-[480px] rounded-lg" />}>
      <DiscoveryPage collection="KEYWORDS" />
    </Suspense>
  )
}
