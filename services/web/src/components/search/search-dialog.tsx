'use client'
import { useEffect, useState } from 'react'
import { Search } from 'lucide-react'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogTitle,
} from '@/components/ui/dialog'
import { OPEN_SEARCH } from './open-search'
import { Kbd } from './search-field'
import { SearchPanel } from './search-panel'

/** 어디서든 ⌘K(Ctrl+K)로 연다. 휴대폰에서는 아래 막대의 검색 화면을 쓴다. */
export function SearchDialog() {
  const [open, setOpen] = useState(false)
  useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key.toLowerCase() !== 'k' || !(event.metaKey || event.ctrlKey))
        return
      event.preventDefault()
      setOpen(true)
    }
    const onOpen = () => setOpen(true)
    window.addEventListener('keydown', onKeyDown)
    window.addEventListener(OPEN_SEARCH, onOpen)
    return () => {
      window.removeEventListener('keydown', onKeyDown)
      window.removeEventListener(OPEN_SEARCH, onOpen)
    }
  }, [])
  return (
    <>
      <button
        type="button"
        onClick={() => setOpen(true)}
        className="bg-surface-raised text-text-secondary hover:border-border-strong flex h-[38px] w-[360px] items-center gap-2.5 rounded-md border px-3 text-[13px] max-lg:w-60 max-md:hidden"
      >
        <Search aria-hidden className="size-4" />
        <span className="flex-1 text-left">종목이나 키워드 검색</span>
        <Kbd>⌘K</Kbd>
      </button>
      <Dialog open={open} onOpenChange={setOpen}>
        <DialogContent
          showCloseButton={false}
          className="bg-card top-24 flex max-h-[calc(100dvh-12rem)] translate-y-0 flex-col p-3 sm:max-w-[640px]"
        >
          <DialogTitle className="sr-only">통합 검색</DialogTitle>
          <DialogDescription className="sr-only">
            종목과 키워드를 한 번에 찾아요
          </DialogDescription>
          <SearchPanel shortcut onDone={() => setOpen(false)} />
        </DialogContent>
      </Dialog>
    </>
  )
}
