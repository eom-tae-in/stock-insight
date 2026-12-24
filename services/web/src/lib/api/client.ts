import type { DailyQuota, ProblemCode } from '@/lib/types'

type ErrorCode = ProblemCode | 'NETWORK' | 'UNKNOWN'

export class ApiError extends Error {
  constructor(
    readonly status: number,
    readonly code: ErrorCode,
    readonly detail: {
      readonly card_id?: string
      readonly quota?: DailyQuota
    } = {}
  ) {
    super(code)
    this.name = 'ApiError'
  }
}

type Query = Readonly<
  Record<string, string | number | boolean | readonly string[] | undefined>
>

export function queryString(query: Query): string {
  const params = new URLSearchParams()
  for (const [name, value] of Object.entries(query)) {
    if (value === undefined) continue
    if (typeof value === 'object') value.forEach(v => params.append(name, v))
    else params.append(name, String(value))
  }
  const text = params.toString()
  return text ? `?${text}` : ''
}

function csrfToken(): string {
  const meta = document.querySelector<HTMLMetaElement>(
    'meta[name="csrf-token"]'
  )
  return meta?.content ?? ''
}

/** 같은 출처의 BFF를 부른다. 토큰은 서버가 붙이고, 바꾸는 요청에는 CSRF 값을 보낸다. */
export async function api<T>(
  path: string,
  init: {
    readonly method?: 'GET' | 'POST' | 'PUT' | 'PATCH' | 'DELETE'
    readonly body?: object
    readonly signal?: AbortSignal
  } = {}
): Promise<T> {
  const method = init.method ?? 'GET'
  const headers: Record<string, string> = {}
  if (method !== 'GET') headers['x-csrf-token'] = csrfToken()
  if (init.body) headers['content-type'] = 'application/json'
  let response: Response
  try {
    response = await fetch(`/api/v1${path}`, {
      method,
      headers,
      body: init.body ? JSON.stringify(init.body) : undefined,
      signal: init.signal,
    })
  } catch (error: unknown) {
    if (error instanceof DOMException && error.name === 'AbortError')
      throw error
    throw new ApiError(0, 'NETWORK')
  }
  if (response.status === 204) return undefined as T
  const body: unknown = await response.json().catch(() => null)
  if (response.ok) return body as T
  const problem = (body ?? {}) as Partial<{
    code: ProblemCode
    card_id: string
    quota: DailyQuota
  }>
  throw new ApiError(response.status, problem.code ?? 'UNKNOWN', problem)
}

/** 탈퇴. 세션과 쿠키도 지워야 해서 `/api/v1`이 아니라 로그인 쪽 주소를 부른다. */
export async function withdraw(): Promise<void> {
  const response = await fetch('/api/auth/withdraw', {
    method: 'POST',
    headers: { 'x-csrf-token': csrfToken() },
  })
  if (!response.ok) throw new ApiError(response.status, 'UNKNOWN')
}
