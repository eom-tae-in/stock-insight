import { PublicFrame } from '@/components/intro/public-frame'
import { LEGAL_VERSION, type LegalDocument } from '@/lib/legal'
import { isSignedIn } from '@/server/oidc/http'

/** 로그인하지 않아도 보는 약관과 개인정보처리방침 */
export async function LegalPage({
  document,
}: {
  readonly document: LegalDocument
}) {
  const contact = process.env.WEB_CONTACT_EMAIL
  return (
    <PublicFrame signedIn={await isSignedIn()}>
      <article className="mx-auto max-w-[720px]">
        <h1 className="text-2xl leading-8 font-semibold">{document.title}</h1>
        <p className="text-text-tertiary mt-2 text-[13px] leading-5">
          버전 {LEGAL_VERSION}
        </p>
        <p className="bg-warning-subtle text-warning mt-4 rounded-md p-3 text-[13px] leading-5">
          공개 전 초안입니다. 시행일은 서비스를 공개할 때 정합니다.
        </p>
        <p className="mt-6 text-[15px] leading-6">{document.summary}</p>
        {document.sections.map(({ heading, text, items }) => (
          <section key={heading} className="mt-8">
            <h2 className="text-base leading-6 font-semibold">{heading}</h2>
            {text && (
              <p className="text-text-secondary mt-2 text-sm leading-[22px]">
                {text}
              </p>
            )}
            {items && (
              <ul className="text-text-secondary mt-2 flex list-disc flex-col gap-1.5 pl-5 text-sm leading-[22px]">
                {items.map(item => (
                  <li key={item}>{item}</li>
                ))}
              </ul>
            )}
          </section>
        ))}
        <section className="mt-8">
          <h2 className="text-base leading-6 font-semibold">문의</h2>
          <p className="text-text-secondary mt-2 text-sm leading-[22px]">
            {contact ? (
              <a href={`mailto:${contact}`} className="text-brand-text">
                {contact}
              </a>
            ) : (
              '운영자의 이름과 연락처는 공개하기 전에 적습니다.'
            )}
          </p>
        </section>
      </article>
    </PublicFrame>
  )
}
