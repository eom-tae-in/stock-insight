'use client'

import { useEffect, useRef, useState, useTransition } from 'react'
import { useRouter } from 'next/navigation'
import ky from 'ky'
import { RefreshCw, Trash2 } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { StockDeleteDialog } from './stock-delete-dialog'

export function StockDetailActions({
  id,
  ticker,
}: {
  readonly id: string
  readonly ticker: string
}) {
  const router = useRouter()
  const request = useRef<AbortController | null>(null)
  const deleteButton = useRef<HTMLButtonElement | null>(null)
  const [operation, setOperation] = useState<'refresh' | 'delete' | null>(null)
  const [confirmOpen, setConfirmOpen] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [message, setMessage] = useState('')
  const [pending, startTransition] = useTransition()
  const busy = operation !== null || pending

  useEffect(() => () => request.current?.abort(), [])

  async function run(action: 'refresh' | 'delete') {
    if (request.current || busy) return
    const controller = new AbortController()
    request.current = controller
    setOperation(action)
    setError(null)
    setMessage('')
    const refreshing = action === 'refresh'
    try {
      const response = await ky(
        `/api/searches/${encodeURIComponent(id)}${refreshing ? '/refreshes' : ''}`,
        {
          method: refreshing ? 'POST' : 'DELETE',
          signal: controller.signal,
          retry: 0,
          timeout: 120000,
          throwHttpErrors: false,
        }
      )
      if (controller.signal.aborted) return
      if (!response.ok) {
        setError(
          response.status === 401
            ? '로그인이 필요해요. 다시 로그인해 주세요.'
            : response.status === 404
              ? '종목을 찾을 수 없어요. 관심 종목 목록을 확인해 주세요.'
              : refreshing
                ? '최신화하지 못했어요. 잠시 후 다시 시도해 주세요.'
                : '삭제하지 못했어요. 잠시 후 다시 시도해 주세요.'
        )
        return
      }
      if (refreshing) {
        setMessage('종목을 최신화했어요.')
        startTransition(() => router.refresh())
      } else {
        setConfirmOpen(false)
        startTransition(() => {
          router.push('/stock-analysis')
          router.refresh()
        })
      }
    } catch (cause) {
      if (controller.signal.aborted) return
      if (cause instanceof Error) {
        setError(
          '요청을 완료하지 못했어요. 연결 상태를 확인하고 다시 시도해 주세요.'
        )
      } else {
        throw cause
      }
    } finally {
      if (!controller.signal.aborted) {
        request.current = null
        setOperation(null)
      }
    }
  }

  return (
    <div className="w-full md:w-auto">
      <div className="flex flex-wrap gap-2">
        <Button
          variant="secondary"
          size="mobile"
          disabled={busy}
          onClick={() => void run('refresh')}
        >
          <RefreshCw aria-hidden />
          {operation === 'refresh' ? '최신화 중…' : '최신화'}
        </Button>
        <Button
          ref={deleteButton}
          variant="danger"
          size="mobile"
          disabled={busy}
          onClick={() => {
            setError(null)
            setConfirmOpen(true)
          }}
        >
          <Trash2 aria-hidden /> 삭제
        </Button>
      </div>
      {error && !confirmOpen && (
        <p role="alert" className="text-danger mt-2 max-w-xs text-xs leading-4">
          {error}
        </p>
      )}
      <p role="status" className="text-text-secondary mt-2 text-xs leading-4">
        {message}
      </p>
      <StockDeleteDialog
        open={confirmOpen}
        onOpenChange={setConfirmOpen}
        tickers={[ticker]}
        busy={busy}
        error={error}
        onCloseAutoFocus={event => {
          event.preventDefault()
          deleteButton.current?.focus()
        }}
        onConfirm={() => void run('delete')}
      />
    </div>
  )
}
