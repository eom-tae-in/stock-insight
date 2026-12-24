// 이미지 버전 파일을 읽고 고치는 코드를 확인한다. node --test .github/checks/*.test.mjs
import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import {
  mkdirSync,
  mkdtempSync,
  readFileSync,
  rmSync,
  writeFileSync,
} from 'node:fs'
import { tmpdir } from 'node:os'
import path from 'node:path'
import { test } from 'node:test'
import {
  folderOf,
  onlyAdded,
  readImages,
  scopeOf,
  setImages,
} from './images.mjs'

const FILE = 'deploy/overlays/prod/images/kustomization.yaml'
const SCRIPT = path.join(import.meta.dirname, 'images.mjs')
const text = readFileSync(path.join(import.meta.dirname, '../..', FILE), 'utf8')
const SERVICES = [
  'web',
  'api-gateway',
  'auth',
  'analysis',
  'market-data',
  'trend-data',
  'insight',
  'postgres',
]
const sha = '7c1d0e4'.padEnd(40, '0')

test('서비스 7개와 PostgreSQL의 이미지가 모두 적혀 있다', () =>
  assert.deepEqual(
    readImages(text).map(({ service, image }) => [service, image]),
    SERVICES.map(name => [name, `ghcr.io/eom-tae-in/stock-insight/${name}`])
  ))

test('고른 서비스의 버전만 바꾼다', () => {
  const before = readImages(text)
  const after = readImages(setImages(text, sha, ['auth', 'web']))
  assert.deepEqual(
    after,
    before.map(image =>
      ['auth', 'web'].includes(image.service) ? { ...image, tag: sha } : image
    )
  )
})

test('모르는 서비스와 커밋 해시가 아닌 버전은 거부한다', () => {
  assert.throws(() => setImages(text, sha, ['redis']))
  assert.throws(() => setImages(text, 'latest', ['auth']))
})

const scopes = [
  ['dev의 기능 PR', 'dev', 'feat/1/a', ['services/web/a.ts'], 'all'],
  ['dev → prod', 'prod', 'dev', ['services/web/a.ts'], 'all'],
  ['자동 버전 PR', 'prod', 'chore/deploy-images', [FILE], 'images'],
  ['되돌리는 PR', 'prod', 'revert-9-chore', [FILE], 'images'],
  ['dev에서 버전 고치기', 'dev', 'feat/1/a', [FILE, 'README.md'], null],
  ['dev → prod에 섞인 버전', 'prod', 'dev', [FILE, 'README.md'], null],
  ['prod로 바로 온 코드', 'prod', 'feat/1/a', ['services/web/a.ts'], null],
  ['버전 PR에 섞인 코드', 'prod', 'chore/x', [FILE, 'README.md'], null],
]
for (const [name, base, head, changed, expected] of scopes)
  test(`검사 범위: ${name}`, () => {
    const scope = () => scopeOf({ base, head, changed })
    if (expected) assert.equal(scope(), expected)
    else assert.throws(scope)
  })

test('새 이미지를 더하는 것만 dev에서 할 수 있다', () => {
  const before = readImages(text)
  const extra = { service: 'new', image: 'ghcr.io/x/new', tag: 'none' }
  assert.equal(onlyAdded(before, [...before, extra]), true)
  assert.equal(onlyAdded(before, [...before, { ...extra, tag: sha }]), false)
  assert.equal(onlyAdded(before, before.slice(1)), false)
  assert.equal(
    onlyAdded(before, readImages(setImages(text, sha, ['auth']))),
    false
  )
  for (const base of ['dev', 'prod'])
    assert.equal(
      scopeOf({ base, head: 'dev', changed: [FILE, 'a'], added: true }),
      'all'
    )
})

test('dev → prod를 이어서 병합하고 되돌려도 바뀐 서비스만 고르고, 버전 파일은 충돌하지 않는다', () => {
  const cwd = mkdtempSync(path.join(tmpdir(), 'images-'))
  const git = (...args) =>
    execFileSync('git', args, { cwd, encoding: 'utf8', stdio: 'pipe' }).trim()
  const run = (...args) =>
    execFileSync('node', [SCRIPT, ...args], { cwd, encoding: 'utf8' }).trim()
  const write = (file, content) => {
    mkdirSync(path.dirname(path.join(cwd, file)), { recursive: true })
    writeFileSync(path.join(cwd, file), content)
  }
  const commit = message => {
    git('add', '.')
    git('commit', '-qm', message)
    return git('rev-parse', 'HEAD')
  }
  const release = () => {
    git('checkout', '-q', 'prod')
    git('merge', '-q', '--no-ff', '--no-edit', 'dev')
    return {
      head: git('rev-parse', 'HEAD'),
      changed: JSON.parse(run('changed')),
    }
  }
  const deploy = ({ head, changed }) => {
    run('set', head, ...changed)
    commit('버전')
    assert.equal(run('changed'), '[]')
  }
  try {
    git('init', '-q', '-b', 'dev')
    for (const [key, value] of [
      ['user.name', 'test'],
      ['user.email', 'test@example.com'],
      ['commit.gpgsign', 'false'],
    ])
      git('config', key, value)
    for (const service of SERVICES) write(`${folderOf(service)}/main`, '1')
    write(FILE, text)
    commit('처음')
    git('branch', 'prod')
    write('README.md', '1')
    commit('문서')

    const first = release()
    assert.deepEqual(first.changed, SERVICES)
    deploy(first)

    git('checkout', '-q', 'dev')
    write('services/auth/main', '2')
    write('services/insight/README.md', '문서만')
    commit('auth')
    const second = release()
    assert.deepEqual(second.changed, ['auth'])
    // 두 번째 배포가 중간에 실패해 버전을 적지 못했다. 다음 배포가 auth까지 찾아낸다.
    git('checkout', '-q', 'dev')
    write('services/web/main', '2')
    commit('web')
    const third = release()
    assert.deepEqual(third.changed, ['web', 'auth'])
    deploy(third)

    git('revert', '--no-edit', 'HEAD')
    assert.deepEqual(JSON.parse(run('changed')), ['web', 'auth'])
    assert.equal(run('scope', 'prod', 'revert-1', 'HEAD^1'), 'images')
  } finally {
    rmSync(cwd, { recursive: true })
  }
})
