import Link from 'next/link'
import { cn } from '@/lib/utils'

export function LegalLinks({ className }: { readonly className?: string }) {
  return (
    <nav
      aria-label="약관"
      className={cn(
        'text-text-secondary flex justify-center gap-5 text-[13px] leading-5',
        className
      )}
    >
      <Link href="/terms" className="hover:text-foreground">
        이용약관
      </Link>
      <Link href="/privacy" className="hover:text-foreground font-semibold">
        개인정보처리방침
      </Link>
    </nav>
  )
}
