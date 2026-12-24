import Link from 'next/link'
import { SearchX } from 'lucide-react'
import { Message } from '@/components/common/message'
import { Button } from '@/components/ui/button'

export default function NotFound() {
  return (
    <main className="flex min-h-dvh items-center justify-center">
      <Message
        as="h1"
        icon={SearchX}
        title="페이지를 찾을 수 없어요"
        description="주소가 바뀌었거나 지워진 페이지예요"
        action={
          <Button asChild>
            <Link href="/">홈으로 가기</Link>
          </Button>
        }
      />
    </main>
  )
}
