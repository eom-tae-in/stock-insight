// 기본 브랜치에 들어간 DB 변경 파일은 고정이다(ADR-0016, docs/FLYWAY_GUIDE.md).
// 사용법: node .github/checks/migrations.mjs <비교할 커밋>
import { execFileSync } from 'node:child_process'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

// services/web/migrations는 옛 Supabase의 기록이라 검사하지 않는다.
const FOLDER =
  /^services\/(?:(?:auth|analysis)\/src\/main\/resources\/db\/migration|(?:market-data|trend-data|insight)\/migrations)\//
const NAME = /^V(\d+)__[a-z0-9_]+\.sql$/

/** before와 after는 `{ 경로: 내용의 해시 }`다. 위반을 문장 목록으로 돌려준다. */
export function findProblems(before, after) {
  const problems = []
  const last = new Map()
  for (const [file, hash] of Object.entries(before)) {
    if (!isMigration(file)) continue
    if (!(file in after)) problems.push(`${file}: 지우거나 이름을 바꿨다`)
    else if (after[file] !== hash) problems.push(`${file}: 내용을 고쳤다`)
    const folder = path.posix.dirname(file)
    last.set(folder, Math.max(last.get(folder) ?? 0, versionOf(file)))
  }
  const seen = new Set()
  for (const file of Object.keys(after)) {
    if (!isMigration(file)) continue
    if (!NAME.test(path.posix.basename(file))) {
      problems.push(`${file}: 이름이 V<번호>__<설명>.sql이 아니다`)
      continue
    }
    const folder = path.posix.dirname(file)
    const key = `${folder}/V${versionOf(file)}`
    if (seen.has(key)) problems.push(`${file}: 같은 번호가 이미 있다`)
    seen.add(key)
    if (!(file in before) && versionOf(file) <= (last.get(folder) ?? 0))
      problems.push(`${file}: 마지막 번호보다 커야 한다`)
  }
  return problems
}

function isMigration(file) {
  return FOLDER.test(file) && /\.sql$/i.test(file)
}

function versionOf(file) {
  return Number(path.posix.basename(file).match(NAME)?.[1] ?? 0)
}

function filesAt(commit) {
  const output = execFileSync('git', ['ls-tree', '-rz', commit], {
    encoding: 'utf8',
    maxBuffer: 1 << 26,
  })
  return Object.fromEntries(
    output
      .split('\0')
      .filter(Boolean)
      .map(line => {
        const [meta, file] = line.split('\t')
        return [file, meta.split(' ')[2]]
      })
  )
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  const base = process.argv[2]
  if (!base) throw new Error('비교할 커밋을 적는다')
  const problems = findProblems(filesAt(base), filesAt('HEAD'))
  for (const problem of problems) console.error(problem)
  if (problems.length) process.exit(1)
  console.log('DB 변경 파일 검사 통과')
}
