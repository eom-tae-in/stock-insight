'use client'
import { useMutation } from '@tanstack/react-query'
import { toast } from 'sonner'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogTitle,
} from '@/components/ui/dialog'
import { withdraw } from '@/lib/api/client'
import { useCards } from '@/lib/api/queries'

export function WithdrawDialog({ onClose }: { readonly onClose: () => void }) {
  const keywords = useCards('KEYWORDS')
  const stocks = useCards('STOCKS')
  const count =
    keywords.data && stocks.data
      ? keywords.data.length + stocks.data.length
      : undefined
  const leave = useMutation({
    mutationFn: withdraw,
    // 남은 화면과 받아 둔 데이터를 모두 버리려고 페이지를 새로 연다.
    onSuccess: () => window.location.assign('/login?notice=withdrawn'),
    onError: () =>
      toast.error('탈퇴하지 못했어요. 잠시 뒤 다시 시도해 주세요.'),
  })
  const busy = leave.isPending || leave.isSuccess
  return (
    <Dialog open onOpenChange={open => !open && !busy && onClose()}>
      <DialogContent
        showCloseButton={false}
        className="bg-card sm:max-w-[400px]"
      >
        <DialogTitle className="leading-7">정말 탈퇴할까요?</DialogTitle>
        <DialogDescription className="leading-[22px]">
          {count ? `카드 ${count}개와 설정을` : '카드와 설정을'} 바로 지우고
          되돌릴 수 없어요. 백업에는 최대 7일 동안 남아요.
        </DialogDescription>
        <DialogFooter>
          <DialogClose asChild>
            <Button variant="secondary" disabled={busy}>
              취소
            </Button>
          </DialogClose>
          <Button
            variant="danger"
            disabled={busy}
            onClick={() => leave.mutate()}
          >
            탈퇴하기
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
