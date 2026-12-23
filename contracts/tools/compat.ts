// 약속서가 기준 커밋과 호환되는지 검사한다(docs/GITHUB_WORKFLOW.md 5-1, 5-4절).
// 사용법: npm run compat -- <기준 커밋> [바뀐 API 목록을 쓸 파일]
import { execFileSync, spawnSync } from 'node:child_process'
import {
  existsSync,
  mkdtempSync,
  readFileSync,
  rmSync,
  writeFileSync,
} from 'node:fs'
import { tmpdir } from 'node:os'
import path from 'node:path'
import { eventProblems } from './event-compat.ts'

const OASDIFF = 'github.com/oasdiff/oasdiff@v1.46.0'
const root = path.resolve(import.meta.dirname, '..')
const [base, report] = process.argv.slice(2)
if (!base) throw new Error('기준 커밋을 적는다')

const git = (...args: string[]) =>
  execFileSync('git', args, { cwd: root, encoding: 'utf8' })
const problems: string[] = []
const changes: string[] = []
const temp = mkdtempSync(path.join(tmpdir(), 'compat-'))
try {
  // 기준 커밋에 있던 파일만 본다. 새 약속서는 비교할 것이 없다.
  const files = git('ls-tree', '-r', '--name-only', base, '--', '.')
    .split('\n')
    .filter(file => /\/(?:api\/openapi\.yaml|events\/.*\.json)$/.test(file))
  for (const file of files) {
    const current = path.join(root, file)
    if (!existsSync(current)) {
      problems.push(`${file}: 약속서를 지웠다`)
      continue
    }
    const before = git('show', `${base}:./${file}`)
    if (before === readFileSync(current, 'utf8')) continue
    if (file.endsWith('.json')) {
      for (const problem of eventProblems(
        JSON.parse(before),
        JSON.parse(readFileSync(current, 'utf8'))
      ))
        problems.push(`${file}: ${problem}`)
      continue
    }
    const old = path.join(temp, 'before.yaml')
    writeFileSync(old, before)
    const breaking = oasdiff(
      'breaking',
      old,
      current,
      '--fail-on',
      'ERR',
      '--err-ignore',
      path.join(root, 'breaking-allowed.txt')
    )
    if (breaking.status !== 0)
      problems.push(`${file}:\n${breaking.stdout}${breaking.stderr}`)
    const changelog = oasdiff('changelog', old, current, '--format', 'markdown')
    if (changelog.status !== 0) throw new Error(changelog.stderr)
    if (changelog.stdout.trim())
      changes.push(
        `## ${file.split('/')[0]}\n\n${changelog.stdout.replace(/^# .*\n+/, '').replace(/^##/gm, '###')}`
      )
  }
} finally {
  rmSync(temp, { recursive: true })
}

if (report && changes.length)
  writeFileSync(report, `# 바뀐 API\n\n${changes.join('\n')}`)
for (const problem of problems) console.error(problem)
if (problems.length) process.exit(1)
console.log('약속서 호환 검사 통과')

function oasdiff(...args: string[]) {
  const result = spawnSync('go', ['run', OASDIFF, ...args], {
    encoding: 'utf8',
  })
  if (result.error) throw result.error
  return result
}
