import type { NextRequest } from 'next/server'
import { forwardMailLink } from '@/server/mail'

/** 메일 앱의 "수신 거부" 버튼(RFC 8058)도 이 주소를 부른다. */
export const POST = (request: NextRequest) =>
  forwardMailLink(request, 'unsubscription')
