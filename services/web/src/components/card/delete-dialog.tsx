'use client'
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
import { useDeleteCard } from '@/lib/api/queries'
import { cardNames } from '@/lib/format'
import type { Card } from '@/lib/types'

export function DeleteDialog({
  card,
  onClose,
  onDeleted,
}: {
  readonly card: Card
  readonly onClose: () => void
  readonly onDeleted?: () => void
}) {
  const remove = useDeleteCard()
  const { title, counterpart } = cardNames(card)
  const collection = card.collection === 'STOCKS' ? '내 종목' : '내 키워드'
  return (
    <Dialog open onOpenChange={open => !open && onClose()}>
      <DialogContent
        showCloseButton={false}
        className="bg-card sm:max-w-[400px]"
      >
        <DialogTitle className="leading-7">이 카드를 지울까요?</DialogTitle>
        <DialogDescription className="leading-[22px]">
          {counterpart ? `${title} × ${counterpart}` : title} 카드가{' '}
          {collection}에서 사라져요. 다시 저장할 수 있어요.
        </DialogDescription>
        <DialogFooter>
          <DialogClose asChild>
            <Button variant="secondary">취소</Button>
          </DialogClose>
          <Button
            variant="danger"
            disabled={remove.isPending}
            onClick={() =>
              remove.mutate(card.card_id, {
                onSuccess: () => {
                  toast('카드를 지웠어요')
                  onClose()
                  onDeleted?.()
                },
                onError: () =>
                  toast.error('카드를 지우지 못했어요. 다시 시도해 주세요.'),
              })
            }
          >
            지우기
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
