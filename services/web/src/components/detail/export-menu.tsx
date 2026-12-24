'use client'
import { useEffect, useState } from 'react'
import { Download, FileSpreadsheet, ImageIcon, Link2 } from 'lucide-react'
import { toast } from 'sonner'
import type { DateRange } from '@/components/chart/model'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogTitle,
} from '@/components/ui/dialog'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { Skeleton } from '@/components/ui/skeleton'
import type { AnySeries } from '@/lib/api/queries'
import type { PriceSeries } from '@/lib/types'
import { canExport, saveExcel } from './export-excel'
import type { ImageContent } from './export-image'

export function ExportMenu({
  content,
  series,
  range,
  link,
  className,
}: {
  readonly content: ImageContent
  readonly series: readonly AnySeries[]
  readonly range: DateRange
  /** 지금 보는 것을 모두 담은 주소 */
  readonly link: () => string
  readonly className?: string
}) {
  const [preview, setPreview] = useState(false)
  const domestic = series.filter((item): item is PriceSeries =>
    canExport(item.series_key)
  )
  return (
    <>
      <DropdownMenu>
        <DropdownMenuTrigger asChild>
          <Button variant="secondary" className={className}>
            <Download /> 내보내기
          </Button>
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end" className="w-80 max-w-[90vw]">
          <Item
            icon={ImageIcon}
            title="이미지로 저장"
            note="밝은 배경에 기간과 출처를 함께 담아요"
            onSelect={() => setPreview(true)}
          />
          <Item
            icon={FileSpreadsheet}
            title="Excel로 저장"
            note={
              domestic.length
                ? '국내 주가와 주가 지표만 담아요. 관심도와 해외 주가는 공급처 약관 때문에 빠져요'
                : '국내 종목이 없어 저장할 수 없어요. 관심도와 해외 주가는 공급처 약관 때문에 빠져요'
            }
            disabled={domestic.length === 0}
            onSelect={() =>
              void saveExcel(domestic, range).catch(() =>
                toast.error('Excel로 저장하지 못했어요. 다시 시도해 주세요.')
              )
            }
          />
          <Item
            icon={Link2}
            title="링크 복사"
            note="지금 보는 기간과 함께 보기가 담겨요. 로그인한 사람만 열 수 있어요"
            onSelect={() =>
              void navigator.clipboard.writeText(link()).then(
                () => toast.success('링크를 복사했어요'),
                () =>
                  toast.error('복사하지 못했어요. 주소창의 주소를 써 주세요.')
              )
            }
          />
        </DropdownMenuContent>
      </DropdownMenu>
      {preview && (
        <ImageDialog content={content} onClose={() => setPreview(false)} />
      )}
    </>
  )
}

function Item({
  icon: Icon,
  title,
  note,
  disabled,
  onSelect,
}: {
  readonly icon: typeof Download
  readonly title: string
  readonly note: string
  readonly disabled?: boolean
  readonly onSelect: () => void
}) {
  return (
    <DropdownMenuItem
      disabled={disabled}
      onSelect={onSelect}
      className="items-start gap-3 px-3 py-2.5"
    >
      <Icon className="text-text-secondary mt-0.5" />
      <span>
        <span className="block text-sm font-semibold">{title}</span>
        <span className="text-text-secondary mt-0.5 block text-xs leading-4">
          {note}
        </span>
      </span>
    </DropdownMenuItem>
  )
}

function ImageDialog({
  content,
  onClose,
}: {
  readonly content: ImageContent
  readonly onClose: () => void
}) {
  // 창을 연 때의 차트로 한 번만 만든다.
  const [frozen] = useState(content)
  const [image, setImage] = useState<{ url: string; name: string }>()
  const [failed, setFailed] = useState(false)
  useEffect(() => {
    let url: string | undefined
    let closed = false
    import('./export-image')
      .then(async ({ drawImage, imageTitle }) => {
        const blob = await drawImage(frozen)
        if (closed) return
        url = URL.createObjectURL(blob)
        setImage({ url, name: `${imageTitle(frozen.lines)}.png` })
      })
      .catch((error: unknown) => {
        console.error('이미지를 만들지 못했다', error)
        if (!closed) setFailed(true)
      })
    return () => {
      closed = true
      // 저장을 누르면 창이 바로 닫힌다. 내려받기가 시작된 뒤에 지운다.
      setTimeout(() => url && URL.revokeObjectURL(url), 1000)
    }
  }, [frozen])
  return (
    <Dialog open onOpenChange={open => !open && onClose()}>
      <DialogContent
        showCloseButton={false}
        className="bg-card max-h-[calc(100dvh-2rem)] overflow-y-auto sm:max-w-[768px]"
      >
        <DialogTitle className="leading-7">이미지로 저장</DialogTitle>
        <DialogDescription className="sr-only">
          저장할 이미지를 미리 보여 줘요
        </DialogDescription>
        {failed ? (
          <p role="alert" className="text-text-secondary py-10 text-center">
            이미지를 만들지 못했어요. 창을 닫고 다시 시도해 주세요.
          </p>
        ) : image ? (
          // 브라우저에서 방금 만든 그림이라 next/image가 줄일 것이 없다.
          // eslint-disable-next-line @next/next/no-img-element
          <img src={image.url} alt="저장할 이미지" className="w-full border" />
        ) : (
          <Skeleton className="aspect-[16/9] w-full" />
        )}
        <DialogFooter>
          <DialogClose asChild>
            <Button variant="secondary">닫기</Button>
          </DialogClose>
          {image ? (
            <Button asChild>
              <a href={image.url} download={image.name} onClick={onClose}>
                저장
              </a>
            </Button>
          ) : (
            <Button disabled>저장</Button>
          )}
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
