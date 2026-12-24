'use client'
import { CircleAlert, Clock, WifiOff } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { ApiError } from '@/lib/api/client'
import { Message } from './message'

export function LoadError({
  error,
  title,
  description,
  onRetry,
}: {
  readonly error: unknown
  readonly title: string
  readonly description: string
  readonly onRetry: () => void
}) {
  const retry = (
    <Button variant="secondary" onClick={onRetry}>
      다시 시도
    </Button>
  )
  if (error instanceof ApiError && error.code === 'NETWORK')
    return (
      <Message
        icon={WifiOff}
        tone="warning"
        title="인터넷 연결이 끊겼어요"
        description="연결되면 다시 불러와 주세요"
        action={retry}
      />
    )
  if (error instanceof ApiError && error.code === 'RATE_LIMITED')
    return (
      <Message
        icon={Clock}
        tone="warning"
        title="잠시 쉬었다가 다시 해 주세요"
        description="짧은 시간에 요청이 많았어요. 1분 뒤에 다시 볼 수 있어요."
        action={retry}
      />
    )
  return (
    <Message
      icon={CircleAlert}
      tone="danger"
      title={title}
      description={description}
      action={retry}
    />
  )
}
