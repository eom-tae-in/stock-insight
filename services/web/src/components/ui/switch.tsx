'use client'
import { Switch as SwitchPrimitive } from 'radix-ui'

export function Switch({
  label,
  checked,
  disabled,
  onChange,
}: {
  readonly label: string
  readonly checked: boolean
  readonly disabled?: boolean
  readonly onChange: (checked: boolean) => void
}) {
  return (
    <SwitchPrimitive.Root
      aria-label={label}
      checked={checked}
      disabled={disabled}
      onCheckedChange={onChange}
      // 보이는 크기보다 누르는 자리를 넓힌다.
      className="bg-border-strong data-[state=checked]:bg-primary relative h-6 w-10 shrink-0 rounded-full p-[3px] transition-colors after:absolute after:-inset-2.5 disabled:opacity-60 motion-reduce:transition-none"
    >
      <SwitchPrimitive.Thumb className="block size-[18px] rounded-full bg-white transition-transform data-[state=checked]:translate-x-4 motion-reduce:transition-none" />
    </SwitchPrimitive.Root>
  )
}
