// 이미지 버전 파일(deploy/overlays/prod/images/)을 읽고 고친다(ADR-0025).
//   node .github/checks/images.mjs scope <합칠 브랜치> <PR 브랜치> <비교할 커밋>   all 또는 images를 쓴다
//   node .github/checks/images.mjs changed                                       이미지를 새로 만들 서비스의 JSON 목록
//   node .github/checks/images.mjs set <커밋> <서비스...>                         버전을 바꾼다
//   node .github/checks/images.mjs folder <서비스>                                이미지를 만드는 폴더
//   node .github/checks/images.mjs list                                          떠 있어야 하는 이미지 목록
import { execFileSync } from 'node:child_process'
import { readFileSync, writeFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'

const FOLDER = 'deploy/overlays/prod/images/'
const FILE = `${FOLDER}kustomization.yaml`
const ENTRY =
  /- name: stock-insight\/([a-z-]+)\n\s+newName: (\S+)\n\s+newTag: '?([\w.-]+)'?/g

/** 이미지를 만드는 폴더. 우리 서비스가 아닌 것은 백업 도구를 더한 PostgreSQL뿐이다. */
export function folderOf(service) {
  return service === 'postgres' ? 'infra/postgres' : `services/${service}`
}

/** 아직 배포하지 않은 이미지를 더하기만 했는지. 있던 것은 그대로여야 한다. */
export function onlyAdded(before, after) {
  const old = new Map(before.map(image => [image.service, image]))
  return (
    before.every(({ service }) => after.some(i => i.service === service)) &&
    after.every(({ service, image, tag }) =>
      old.has(service)
        ? old.get(service).image === image && old.get(service).tag === tag
        : tag === 'none'
    )
  )
}

/** 이미지 버전 파일의 `{ service, image, tag }` 목록 */
export function readImages(text) {
  return [...text.matchAll(ENTRY)].map(([, service, image, tag]) => ({
    service,
    image,
    tag,
  }))
}

/** 서비스들의 버전만 바꾼 글을 돌려준다. */
export function setImages(text, tag, services) {
  if (!/^[0-9a-f]{40}$/.test(tag)) throw new Error(`커밋 해시가 아니다: ${tag}`)
  const known = readImages(text).map(image => image.service)
  for (const service of services)
    if (!known.includes(service)) throw new Error(`없는 서비스다: ${service}`)
  return text.replace(ENTRY, (entry, service) =>
    // 숫자로만 된 해시는 따옴표가 없으면 YAML이 숫자로 읽는다.
    services.includes(service)
      ? entry.replace(/newTag: .*$/, () => `newTag: '${tag}'`)
      : entry
  )
}

/**
 * PR에서 무엇을 검사할지 정한다. 이미지 버전만 바꾼 prod PR은 images, 나머지는 all이다.
 * 이미지 버전은 prod로 가는 자동 PR과 그것을 되돌리는 PR만 고칠 수 있다. 새 이미지를 더하는 것(added)은 된다.
 */
export function scopeOf({ base, head, changed, added = false }) {
  const images = changed.filter(file => file.startsWith(FOLDER))
  if (base === 'prod' && head !== 'dev') {
    if (images.length && images.length === changed.length) return 'images'
    throw new Error('prod에는 dev와 이미지 버전만 바꾼 PR만 합친다')
  }
  if (images.length && !added)
    throw new Error(`이미지 버전은 prod의 자동 PR만 고친다: ${images}`)
  return 'all'
}

/** 떠 있는 버전 뒤로 폴더가 바뀐 서비스. 문서만 바뀐 것은 뺀다. */
export function changedServices(images, git) {
  return images
    .filter(({ service, tag }) => {
      if (!git('cat-file', '-t', tag).ok) return true
      const folder = folderOf(service)
      const docs = `:(exclude,glob)${folder}/**/*.md`
      return !git('diff', '--quiet', tag, 'HEAD', '--', folder, docs).ok
    })
    .map(image => image.service)
}

function runGit(...args) {
  try {
    execFileSync('git', args, { stdio: 'ignore' })
    return { ok: true }
  } catch (error) {
    // diff --quiet는 다르면 1, cat-file은 없는 커밋이면 128로 끝난다.
    if (error.status === undefined || error.status === null) throw error
    return { ok: false }
  }
}

function main([command, ...args]) {
  const text = () => readFileSync(FILE, 'utf8')
  if (command === 'scope') {
    const [base, head, commit] = args
    const diff = execFileSync(
      'git',
      ['diff', '--name-only', '--no-renames', '-z', commit, 'HEAD'],
      { encoding: 'utf8', maxBuffer: 1 << 26 }
    )
    const changed = diff.split('\0').filter(Boolean)
    const before = execFileSync('git', ['show', `${commit}:${FILE}`], {
      encoding: 'utf8',
    })
    const added = onlyAdded(readImages(before), readImages(text()))
    return scopeOf({ base, head, changed, added })
  }
  if (command === 'changed')
    return JSON.stringify(changedServices(readImages(text()), runGit))
  if (command === 'folder') return folderOf(args[0])
  if (command === 'list')
    return readImages(text())
      .map(({ image, tag }) => `${image}:${tag}`)
      .join('\n')
  if (command === 'set') {
    writeFileSync(FILE, setImages(text(), args[0], args.slice(1)))
    return `${args.slice(1).join(', ')} → ${args[0]}`
  }
  throw new Error('scope, changed, set, folder, list 가운데 하나를 적는다')
}

if (process.argv[1] === fileURLToPath(import.meta.url))
  console.log(main(process.argv.slice(2)))
