#!/usr/bin/env node
import { execSync } from 'node:child_process'
import { createHash } from 'node:crypto'
import { mkdir, mkdtemp, readFile, rm, writeFile } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'

const scriptDir = dirname(fileURLToPath(import.meta.url))
const resourcesRoot = join(scriptDir, '..', 'resources')
const POSTGRES_HOSTS_PATCH_MARKER = 'mounted_hosts'
const POSTGRES_BACKUP_OVERLAY = join(scriptDir, 'overlays', 'chroot-pg', 'bin', 'chroot-pg-backup')
const POSTGRES_PATCH_SCRIPT = join(scriptDir, 'patch-postgres-bundle.py')

// 升级上游发行包时只改这里的 tag。资产名里的版本段就是 tag（带 v 前缀）。
const COMPONENTS = [
  { name: 'mysql', repo: 'Ray-D-Song/chroot-mysql', tag: 'v0.1.16', label: 'MySQL' },
  { name: 'postgres', repo: 'Ray-D-Song/chroot-pg', tag: 'v0.1.9', label: 'PostgreSQL' },
  { name: 'redis', repo: 'Ray-D-Song/chroot-redis', tag: 'v0.1.5', label: 'Redis' },
  { name: 'nginx', repo: 'Ray-D-Song/chroot-nginx', tag: 'v0.1.0', label: 'Nginx' },
  { name: 'rabbitmq', repo: 'Ray-D-Song/chroot-rabbitmq', tag: 'v0.1.2', label: 'RabbitMQ' },
]

// nginx.org 只发布 PGP 签名，没有 SHA256SUMS，所以校验值写死在这里；
// 升级版本时同步替换 url 与 sha256（sha256sum nginx-<version>.zip）。
const WINDOWS_BUNDLES = [
  {
    name: 'nginx',
    label: 'Nginx（Windows）',
    url: 'https://nginx.org/download/nginx-1.30.4.zip',
    sha256: '159294214d403f34f0bb4ae598801ab1f6a0d8c8da707f8f08748e294a222a01',
  },
  {
    name: 'postgres-client',
    label: 'PostgreSQL 17 客户端（Windows）',
    url: 'https://get.enterprisedb.com/postgresql/postgresql-17.11-1-windows-x64-binaries.zip',
    sha256: '6eabdf00d2893713b75db4336a23c3fdf505f056e217ec6e2e95d901750cfea3',
  },
]

const BUNDLE_SUFFIX = '-linux-amd64.tar.gz'
const CHECKSUM_ASSET = 'SHA256SUMS'

function parseArgs() {
  const options = { only: null, force: false, tags: {} }
  for (const arg of process.argv.slice(2)) {
    if (arg === '--force') {
      options.force = true
    } else if (arg.startsWith('--only=')) {
      options.only = arg.slice('--only='.length)
    } else if (arg.startsWith('--mysql-tag=')) {
      options.tags.mysql = arg.slice('--mysql-tag='.length)
    } else if (arg.startsWith('--pg-tag=')) {
      options.tags.postgres = arg.slice('--pg-tag='.length)
    } else if (arg.startsWith('--redis-tag=')) {
      options.tags.redis = arg.slice('--redis-tag='.length)
    } else if (arg.startsWith('--nginx-tag=')) {
      options.tags.nginx = arg.slice('--nginx-tag='.length)
    } else if (arg.startsWith('--rabbitmq-tag=')) {
      options.tags.rabbitmq = arg.slice('--rabbitmq-tag='.length)
    } else {
      throw new Error(`未知参数: ${arg}`)
    }
  }
  return options
}

async function fetchWithRetry(url, options, description) {
  let response
  for (let attempt = 0; attempt < 4; attempt += 1) {
    response = await fetch(url, options)
    if (response.ok) return response
    if (response.status < 500 || attempt === 3) break
    await new Promise(resolve => setTimeout(resolve, 1000 * (attempt + 1)))
  }
  throw new Error(`${description} ${url} 返回 ${response.status} ${response.statusText}`)
}

async function githubJson(url) {
  const headers = { Accept: 'application/vnd.github+json', 'User-Agent': 'jarmaster-fetch-db-res' }
  if (process.env.GITHUB_TOKEN) headers.Authorization = `Bearer ${process.env.GITHUB_TOKEN}`
  const response = await fetchWithRetry(url, { headers }, 'GitHub API 请求失败:')
  return response.json()
}

async function download(url) {
  const headers = { Accept: 'application/octet-stream', 'User-Agent': 'jarmaster-fetch-db-res' }
  if (process.env.GITHUB_TOKEN) headers.Authorization = `Bearer ${process.env.GITHUB_TOKEN}`
  const response = await fetchWithRetry(url, { headers, redirect: 'follow' }, '下载失败:')
  return Buffer.from(await response.arrayBuffer())
}

// downloadPlain fetches from outside GitHub, so it must not leak GITHUB_TOKEN.
async function downloadPlain(url) {
  const response = await fetch(url, { headers: { 'User-Agent': 'jarmaster-fetch-db-res' }, redirect: 'follow' })
  if (!response.ok) {
    throw new Error(`下载 ${url} 失败: ${response.status} ${response.statusText}`)
  }
  return Buffer.from(await response.arrayBuffer())
}

function sha256(buffer) {
  return createHash('sha256').update(buffer).digest('hex')
}

// SHA256SUMS 是 sha256sum 的输出格式：<hex>␣␣<file>
function expectedDigest(checksums, fileName) {
  for (const line of checksums.split('\n')) {
    const match = line.trim().match(/^([0-9a-f]{64})\s+\*?(.+)$/)
    if (match && match[2] === fileName) return match[1]
  }
  throw new Error(`${CHECKSUM_ASSET} 中缺少 ${fileName} 的校验值`)
}

