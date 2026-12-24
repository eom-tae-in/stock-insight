import type { Account } from './types'

export const PROVIDER_NAMES: Readonly<Record<Account['provider'], string>> = {
  google: 'Google',
  kakao: '카카오',
  naver: '네이버',
}
