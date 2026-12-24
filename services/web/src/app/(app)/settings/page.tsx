import type { Metadata } from 'next'
import { SettingsPage } from '@/components/settings/settings-page'

export const metadata: Metadata = { title: '설정' }

export default function Page() {
  return <SettingsPage />
}
