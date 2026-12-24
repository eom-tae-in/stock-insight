import type { NextRequest } from 'next/server'
import { forwardToGateway } from '@/server/gateway'
import { oidcErrorResponse, requestSession } from '@/server/oidc/http'

type Context = { params: Promise<{ path: string[] }> }

async function handle(request: NextRequest, { params }: Context) {
  try {
    const session = await requestSession()
    return await forwardToGateway(request, (await params).path, session)
  } catch (error: unknown) {
    return oidcErrorResponse(error)
  }
}

export {
  handle as GET,
  handle as POST,
  handle as PUT,
  handle as PATCH,
  handle as DELETE,
}
