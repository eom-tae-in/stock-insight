import { useEffect, useState } from 'react'

/** 글자를 칠 때마다 부르지 않도록 잠깐 멈춘 값을 준다. 한글 조합 중인 글자도 여기서 걸러진다. */
export function useDebounced<T>(value: T, delay = 250): T {
  const [settled, setSettled] = useState(value)
  useEffect(() => {
    const timer = setTimeout(() => setSettled(value), delay)
    return () => clearTimeout(timer)
  }, [value, delay])
  return settled
}
