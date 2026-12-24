// 검사가 실제로 막는지 확인한다. node --test .github/checks/*.test.mjs
import assert from 'node:assert/strict'
import {
  mkdirSync,
  mkdtempSync,
  rmSync,
  symlinkSync,
  writeFileSync,
} from 'node:fs'
import { tmpdir } from 'node:os'
import path from 'node:path'
import { test } from 'node:test'
import { findViolations } from './boundaries.mjs'
import { findProblems } from './migrations.mjs'

function violations(file, content, link = false) {
  const root = mkdtempSync(path.join(tmpdir(), 'boundaries-'))
  try {
    mkdirSync(path.dirname(path.join(root, file)), { recursive: true })
    if (link) symlinkSync(content, path.join(root, file))
    else writeFileSync(path.join(root, file), content)
    return findViolations(root, [file])
  } finally {
    rmSync(root, { recursive: true })
  }
}

const blocked = {
  'TS 상대 경로': ['services/web/src/a.ts', `import { x } from '../../auth/x'`],
  'TS 여러 줄 import': [
    'services/web/src/a.ts',
    `import {\n  x,\n} from "../../insight/x"`,
  ],
  'TS 동적 import': [
    'services/web/src/a.ts',
    `await import('../../../contracts/tools/metrics')`,
  ],
  'TS 테스트가 다른 서비스를 import': [
    'services/web/tests/a.test.ts',
    `import '../../auth/x'`,
  ],
  'contracts가 서비스를 import': [
    'contracts/tools/a.ts',
    `import '../../services/web/src/a'`,
  ],
  'TS 경로 설정': [
    'services/web/tsconfig.json',
    `{"compilerOptions":{"paths":{"#/*":["../auth/*"]}}}`,
  ],
  'npm file 의존성': [
    'services/web/package.json',
    `{"dependencies":{"x":"file:../auth"}}`,
  ],
  'npm workspace': ['package.json', `{"workspaces":["services/*"]}`],
  'Gradle include': ['services/auth/settings.gradle', `include 'shared'`],
  'Gradle includeBuild': [
    'services/auth/settings.gradle',
    `includeBuild('../analysis')`,
  ],
  'Gradle 폴더 밖 소스': [
    'services/auth/build.gradle',
    `sourceSets.main.java.srcDir '../analysis/src/main/java'`,
  ],
  'Go replace': [
    'services/insight/go.mod',
    `module x\nreplace a/b => ../market-data\n`,
  ],
  'Go replace 묶음': [
    'services/insight/go.mod',
    `module x\nreplace (\n\ta/b => ../market-data\n)\n`,
  ],
  'Go work': ['go.work', `use ./services/insight`],
  'Go 패키지': [
    'services/insight/a.go',
    `import "github.com/eom-tae-in/stock-insight/services/market-data"`,
  ],
  'Java가 다른 서비스 파일을 읽기': [
    'services/auth/src/main/java/A.java',
    `Path.of("../analysis/src/x.json")`,
  ],
  'Compose 빌드 입력': [
    'infra/local/compose.yaml',
    `services:\n  auth:\n    build: ../../services\n`,
  ],
  'Compose 긴 빌드 설정': [
    'infra/local/compose.yaml',
    `services:\n  auth:\n    build:\n      context: ../..\n`,
  ],
}
for (const [name, [file, content]] of Object.entries(blocked))
  test(`막는다: ${name}`, () =>
    assert.notEqual(violations(file, content).length, 0))

test('막는다: 폴더 밖 심볼릭 링크', () =>
  assert.equal(
    violations('services/auth/shared', '../analysis/src', true).length,
    1
  ))

const allowed = {
  '자기 폴더 import': ['services/web/src/a/b.ts', `import { x } from '../c'`],
  '테스트가 약속서를 읽기': [
    'services/web/tests/a.test.ts',
    `import x from '../../../contracts/auth/x.json'`,
  ],
  'Go 테스트가 정답 데이터를 읽기': [
    'services/insight/a_test.go',
    `os.ReadFile("../../contracts/x.json")`,
  ],
  '일반 의존성': [
    'services/web/package.json',
    `{"dependencies":{"next":"15.5.27"}}`,
  ],
  'Compose 자기 폴더': [
    'infra/local/compose.yaml',
    `services:\n  auth:\n    build: ../../services/auth\n`,
  ],
  'Compose PostgreSQL 이미지': [
    'infra/local/compose.yaml',
    `services:\n  postgres:\n    build: ../postgres\n`,
  ],
}
for (const [name, [file, content]] of Object.entries(allowed))
  test(`허용한다: ${name}`, () =>
    assert.deepEqual(violations(file, content), []))

const folder = 'services/insight/migrations'
const before = { [`${folder}/V1__a.sql`]: '1', [`${folder}/V2__b.sql`]: '2' }
const migrations = [
  ['새 번호 추가', { ...before, [`${folder}/V3__c.sql`]: '3' }, 0],
  ['내용 수정', { ...before, [`${folder}/V1__a.sql`]: 'x' }, 1],
  ['삭제', { [`${folder}/V2__b.sql`]: '2' }, 1],
  [
    '이름 변경',
    { [`${folder}/V1__a.sql`]: '1', [`${folder}/V2__z.sql`]: '2' },
    2,
  ],
  ['밑줄 하나', { ...before, [`${folder}/V3_c.sql`]: '3' }, 1],
  [
    '같은 번호',
    { ...before, [`${folder}/V3__c.sql`]: '3', [`${folder}/V3__d.sql`]: '4' },
    1,
  ],
  [
    '서비스의 DB 폴더가 아니면 제외',
    { ...before, 'services/web/migrations/0001.sql': 'x' },
    0,
  ],
]
for (const [name, after, count] of migrations)
  test(`DB 변경 파일: ${name}`, () =>
    assert.equal(findProblems(before, after).length, count))
