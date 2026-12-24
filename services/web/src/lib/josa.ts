/** 받침에 맞는 조사를 붙인다. 한글이 아니면 숫자와 흔한 영문 발음만 구분한다. */
export function josa(word: string, closed: string, open: string): string {
  const last = [...word.trimEnd()].at(-1) ?? ''
  const code = last.charCodeAt(0) - 0xac00
  const hasFinal =
    code >= 0 && code <= 11_171 ? code % 28 !== 0 : /[013678lmnr]/i.test(last)
  return `${word}${hasFinal ? closed : open}`
}
