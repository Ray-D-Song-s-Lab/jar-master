#!/usr/bin/env node
import { createHash } from 'node:crypto'
import { mkdir, readFile, writeFile } from 'node:fs/promises'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'

const root = join(dirname(fileURLToPath(import.meta.url)), '..')
const lock = JSON.parse(await readFile(join(root, 'resources.lock.json'), 'utf8'))
const digest = data => createHash('sha256').update(data).digest('hex')
for (const [name, destination, expected, tag = lock.tag] of lock.assets) {
  const base = `https://github.com/${lock.repository}/releases/download/${tag}`
  const output = join(root, destination)
  try { if (digest(await readFile(output)) === expected) { console.log(`${name}: 已校验，跳过`); continue } } catch {}
  const response = await fetch(`${base}/${name}`, { redirect: 'follow' })
  if (!response.ok) throw new Error(`${name}: 下载失败 (${response.status})`)
  const data = Buffer.from(await response.arrayBuffer())
  if (digest(data) !== expected) throw new Error(`${name}: SHA-256 校验失败`)
  await mkdir(dirname(output), { recursive: true }); await writeFile(output, data)
  console.log(`${name}: 已下载并校验`)
}
