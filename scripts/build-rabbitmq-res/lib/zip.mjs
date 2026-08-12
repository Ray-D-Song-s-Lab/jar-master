import AdmZip from 'adm-zip'
import { execSync } from 'node:child_process'
import { readdir, stat } from 'node:fs/promises'
import { join } from 'node:path'

export function zipDirectory(sourceDir, zipPath) {
  try {
    zipDirectoryNative(sourceDir, zipPath)
  } catch (err) {
    if (err?.status === 127 || err?.code === 'ENOENT') {
      // zip CLI missing (e.g. old Podman image) — adm-zip works once Erlang tree has no broken symlinks
      const zip = new AdmZip()
      zip.addLocalFolder(sourceDir)
      zip.writeZip(zipPath)
      return
    }
    throw err
  }
}

/** Prefer system zip when available (handles symlinks). */
export function zipDirectoryNative(sourceDir, zipPath) {
  execSync(`zip -r -y "${zipPath}" .`, { cwd: sourceDir, stdio: 'inherit' })
}

export async function addDirToZip(zip, dir, base = dir) {
  const entries = await readdir(dir, { withFileTypes: true })
  for (const entry of entries) {
    const full = join(dir, entry.name)
    const rel = full.slice(base.length + 1).replaceAll('\\', '/')
    if (entry.isDirectory()) {
      await addDirToZip(zip, full, base)
    } else {
      zip.addLocalFile(full, rel.includes('/') ? rel.slice(0, rel.lastIndexOf('/')) : '')
    }
  }
}

export async function dirSize(dir) {
  let total = 0
  const entries = await readdir(dir, { withFileTypes: true })
  for (const entry of entries) {
    const full = join(dir, entry.name)
    if (entry.isDirectory()) {
      total += await dirSize(full)
    } else {
      total += (await stat(full)).size
    }
  }
  return total
}
