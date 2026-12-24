import Link from 'next/link'
import { Activity } from 'lucide-react'

export function Brand({ href = '/' }: { readonly href?: string }) {
  return (
    <Link
      href={href}
      className="inline-flex items-center gap-2.5 font-semibold"
    >
      <span className="bg-primary text-primary-foreground rounded-control flex size-8 items-center justify-center max-md:size-7">
        <Activity aria-hidden className="size-5 max-md:size-4" />
      </span>
      <span className="text-base leading-6">StockInsight</span>
    </Link>
  )
}
