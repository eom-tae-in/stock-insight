'use client'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogTitle,
} from '@/components/ui/dialog'

export function ConfirmDialog({
  title,
  description,
  confirm,
  busy,
  onConfirm,
  onClose,
}: {
  readonly title: string
  readonly description: string
  readonly confirm: string
  readonly busy: boolean
  readonly onConfirm: () => void
  readonly onClose: () => void
}) {
  return (
    <Dialog open onOpenChange={open => !open && !busy && onClose()}>
      <DialogContent
        showCloseButton={false}
        className="bg-card sm:max-w-[400px]"
      >
        <DialogTitle className="leading-7 break-all">{title}</DialogTitle>
        <DialogDescription className="leading-[22px]">
          {description}
        </DialogDescription>
        <DialogFooter>
          <DialogClose asChild>
            <Button variant="secondary" disabled={busy}>
              취소
            </Button>
          </DialogClose>
          <Button variant="danger" disabled={busy} onClick={onConfirm}>
            {confirm}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
