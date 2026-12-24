'use client'
import { PageTitle } from '@/components/layout/page-title'
import { SearchPanel } from './search-panel'

export function SearchPage() {
  return (
    <div className="mx-auto max-w-[640px]">
      <PageTitle text="검색" />
      <h1 className="sr-only">검색</h1>
      <SearchPanel />
    </div>
  )
}
