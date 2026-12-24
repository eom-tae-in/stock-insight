import type { NextRequest } from 'next/server'
import { forwardMailLink } from '@/server/mail'

export const POST = (request: NextRequest) =>
  forwardMailLink(request, 'confirmation')
