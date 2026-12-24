import ky from 'ky'
import { z } from 'zod'
import { PROVIDER_NAMES } from '@/lib/account'
import type { Account } from '@/lib/types'
import { OidcError, oidcConfig, socialProviderSchema } from './oidc/config'

const accountSchema = z.object({
  user_id: z.uuid(),
  provider: socialProviderSchema,
  email: z.string().nullable(),
  created_at: z.string(),
  admin: z.boolean().optional(),
}) satisfies z.ZodType<Account>

async function readAccount(accessToken: string): Promise<Account> {
  const response = await ky(new URL('/api/v1/account', oidcConfig().gateway), {
    headers: { Authorization: `Bearer ${accessToken}` },
    timeout: 5000,
    retry: 0,
    redirect: 'error',
  }).json()
  return accountSchema.parse(response)
}

/** 화면에 보여 줄 이름. 토큰에는 이름도 이메일도 없어 내 계정 API에서 받는다. */
export async function accountName(accessToken: string): Promise<string> {
  const account = await readAccount(accessToken)
  return account.email ?? `${PROVIDER_NAMES[account.provider]} 계정`
}

/** 관리자 화면을 보여 줄지. 데이터는 서비스가 토큰으로 다시 확인한다. */
export async function isAdmin(accessToken: string): Promise<boolean> {
  return (await readAccount(accessToken)).admin === true
}

/** 계정을 지운다. 이미 지운 계정이면 401이 오고, 원하는 결과라서 성공으로 본다. */
export async function withdrawAccount(accessToken: string): Promise<void> {
  const response = await ky.delete(
    new URL('/api/v1/account', oidcConfig().gateway),
    {
      headers: { Authorization: `Bearer ${accessToken}` },
      timeout: 10_000,
      retry: 0,
      redirect: 'error',
      throwHttpErrors: false,
    }
  )
  if (!response.ok && response.status !== 401)
    throw new OidcError('WITHDRAWAL_FAILED')
}
