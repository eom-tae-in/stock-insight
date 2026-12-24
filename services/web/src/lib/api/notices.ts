'use client'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import type { Notice, NoticeDraft } from '@/lib/types'
import { api } from './client'

const FIVE_MINUTES = 5 * 60_000

export function useNotices() {
  return useQuery({
    queryKey: ['notices'],
    queryFn: async ({ signal }) =>
      (await api<{ items: Notice[] }>('/notices', { signal })).items,
    staleTime: FIVE_MINUTES,
  })
}

const BANNER = ['notice-banner'] as const

/** 지금 띄울 배너. 없으면 null이다. */
export function useNoticeBanner() {
  return useQuery({
    queryKey: BANNER,
    queryFn: async ({ signal }) =>
      (await api<{ notice?: Notice }>('/notices/banner', { signal })).notice ??
      null,
    staleTime: FIVE_MINUTES,
    refetchInterval: FIVE_MINUTES,
  })
}

/** 닫으면 바로 사라진다. 저장하지 못했으면 다음에 다시 뜬다. */
export function useDismissNotice() {
  const client = useQueryClient()
  return useMutation({
    mutationFn: (id: string) =>
      api<void>(`/notices/${id}/dismissal`, { method: 'PUT' }),
    onMutate: async () => {
      await client.cancelQueries({ queryKey: BANNER })
      client.setQueryData(BANNER, null)
    },
  })
}

function useNoticeMutation<Input>(mutationFn: (input: Input) => Promise<void>) {
  const client = useQueryClient()
  return useMutation({
    mutationFn,
    onSuccess: () =>
      Promise.all([
        client.invalidateQueries({ queryKey: ['notices'] }),
        client.invalidateQueries({ queryKey: BANNER }),
      ]),
  })
}

/** id가 없으면 새로 쓴다. */
export const useSaveNotice = () =>
  useNoticeMutation(
    async ({ id, draft }: { id: string | undefined; draft: NoticeDraft }) => {
      await (id
        ? api(`/admin/notices/${id}`, { method: 'PUT', body: draft })
        : api('/admin/notices', { method: 'POST', body: draft }))
    }
  )

export const useDeleteNotice = () =>
  useNoticeMutation((id: string) =>
    api<void>(`/admin/notices/${id}`, { method: 'DELETE' })
  )
