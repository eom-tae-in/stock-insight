// 배포 설정 검사가 실제로 막는지 확인한다. node --test .github/checks/*.test.mjs
import assert from 'node:assert/strict'
import { test } from 'node:test'
import { findProblems } from './manifests.mjs'

const container = {
  name: 'auth',
  image: 'ghcr.io/eom-tae-in/stock-insight/auth:7c1d0e4',
  resources: { requests: { memory: '320Mi' }, limits: { memory: '512Mi' } },
  env: [{ name: 'A', valueFrom: { secretKeyRef: { name: 'auth', key: 'A' } } }],
}
const auth = (change = {}, pod = {}) => ({
  kind: 'Deployment',
  metadata: { name: 'auth', namespace: 'stock-insight' },
  spec: {
    template: { spec: { containers: [{ ...container, ...change }], ...pod } },
  },
})
const secret = name => ({
  env: [{ name: 'A', valueFrom: { secretKeyRef: { name, key: 'A' } } }],
})

const blocked = {
  'latest 이미지': auth({ image: 'redis:latest' }),
  '버전 없는 이미지': auth({ image: 'localhost:5000/auth' }),
  '메모리 제한 없음': auth({
    resources: { requests: { memory: '1Gi' }, limits: { cpu: '1' } },
  }),
  '메모리 요청 없음': auth({ resources: { limits: { memory: '1Gi' } } }),
  'init container의 메모리 제한 없음': auth(
    {},
    { initContainers: [{ name: 'migrate', image: 'flyway/flyway:13' }] }
  ),
  '다른 서비스의 비밀값': auth(secret('analysis')),
  '해시가 붙은 다른 서비스의 비밀값': auth(secret('analysis-7b8db9dc4c')),
  '통째로 읽는 다른 서비스의 비밀값': auth({
    envFrom: [{ secretRef: { name: 'postgres' } }],
  }),
  '파일로 읽는 다른 서비스의 비밀값': auth(
    {},
    { volumes: [{ name: 'a', secret: { secretName: 'web' } }] }
  ),
}
for (const [name, resource] of Object.entries(blocked))
  test(`막는다: ${name}`, () =>
    assert.notEqual(findProblems([resource]).length, 0))

test('막는다: 운영 설정의 잠그지 않은 비밀값', () => {
  const plain = {
    kind: 'Secret',
    metadata: { name: 'auth' },
    stringData: { A: '1' },
  }
  assert.equal(findProblems([plain], { production: true }).length, 1)
  assert.equal(findProblems([plain]).length, 0)
})

const allowed = {
  '자기 비밀값': auth(),
  '해시가 붙은 자기 비밀값': auth(secret('auth-7b8db9dc4c')),
}
for (const [name, resource] of Object.entries(allowed))
  test(`허용한다: ${name}`, () =>
    assert.deepEqual(findProblems([resource], { production: true }), []))
