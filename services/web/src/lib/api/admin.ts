'use client'
import {
  keepPreviousData,
  useMutation,
  useQuery,
  useQueryClient,
} from '@tanstack/react-query'
import type {
  AdminAccount,
  DiscoveryBudget,
  Failures,
  InterestStatuses,
  PriceStatuses,
  SplitDraft,
  SplitRecord,
} from '@/lib/types'
import { api, queryString } from './client'

/** 수집은 두 서비스가 나눠 맡는다. 주소의 앞부분만 다르다. */
export type Area = 'prices' | 'interest'

const HALF_MINUTE = 30_000

export function usePriceStatus() {
  return useQuery({
    queryKey: ['admin', 'status', 'prices'],
    queryFn: ({ signal }) =>
      api<PriceStatuses>('/admin/prices/status', { signal }),
    refetchInterval: HALF_MINUTE,
  })
}

export function useInterestStatus() {
  return useQuery({
    queryKey: ['admin', 'status', 'interest'],
    queryFn: ({ signal }) =>
      api<InterestStatuses>('/admin/interest/status', { signal }),
    refetchInterval: HALF_MINUTE,
  })
}

export function useDiscoveryBudget() {
  return useQuery({
    queryKey: ['admin', 'budget'],
    queryFn: ({ signal }) =>
      api<DiscoveryBudget>('/admin/discoveries/budget', { signal }),
  })
}

export type Failure = Failures['items'][number]

export function useFailures(area: Area) {
  return useQuery({
    queryKey: ['admin', 'failures', area],
    queryFn: async ({ signal }) =>
      (await api<Failures>(`/admin/${area}/failures`, { signal })).items,
    refetchInterval: HALF_MINUTE,
  })
}

export type Recollection = {
  readonly area: Area
  readonly source: string
  readonly series_keys?: readonly string[]
}

export function useRecollect() {
  const client = useQueryClient()
  return useMutation({
    mutationFn: (requests: readonly Recollection[]) =>
      Promise.all(
        requests.map(({ area, ...body }) =>
          api(`/admin/${area}/recollections`, { method: 'POST', body })
        )
      ),
    onSettled: () =>
      Promise.all([
        client.invalidateQueries({ queryKey: ['admin', 'status'] }),
        client.invalidateQueries({ queryKey: ['admin', 'failures'] }),
      ]),
  })
}

export function useAccounts(q: string) {
  return useQuery({
    queryKey: ['admin', 'accounts', q],
    queryFn: async ({ signal }) =>
      (
        await api<{ items: AdminAccount[] }>(
          `/admin/accounts${queryString({ q })}`,
          { signal }
        )
      ).items,
    placeholderData: keepPreviousData,
  })
}

/** 사용자마다 저장한 카드 수. 사용자 목록과 다른 서비스라 따로 받는다. */
export function useCardCounts(accounts: readonly AdminAccount[] | undefined) {
  const user_ids = (accounts ?? []).map(account => account.user_id)
  return useQuery({
    queryKey: ['admin', 'card-counts', user_ids],
    queryFn: async ({ signal }) => {
      const { items } = await api<{
        items: { user_id: string; cards: number }[]
      }>(`/admin/card-counts${queryString({ user_ids })}`, { signal })
      return new Map(items.map(({ user_id, cards }) => [user_id, cards]))
    },
    enabled: user_ids.length > 0,
    placeholderData: keepPreviousData,
  })
}

export function useSetSuspension() {
  const client = useQueryClient()
  return useMutation({
    mutationFn: ({ id, suspended }: { id: string; suspended: boolean }) =>
      api<void>(`/admin/accounts/${id}/suspension`, {
        method: suspended ? 'PUT' : 'DELETE',
      }),
    onSuccess: () =>
      client.invalidateQueries({ queryKey: ['admin', 'accounts'] }),
  })
}

export function useSplits(q: string) {
  return useQuery({
    queryKey: ['admin', 'splits', q],
    queryFn: async ({ signal }) =>
      (
        await api<{ items: SplitRecord[] }>(
          `/admin/prices/splits${queryString({ q })}`,
          { signal }
        )
      ).items,
    placeholderData: keepPreviousData,
  })
}

function useSplitMutation<Input>(
  mutationFn: (input: Input) => Promise<SplitRecord>
) {
  const client = useQueryClient()
  return useMutation({
    mutationFn,
    onSuccess: () =>
      Promise.all([
        client.invalidateQueries({ queryKey: ['admin', 'splits'] }),
        client.invalidateQueries({ queryKey: ['series'] }),
      ]),
  })
}

export const useDecideSplit = () =>
  useSplitMutation(
    ({ id, state }: { id: string; state: 'APPLIED' | 'CANCELLED' }) =>
      api<SplitRecord>(`/admin/prices/splits/${id}`, {
        method: 'PATCH',
        body: { state },
      })
  )

export const usePutSplit = () =>
  useSplitMutation((body: SplitDraft) =>
    api<SplitRecord>('/admin/prices/splits', { method: 'PUT', body })
  )
