'use client'
import { useState, type ReactNode } from 'react'
import {
  MutationCache,
  QueryCache,
  QueryClient,
  QueryClientProvider,
} from '@tanstack/react-query'
import { ApiError } from '@/lib/api/client'
import { SessionExpired } from '@/components/common/session-expired'

const RETRIES = 2

export function QueryProvider({ children }: { readonly children: ReactNode }) {
  const [expired, setExpired] = useState(false)
  const [client] = useState(() => {
    const onError = (error: unknown) => {
      if (error instanceof ApiError && error.status === 401) setExpired(true)
    }
    return new QueryClient({
      queryCache: new QueryCache({ onError }),
      mutationCache: new MutationCache({ onError }),
      defaultOptions: {
        queries: {
          refetchOnWindowFocus: false,
          // 4xx는 다시 보내도 같은 답이다. 서버와 연결 문제만 다시 시도한다.
          retry: (count, error) =>
            count < RETRIES &&
            !(
              error instanceof ApiError &&
              error.status >= 400 &&
              error.status < 500
            ),
        },
      },
    })
  })
  return (
    <QueryClientProvider client={client}>
      {expired ? <SessionExpired /> : children}
    </QueryClientProvider>
  )
}
