import type { Metadata } from 'next'
import { ExampleTour } from '@/components/intro/example-tour'
import { PublicFrame } from '@/components/intro/public-frame'
import { isSignedIn } from '@/server/oidc/http'

export const metadata: Metadata = { title: '예시로 둘러보기' }

export default async function ExamplePage() {
  const signedIn = await isSignedIn()
  return (
    <PublicFrame signedIn={signedIn}>
      <ExampleTour signedIn={signedIn} />
    </PublicFrame>
  )
}