async function alreadyValid(destination, digest) {
  try {
    return sha256(await readFile(destination)) === digest
  } catch {
    return false
  }
}

function backupScriptMember(bundlePath) {
  const listing = execSync(`tar -tzf ${JSON.stringify(bundlePath)}`, { encoding: 'utf8' })
  const member = listing.split('\n').find(line => line.endsWith('/bin/chroot-pg-backup'))
  if (!member) throw new Error('PostgreSQL 安装包缺少 bin/chroot-pg-backup')
  return member.replace(/\/$/, '')
}

async function postgresBundleHasHostsPatch(destination) {
  try {
    const member = backupScriptMember(destination)
    const script = execSync(`tar -xOf ${JSON.stringify(destination)} ${JSON.stringify(member)}`, {
      encoding: 'utf8',
    })
    return script.includes(POSTGRES_HOSTS_PATCH_MARKER)
  } catch {
    return false
  }
}

async function patchPostgresBundle(data) {
  const workDir = await mkdtemp(join(tmpdir(), 'chroot-pg-patch-'))
  const inputPath = join(workDir, 'input.tar.gz')
  const outputPath = join(workDir, 'output.tar.gz')
  try {
    await writeFile(inputPath, data)
    execSync(
      `python3 ${JSON.stringify(POSTGRES_PATCH_SCRIPT)} ${JSON.stringify(inputPath)} ${JSON.stringify(outputPath)} ${JSON.stringify(POSTGRES_BACKUP_OVERLAY)}`,
      { stdio: 'pipe' },
    )
    return readFile(outputPath)
  } finally {
    await rm(workDir, { recursive: true, force: true })
  }
}

async function fetchComponent(component, options) {
  const tag = options.tags[component.name] ?? component.tag
  const release = await githubJson(`https://api.github.com/repos/${component.repo}/releases/tags/${tag}`)
  const bundle = release.assets.find(asset => asset.name.endsWith(BUNDLE_SUFFIX))
  const checksum = release.assets.find(asset => asset.name === CHECKSUM_ASSET)
  if (!bundle) throw new Error(`${component.repo} ${tag} 没有以 ${BUNDLE_SUFFIX} 结尾的资产`)
  if (!checksum) throw new Error(`${component.repo} ${tag} 缺少 ${CHECKSUM_ASSET} 资产`)

  const digest = expectedDigest((await download(checksum.browser_download_url)).toString('utf8'), bundle.name)
  const destination = join(resourcesRoot, component.name, 'linux-amd64.tar.gz')
  const needsPostgresHostsPatch = component.name === 'postgres'
  if (
    !options.force &&
    (!needsPostgresHostsPatch
      ? await alreadyValid(destination, digest)
      : await postgresBundleHasHostsPatch(destination))
  ) {
    console.log(`${component.label}: ${destination} 已是 ${tag} 且${needsPostgresHostsPatch ? '包含远程 hosts 补丁' : '校验通过'}，跳过下载。`)
    return
  }

  console.log(`${component.label}: 下载 ${bundle.name}（${(bundle.size / 1024 / 1024).toFixed(0)} MB）...`)
  let data = await download(bundle.browser_download_url)
  const actual = sha256(data)
  if (actual !== digest) {
    throw new Error(`${bundle.name} 校验失败：期望 ${digest}，实际 ${actual}`)
  }
  if (needsPostgresHostsPatch) {
    console.log(`${component.label}: 应用远程备份 /etc/hosts bind-mount 补丁...`)
    data = await patchPostgresBundle(data)
  }
  await mkdir(dirname(destination), { recursive: true })
  await writeFile(destination, data)
  console.log(`${component.label}: 已写入 ${destination}（${tag}${needsPostgresHostsPatch ? '，含 hosts 补丁' : ''}）`)
}

async function fetchWindowsBundle(bundle, options) {
  const destination = join(resourcesRoot, bundle.name, 'windows-amd64.zip')
  if (!options.force && (await alreadyValid(destination, bundle.sha256))) {
    console.log(`${bundle.label}: ${destination} 已存在且校验通过，跳过下载。`)
    return
  }

  console.log(`${bundle.label}: 下载 ${bundle.url} ...`)
  const data = await downloadPlain(bundle.url)
  const actual = sha256(data)
  if (actual !== bundle.sha256) {
    throw new Error(`${bundle.url} 校验失败：期望 ${bundle.sha256}，实际 ${actual}`)
  }
  await mkdir(dirname(destination), { recursive: true })
  await writeFile(destination, data)
  console.log(`${bundle.label}: 已写入 ${destination}（sha256 校验通过）`)
}

async function main() {
  const options = parseArgs()
  const byName = source => (options.only ? source.filter(item => item.name === options.only) : source)
  const targets = byName(COMPONENTS)
  const windowsTargets = byName(WINDOWS_BUNDLES)
  if (targets.length === 0 && windowsTargets.length === 0) {
    throw new Error(`--only 只能取 ${[...COMPONENTS, ...WINDOWS_BUNDLES].map(c => c.name).join(' 或 ')}`)
  }
  for (const component of targets) {
    await fetchComponent(component, options)
  }
  for (const bundle of windowsTargets) {
    await fetchWindowsBundle(bundle, options)
  }
}

main().catch(error => {
  console.error(`获取 chroot 安装包失败: ${error.message}`)
  process.exit(1)
})
