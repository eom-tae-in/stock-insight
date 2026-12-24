'use client'
import { useEffect } from 'react'
import { CircleAlert } from 'lucide-react'
import { Message } from '@/components/common/message'
import { Button } from '@/components/ui/button'

export default function ErrorPage({
  error,
  reset,
}: {
  readonly error: Error
  readonly reset: () => void
}) {
  useEffect(() => console.error(error), [error])
  return (
    <main className="flex min-h-[70dvh] items-center justify-center">
      <Message
        as="h1"
        icon={CircleAlert}
        tone="danger"
        title="잠시 문제가 생겼어요"
        description="저장한 카드는 그대로 있어요. 잠시 뒤 다시 시도해 주세요."
        action={<Button onClick={reset}>다시 시도</Button>}
      />
    </main>
  )
}
