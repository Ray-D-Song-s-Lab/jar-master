#!/usr/bin/env node
/**
 * Downloads Percona XtraBackup for Linux amd64 into resources/percona-xtrabackup/.
 * Default: Percona XtraBackup 8.4.0-2 minimal tarball.
 *
 * Usage:
 *   node scripts/fetch-xtrabackup-res.mjs [--force]
 */
import { createHash } from 'node:crypto'
import { mkdir, writeFile } from 'node:fs/promises'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'

const scriptDir = dirname(fileURLToPath(import.meta.url))
const destDir = join(scriptDir, '..', 'resources', 'percona-xtrabackup')
const destFile = join(destDir, 'linux-amd64.tar.gz')

// Upgrade when bumping MySQL / PXB; verify sha256 from Percona release page.
const BUNDLE = {
  label: 'Percona XtraBackup 8.4',
  url: 'https://downloads.percona.com/downloads/Percona-XtraBackup-LATEST/Percona-XtraBackup-8.4.0-2/binary/tarball/percona-xtrabackup-8.4.0-2-Linux-x86_64.glibc2.17-minimal.tar.gz',
  sha256: '0000000000000000000000000000000000000000000000000000000000000000',
}

function parseArgs() {
  return { force: process.argv.includes('--force') }
}

async function download(url) {
  const response = await fetch(url, { headers: { 'User-Agent': 'jarmaster-fetch-xtrabackup' }, redirect: 'follow' })
  if (!response.ok) {
    throw new Error(`下载失败 ${response.status} ${response.statusText}`)
  }
  return Buffer.from(await response.arrayBuffer())
}

async function main() {
  const { force } = parseArgs()
  const { access, constants } = await import('node:fs/promises')
  if (!force) {
    try {
      await access(destFile, constants.F_OK)
      console.log(`已存在 ${destFile}，跳过（使用 --force 覆盖）`)
      return
    } catch {
      // missing
    }
  }
  if (BUNDLE.sha256.startsWith('00000000')) {
    console.warn('警告: scripts/fetch-xtrabackup-res.mjs 中 sha256 占位符未更新；下载后请校验并写入 sha256')
  }
  console.log(`下载 ${BUNDLE.label}…`)
  const data = await download(BUNDLE.url)
  if (!BUNDLE.sha256.startsWith('00000000')) {
    const hash = createHash('sha256').update(data).digest('hex')
    if (hash !== BUNDLE.sha256) {
      throw new Error(`SHA256 不匹配: ${hash}`)
    }
  }
  await mkdir(destDir, { recursive: true })
  await writeFile(destFile, data)
  console.log(`已写入 ${destFile} (${data.length} bytes)`)
}

main().catch(err => {
  console.error(err.message || err)
  process.exit(1)
})
