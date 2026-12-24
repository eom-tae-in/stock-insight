'use client'
import { useState } from 'react'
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
import { Field, Input } from '@/components/ui/field'
import { Switch } from '@/components/ui/switch'
import { ApiError } from '@/lib/api/client'
import { useAccount } from '@/lib/api/queries'
import {
  useTurnOffWeeklyMail,
  useTurnOnWeeklyMail,
  useWeeklyMail,
} from '@/lib/api/weekly-mail'
import { Setting } from './setting'

export function WeeklyMailSetting() {
  const { data: mail, isError } = useWeeklyMail()
  const { data: account } = useAccount()
  const turnOff = useTurnOffWeeklyMail()
  const [asking, setAsking] = useState(false)
  const waiting = mail?.state === 'WAITING'
  return (
    <Setting
      title="주간 요약 메일"
      description={
        <>
          <p>달라진 카드가 있는 주의 월요일 저녁에 보내 드려요</p>
          {isError && <p role="alert">설정을 불러오지 못했어요</p>}
          {mail && (
            <div className="mt-1.5 flex flex-wrap items-center gap-x-3 gap-y-1">
              <p role="status">
                {waiting
                  ? `${mail.address}로 확인 메일을 보냈어요. 24시간 안에 메일의 버튼을 누르면 켜져요.`
                  : `${mail.address}로 보내요`}
              </p>
              <Button
                variant="ghost"
                className="text-brand-text h-7 px-0 text-[13px] hover:bg-transparent hover:underline max-md:h-11"
                onClick={() => setAsking(true)}
              >
                {waiting ? '다시 보내기' : '주소 바꾸기'}
              </Button>
            </div>
          )}
        </>
      }
    >
      <Switch
        label="주간 요약 메일"
        checked={Boolean(mail)}
        disabled={mail === undefined || turnOff.isPending}
        onChange={on =>
          on
            ? setAsking(true)
            : turnOff.mutate(undefined, {
                onSuccess: () => toast('주간 요약 메일을 껐어요'),
                onError: () =>
                  toast.error('끄지 못했어요. 다시 시도해 주세요.'),
              })
        }
      />
      {asking && (
        <AddressDialog
          address={mail?.address ?? account?.email ?? ''}
          onClose={() => setAsking(false)}
        />
      )}
    </Setting>
  )
}

function AddressDialog({
  address,
  onClose,
}: {
  readonly address: string
  readonly onClose: () => void
}) {
  const [text, setText] = useState(address)
  const turnOn = useTurnOnWeeklyMail()
  return (
    <Dialog open onOpenChange={open => !open && onClose()}>
      <DialogContent
        showCloseButton={false}
        className="bg-card sm:max-w-[400px]"
      >
        <DialogTitle className="leading-7">어디로 보낼까요?</DialogTitle>
        <DialogDescription className="leading-[22px]">
          내 주소가 맞는지 확인하는 메일을 먼저 보내요. 그 메일의 버튼을 누르면
          켜져요.
        </DialogDescription>
        <form
          className="flex flex-col gap-4"
          onSubmit={event => {
            event.preventDefault()
            turnOn.mutate(text.trim(), { onSuccess: onClose })
          }}
        >
          <Field label="메일 주소">
            <Input
              type="email"
              required
              maxLength={254}
              autoComplete="email"
              value={text}
              onChange={event => setText(event.target.value)}
            />
          </Field>
          {turnOn.isError && (
            <p role="alert" className="text-danger text-[13px] leading-5">
              {failure(turnOn.error)}
            </p>
          )}
          <DialogFooter>
            <DialogClose asChild>
              <Button variant="secondary">취소</Button>
            </DialogClose>
            <Button type="submit" disabled={turnOn.isPending}>
              확인 메일 보내기
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}

function failure(error: Error): string {
  const code = error instanceof ApiError ? error.code : undefined
  if (code === 'INVALID_REQUEST') return '메일 주소를 다시 확인해 주세요.'
  if (code === 'DAILY_LIMIT_EXCEEDED')
    return '확인 메일은 하루에 5번까지 보낼 수 있어요. 내일 다시 시도해 주세요.'
  return '지금은 메일을 보낼 수 없어요. 나중에 다시 시도해 주세요.'
}
