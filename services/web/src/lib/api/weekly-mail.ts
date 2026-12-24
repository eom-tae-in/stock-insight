'use client'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import type { WeeklyMail } from '@/lib/types'
import { api } from './client'

const KEY = ['weekly-mail'] as const

/** 켜지 않았으면 null이다. 다른 기기에서 확인할 수 있어 화면으로 돌아올 때마다 다시 본다. */
export function useWeeklyMail() {
  return useQuery({
    queryKey: KEY,
    queryFn: async ({ signal }) =>
      (await api<{ weekly_mail?: WeeklyMail }>('/weekly-mail', { signal }))
        .weekly_mail ?? null,
    refetchOnWindowFocus: 'always',
  })
}

/** 주소로 확인 메일을 보낸다. */
export function useTurnOnWeeklyMail() {
  const client = useQueryClient()
  return useMutation({
    mutationFn: (address: string) =>
      api<WeeklyMail>('/weekly-mail', { method: 'PUT', body: { address } }),
    onSuccess: mail => client.setQueryData(KEY, mail),
  })
}

export function useTurnOffWeeklyMail() {
  const client = useQueryClient()
  return useMutation({
    mutationFn: () => api<void>('/weekly-mail', { method: 'DELETE' }),
    onSuccess: () => client.setQueryData(KEY, null),
  })
}
