#!/usr/bin/env node
import { createHash } from 'node:crypto'
import { mkdir, readFile, writeFile } from 'node:fs/promises'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'

const scriptDir = dirname(fileURLToPath(import.meta.url))
const resourcesRoot = join(scriptDir, '..', 'resources')

// 升级上游发行包时只改这里的 tag。资产名里的版本段就是 tag（带 v 前缀）。
const COMPONENTS = [
  { name: 'mysql', repo: 'Ray-D-Song/chroot-mysql', tag: 'v0.1.0', label: 'MySQL' },
  { name: 'postgres', repo: 'Ray-D-Song/chroot-pg', tag: 'v0.1.1', label: 'PostgreSQL' },
  { name: 'redis', repo: 'Ray-D-Song/chroot-redis', tag: 'v0.1.0', label: 'Redis' },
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
    } else {
      throw new Error(`未知参数: ${arg}`)
    }
  }
  return options
}

async function githubJson(url) {
  const headers = { Accept: 'application/vnd.github+json', 'User-Agent': 'jarmaster-fetch-db-res' }
  if (process.env.GITHUB_TOKEN) headers.Authorization = `Bearer ${process.env.GITHUB_TOKEN}`
  const response = await fetch(url, { headers })
  if (!response.ok) {
    throw new Error(`${url} 返回 ${response.status} ${response.statusText}`)
  }
  return response.json()
}

async function download(url) {
  const headers = { Accept: 'application/octet-stream', 'User-Agent': 'jarmaster-fetch-db-res' }
  if (process.env.GITHUB_TOKEN) headers.Authorization = `Bearer ${process.env.GITHUB_TOKEN}`
  const response = await fetch(url, { headers, redirect: 'follow' })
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

async function fetchComponent(component, options) {
  const tag = options.tags[component.name] ?? component.tag
  const release = await githubJson(`https://api.github.com/repos/${component.repo}/releases/tags/${tag}`)
  const bundle = release.assets.find(asset => asset.name.endsWith(BUNDLE_SUFFIX))
  const checksum = release.assets.find(asset => asset.name === CHECKSUM_ASSET)
  if (!bundle) throw new Error(`${component.repo} ${tag} 没有以 ${BUNDLE_SUFFIX} 结尾的资产`)
  if (!checksum) throw new Error(`${component.repo} ${tag} 缺少 ${CHECKSUM_ASSET} 资产`)

  const digest = expectedDigest((await download(checksum.browser_download_url)).toString('utf8'), bundle.name)
  const destination = join(resourcesRoot, component.name, 'linux-amd64.tar.gz')
  if (!options.force && (await alreadyValid(destination, digest))) {
    console.log(`${component.label}: ${destination} 已是 ${tag} 且校验通过，跳过下载。`)
    return
  }

  console.log(`${component.label}: 下载 ${bundle.name}（${(bundle.size / 1024 / 1024).toFixed(0)} MB）...`)
  const data = await download(bundle.browser_download_url)
  const actual = sha256(data)
  if (actual !== digest) {
    throw new Error(`${bundle.name} 校验失败：期望 ${digest}，实际 ${actual}`)
  }
  await mkdir(dirname(destination), { recursive: true })
  await writeFile(destination, data)
  console.log(`${component.label}: 已写入 ${destination}（${tag}，sha256 校验通过）`)
}

async function main() {
  const options = parseArgs()
  const targets = options.only
    ? COMPONENTS.filter(component => component.name === options.only)
    : COMPONENTS
  if (targets.length === 0) {
    throw new Error(`--only 只能取 ${COMPONENTS.map(c => c.name).join(' 或 ')}`)
  }
  for (const component of targets) {
    await fetchComponent(component, options)
  }
}

main().catch(error => {
  console.error(`获取 chroot 安装包失败: ${error.message}`)
  process.exit(1)
})
