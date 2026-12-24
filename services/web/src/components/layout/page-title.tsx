'use client'
import Link from 'next/link'
import {
  createContext,
  useContext,
  useEffect,
  useMemo,
  useState,
  type ReactNode,
} from 'react'
import { ChevronLeft, ChevronRight } from 'lucide-react'

type Title = {
  readonly text: string
  /** 한 단계 위 화면 */
  readonly parent?: { readonly href: string; readonly text: string }
}

const TitleContext = createContext<{
  readonly title: Title | null
  readonly setTitle: (title: Title | null) => void
} | null>(null)

function useTitleContext() {
  const context = useContext(TitleContext)
  if (!context) throw new Error('TitleProvider 밖에서 썼다')
  return context
}

export function TitleProvider({ children }: { readonly children: ReactNode }) {
  const [title, setTitle] = useState<Title | null>(null)
  const value = useMemo(() => ({ title, setTitle }), [title])
  return <TitleContext value={value}>{children}</TitleContext>
}

/** 화면이 위 막대에 보일 제목을 정한다. 이름을 받은 뒤에야 아는 화면이 있어 여기서 정한다. */
export function PageTitle({
  text,
  parentHref,
  parentText,
}: {
  readonly text: string
  readonly parentHref?: string
  readonly parentText?: string
}) {
  const { setTitle } = useTitleContext()
  useEffect(() => {
    setTitle({
      text,
      parent:
        parentHref && parentText
          ? { href: parentHref, text: parentText }
          : undefined,
    })
    return () => setTitle(null)
  }, [setTitle, text, parentHref, parentText])
  return null
}

export function TopbarTitle() {
  const { title } = useTitleContext()
  if (!title) return <span />
  return (
    <div className="flex min-w-0 items-center gap-2 text-sm">
      {title.parent && (
        <>
          <Link
            href={title.parent.href}
            className="text-text-secondary hover:text-foreground whitespace-nowrap"
          >
            {title.parent.text}
          </Link>
          <ChevronRight aria-hidden className="text-text-tertiary size-4" />
        </>
      )}
      <span className="truncate font-semibold">{title.text}</span>
    </div>
  )
}

export function MobileTitle({ fallback }: { readonly fallback: ReactNode }) {
  const { title } = useTitleContext()
  if (!title?.parent) return fallback
  return (
    <div className="flex min-w-0 items-center gap-1">
      <Link
        href={title.parent.href}
        aria-label={`${title.parent.text}(으)로 돌아가기`}
        className="-ml-2 flex size-10 items-center justify-center"
      >
        <ChevronLeft aria-hidden className="size-5" />
      </Link>
      <span className="truncate text-base font-semibold">{title.text}</span>
    </div>
  )
}
