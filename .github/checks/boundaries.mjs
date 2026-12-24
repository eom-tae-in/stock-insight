// 서비스가 자기 폴더 밖의 코드를 가져다 쓰는지 찾는다(ADR-0024).
// 예외는 테스트가 contracts/의 파일을 읽는 것뿐이다.
import { execFileSync } from 'node:child_process'
import { lstatSync, readFileSync, readlinkSync } from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { folderOf } from './images.mjs'

const SERVICES = [
  'web',
  'api-gateway',
  'auth',
  'analysis',
  'market-data',
  'trend-data',
  'insight',
]
const SCRIPT = /\.(?:[cm]?[jt]sx?)$/
const SOURCE = /\.(?:[cm]?[jt]sx?|java|go|gradle|kts)$/
const TEST = /(?:^|\/)(?:tests?|__tests__)\/|\.test\.|_test\.go$/
const IMPORT =
  /(?:\bfrom\s*|\bimport\s*\(?\s*|\brequire\s*\(\s*|\bnew\s+URL\s*\(\s*)(['"`])(\.{1,2}\/[^'"`]*|\.\.)\1/g
const other = SERVICES.join('|')
const OTHER_PATH = new RegExp(
  `(['"\`])[^'"\`\\n]*(?:\\.\\.|services)/(${other})(?:/[^'"\`\\n]*)?\\1`,
  'g'
)

/** 검사할 파일의 경로를 받아 위반을 `{ file, reason }` 목록으로 돌려준다. */
export function findViolations(root, files) {
  const violations = []
  for (const file of files) {
    const owner = ownerOf(file)
    const name = path.posix.basename(file)
    const report = reason => violations.push({ file, reason })

    if (['go.work', 'go.work.sum', 'pnpm-workspace.yaml'].includes(name))
      report(`${name}은 서비스를 하나로 묶으므로 두지 않는다`)

    const full = path.join(root, file)
    if (lstatSync(full).isSymbolicLink()) {
      if (owner && escapes(owner, file, readlinkSync(full)))
        report('폴더 밖을 가리키는 심볼릭 링크')
      continue
    }

    const read = () => readFileSync(full, 'utf8')
    if (name === 'package.json') checkPackage(JSON.parse(read()), report)
    if (/^compose.*\.ya?ml$/.test(name)) checkCompose(file, read(), report)
    if (!owner) continue

    if (/\.gradle(?:\.kts)?$/.test(name)) {
      const text = read()
      if (/\binclude(?:Build|Flat)?\b/.test(stripComments(text)))
        report('Gradle include로 다른 빌드를 묶는다')
      if (/['"](?:\.\.\/|\/)/.test(text)) report('Gradle이 폴더 밖을 읽는다')
    }
    if (name === 'go.mod' && /(?:^replace\s|^\s).*=>\s*(?:\.|\/)/m.test(read()))
      report('Go replace가 로컬 폴더를 가리킨다')
    if (/^[tj]sconfig.*\.json$/.test(name))
      for (const [, , target] of read().matchAll(
        /(["'])((?:\.\.?\/)[^"']*)\1/g
      ))
        if (escapes(owner, file, target))
          report(`TypeScript 설정이 폴더 밖을 가리킨다: ${target}`)

    if (!SOURCE.test(name)) continue
    const text = read()
    if (SCRIPT.test(name))
      for (const [, , target] of text.matchAll(IMPORT))
        if (
          escapes(owner, file, target) &&
          !(TEST.test(file) && resolve(file, target).startsWith('contracts/'))
        )
          report(`폴더 밖을 import한다: ${target}`)
    if (name.endsWith('.go'))
      for (const service of SERVICES)
        if (
          service !== owner.split('/')[1] &&
          text.includes(`/stock-insight/services/${service}`)
        )
          report(`다른 서비스의 Go 패키지를 쓴다: ${service}`)
    for (const [, , service] of text.matchAll(OTHER_PATH))
      if (owner !== 'contracts' && owner !== folderOf(service))
        report(`다른 서비스의 파일 경로를 쓴다: ${service}`)
  }
  return violations
}

function ownerOf(file) {
  const match = file.match(new RegExp(`^services/(?:${other})(?=/)`))
  if (match) return match[0]
  return file.startsWith('contracts/') ? 'contracts' : null
}

function resolve(file, target) {
  return path.posix.normalize(
    path.posix.join(path.posix.dirname(file), target.replaceAll('\\', '/'))
  )
}

function escapes(owner, file, target) {
  const resolved = resolve(file, target)
  return (
    path.posix.isAbsolute(target) ||
    !(resolved === owner || resolved.startsWith(`${owner}/`))
  )
}

function stripComments(text) {
  return text.replace(/\/\*[\s\S]*?\*\//g, '').replace(/\/\/.*$/gm, '')
}

function checkPackage(manifest, report) {
  if (manifest.workspaces) report('npm workspace로 서비스를 묶는다')
  for (const field of [
    'dependencies',
    'devDependencies',
    'optionalDependencies',
    'peerDependencies',
  ])
    for (const [name, version] of Object.entries(manifest[field] ?? {}))
      if (/^(?:file:|link:|workspace:|portal:|\.|\/|~\/)/.test(version))
        report(`npm 의존성이 로컬 폴더를 가리킨다: ${name}`)
}

// 이미지는 자기 폴더만 빌드 입력으로 받는다. build는 한 줄로 적은 경로만 허용한다.
function checkCompose(file, text, report) {
  let service = null
  for (const line of text.split('\n')) {
    service = line.match(/^ {2}([\w-]+):\s*$/)?.[1] ?? service
    const build = line.match(/^\s+build:\s*(.*?)\s*$/)
    if (build && resolve(file, build[1] || '.') !== folderOf(service))
      report(`${service}의 이미지 빌드 입력이 자기 폴더가 아니다`)
    if (/^\s+additional_contexts:/.test(line))
      report(`${service}가 빌드 입력을 추가로 받는다`)
  }
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  const root = path.resolve(import.meta.dirname, '../..')
  const files = execFileSync('git', ['ls-files', '-z'], {
    cwd: root,
    encoding: 'utf8',
    maxBuffer: 1 << 26,
  })
    .split('\0')
    .filter(Boolean)
  const violations = findViolations(root, files)
  for (const { file, reason } of violations) console.error(`${file}: ${reason}`)
  if (violations.length) process.exit(1)
  console.log(`경계 검사 통과 (파일 ${files.length}개)`)
}
