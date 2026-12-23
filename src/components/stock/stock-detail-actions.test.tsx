import { act, render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { Options } from 'ky'
import { StockDetailActions } from './stock-detail-actions'

const router = vi.hoisted(() => ({ refresh: vi.fn(), push: vi.fn() }))
const ky = vi.hoisted(() =>
  vi.fn<(path: string, options: Options) => Promise<Response>>()
)
vi.mock('next/navigation', () => ({ useRouter: () => router }))
vi.mock('ky', () => ({ default: ky }))

describe('종목 상세 행동', () => {
  beforeEach(() => vi.clearAllMocks())

  it('최신화는 소유자 API 성공 후 서버 화면을 다시 읽는다', async () => {
    vi.mocked(ky).mockResolvedValue(new Response('{}'))
    render(<StockDetailActions id="stock/1" ticker="NVDA" />)
    await userEvent.click(screen.getByRole('button', { name: '최신화' }))
    await waitFor(() => expect(router.refresh).toHaveBeenCalledOnce())
    expect(ky).toHaveBeenCalledWith(
      '/api/searches/stock%2F1/refreshes',
      expect.objectContaining({ method: 'POST', retry: 0, timeout: 120000 })
    )
    expect(screen.getByRole('status')).toHaveTextContent('종목을 최신화했어요.')
    expect(router.push).not.toHaveBeenCalled()
  })

  it('요청 중 최신화와 삭제를 함께 차단한다', async () => {
    let complete: ((value: Response) => void) | undefined
    vi.mocked(ky).mockImplementation(
      () =>
        new Promise(resolve => {
          complete = resolve
        })
    )
    render(<StockDetailActions id="stock1" ticker="NVDA" />)
    await userEvent.click(screen.getByRole('button', { name: '최신화' }))
    expect(screen.getByRole('button', { name: '최신화 중…' })).toBeDisabled()
    expect(screen.getByRole('button', { name: '삭제' })).toBeDisabled()
    await act(async () => complete?.(new Response('{}')))
    expect(ky).toHaveBeenCalledOnce()
  })

  it('삭제 취소는 요청 없이 상세를 유지한다', async () => {
    render(<StockDetailActions id="stock1" ticker="NVDA" />)
    await userEvent.click(screen.getByRole('button', { name: '삭제' }))
    const dialog = screen.getByRole('alertdialog')
    expect(dialog).toHaveTextContent('선택한 NVDA')
    await userEvent.click(within(dialog).getByRole('button', { name: '취소' }))
    expect(ky).not.toHaveBeenCalled()
    expect(router.push).not.toHaveBeenCalled()
  })

  it('삭제 실패는 확인 창을 유지하고 재시도 성공 후 목록으로 돌아간다', async () => {
    vi.mocked(ky)
      .mockResolvedValueOnce(new Response('{}', { status: 500 }))
      .mockResolvedValueOnce(new Response('{}'))
    render(<StockDetailActions id="stock1" ticker="NVDA" />)
    await userEvent.click(screen.getByRole('button', { name: '삭제' }))
    const dialog = screen.getByRole('alertdialog')
    await userEvent.click(within(dialog).getByRole('button', { name: '삭제' }))
    expect(await within(dialog).findByRole('alert')).toHaveTextContent(
      '삭제하지 못했어요.'
    )
    expect(router.push).not.toHaveBeenCalled()
    await userEvent.click(within(dialog).getByRole('button', { name: '삭제' }))
    await waitFor(() =>
      expect(router.push).toHaveBeenCalledWith('/stock-analysis')
    )
    expect(ky).toHaveBeenLastCalledWith(
      '/api/searches/stock1',
      expect.objectContaining({ method: 'DELETE', retry: 0 })
    )
    expect(router.refresh).toHaveBeenCalledOnce()
  })

  it('미인증 응답은 성공으로 표시하거나 화면을 갱신하지 않는다', async () => {
    vi.mocked(ky).mockResolvedValue(new Response('{}', { status: 401 }))
    render(<StockDetailActions id="stock1" ticker="NVDA" />)
    await userEvent.click(screen.getByRole('button', { name: '최신화' }))
    expect(await screen.findByRole('alert')).toHaveTextContent(
      '로그인이 필요해요.'
    )
    expect(router.refresh).not.toHaveBeenCalled()
  })

  it('페이지 이탈은 대기 중 요청을 취소한다', async () => {
    vi.mocked(ky).mockImplementation(() => new Promise(() => {}))
    const view = render(<StockDetailActions id="stock1" ticker="NVDA" />)
    await userEvent.click(screen.getByRole('button', { name: '최신화' }))
    const signal = vi.mocked(ky).mock.calls[0]?.[1]?.signal
    view.unmount()
    expect(signal?.aborted).toBe(true)
    expect(router.refresh).not.toHaveBeenCalled()
  })
})
