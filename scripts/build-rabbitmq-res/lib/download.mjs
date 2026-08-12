import { createHash } from 'node:crypto'
import { createWriteStream } from 'node:fs'
import { mkdir } from 'node:fs/promises'
import { dirname } from 'node:path'
import { pipeline } from 'node:stream/promises'

export async function downloadFile(url, dest) {
  await mkdir(dirname(dest), { recursive: true })
  const res = await fetch(url, { redirect: 'follow' })
  if (!res.ok) {
    throw new Error(`download failed ${url}: ${res.status} ${res.statusText}`)
  }
  await pipeline(res.body, createWriteStream(dest))
  return dest
}

export async function sha256File(path) {
  const hash = createHash('sha256')
  const { createReadStream } = await import('node:fs')
  await new Promise((resolve, reject) => {
    createReadStream(path)
      .on('data', chunk => hash.update(chunk))
      .on('error', reject)
      .on('end', resolve)
  })
  return hash.digest('hex')
}
