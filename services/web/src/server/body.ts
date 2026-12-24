import { OidcError } from './oidc/config'

const MAX_BODY_BYTES = 64 * 1024

/** 요청의 본문을 읽는다. 한도를 넘으면 나머지를 메모리에 올리지 않고 바로 거절한다. */
export async function readBody(
  request: Request
): Promise<Uint8Array<ArrayBuffer>> {
  const tooLarge = () => new OidcError('BODY_TOO_LARGE', 413)
  if (Number(request.headers.get('content-length')) > MAX_BODY_BYTES)
    throw tooLarge()
  const reader = request.body?.getReader()
  if (!reader) return new Uint8Array()
  const chunks: Uint8Array[] = []
  let size = 0
  // 길이를 적지 않았거나 거짓으로 적은 요청도 있어 읽으면서 센다.
  for (;;) {
    const { done, value } = await reader.read()
    if (done) break
    size += value.byteLength
    if (size > MAX_BODY_BYTES) {
      await reader.cancel()
      throw tooLarge()
    }
    chunks.push(value)
  }
  const body = new Uint8Array(size)
  let offset = 0
  for (const chunk of chunks) {
    body.set(chunk, offset)
    offset += chunk.byteLength
  }
  return body
}
