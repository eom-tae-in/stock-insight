// kustomize가 만든 배포 설정이 우리 규칙을 지키는지 본다(ADR-0025).
// 사용법: kubectl kustomize deploy/overlays/prod | node .github/checks/manifests.mjs prod
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { parseAllDocuments } from 'yaml'

const WORKLOADS = ['Deployment', 'StatefulSet', 'DaemonSet', 'Job', 'CronJob']

/** 위반을 문장 목록으로 돌려준다. 운영에 쓰는 설정이면 비밀값을 그대로 적었는지도 본다. */
export function findProblems(resources, { production = false } = {}) {
  const problems = []
  for (const resource of resources) {
    const name = `${resource.kind}/${resource.metadata.name}`
    if (
      production &&
      resource.kind === 'Secret' &&
      (resource.data || resource.stringData)
    )
      problems.push(`${name}: 운영 비밀값은 SealedSecret으로만 올린다`)
    if (!WORKLOADS.includes(resource.kind)) continue
    const spec = resource.spec.jobTemplate?.spec ?? resource.spec
    const pod = spec.template.spec
    const containers = [...(pod.initContainers ?? []), ...pod.containers]

    for (const container of containers) {
      const report = reason =>
        problems.push(`${name}의 ${container.name}: ${reason}`)
      const image = container.image.split('/').at(-1)
      if (!/[:@]/.test(image)) report('이미지 버전이 없다')
      if (/:latest(?:@|$)/.test(image)) report('latest 이미지를 쓴다')
      if (!container.resources?.limits?.memory) report('메모리 제한이 없다')
      if (!container.resources?.requests?.memory) report('메모리 요청이 없다')
    }

    // Argo CD 같은 외부 프로그램은 자기 비밀값을 여럿이 나눠 쓴다.
    if (resource.metadata.namespace !== 'stock-insight') continue
    for (const secret of secretsOf(pod, containers))
      // e2e의 Secret 이름에는 내용의 해시가 붙는다.
      if (secret.replace(/-[a-z0-9]{10}$/, '') !== resource.metadata.name)
        problems.push(`${name}: 다른 서비스의 비밀값을 쓴다: ${secret}`)
  }
  return problems
}

function secretsOf(pod, containers) {
  const names = [
    ...(pod.volumes ?? []).flatMap(volume => [
      volume.secret?.secretName,
      ...(volume.projected?.sources ?? []).map(source => source.secret?.name),
    ]),
    ...containers.flatMap(container => [
      ...(container.env ?? []).map(env => env.valueFrom?.secretKeyRef?.name),
      ...(container.envFrom ?? []).map(from => from.secretRef?.name),
    ]),
  ]
  return new Set(names.filter(Boolean))
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  const resources = parseAllDocuments(readFileSync(0, 'utf8')).map(document => {
    if (document.errors.length) throw document.errors[0]
    return document.toJS()
  })
  if (!resources.length) throw new Error('배포 설정이 비어 있다')
  const problems = findProblems(resources, {
    production: process.argv[2] !== 'e2e',
  })
  for (const problem of problems) console.error(problem)
  if (problems.length) process.exit(1)
  console.log(`배포 설정 검사 통과 (${resources.length}개)`)
}
