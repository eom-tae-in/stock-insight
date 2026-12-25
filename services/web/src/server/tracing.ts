import { context, propagation, trace } from '@opentelemetry/api'

/** 지금 요청의 추적 번호를 머리글에 적는다. */
export function injectTrace(headers: Headers): void {
  propagation.inject(context.active(), headers, {
    set: (carrier, name, value) => carrier.set(name, value),
  })
}

/** 지금 요청의 추적 번호를 붙여 다른 서비스를 부른다(ADR-0040). 추적을 켜지 않았으면 그냥 부른다. */
export function tracedFetch(
  target: URL,
  init: RequestInit = {}
): Promise<Response> {
  const headers = new Headers(init.headers)
  injectTrace(headers)
  return fetch(target, { ...init, headers })
}

/** 오류를 추적 번호와 함께 남긴다. 다른 서비스의 로그와 이어 볼 수 있다. */
export function logError(message: string, error?: unknown): void {
  const traceId = trace.getActiveSpan()?.spanContext().traceId
  console.error(
    ...[traceId ? `${message} trace_id=${traceId}` : message, error].filter(
      part => part !== undefined
    )
  )
}
