import AdmZip from 'adm-zip'
import { cp, mkdir, mkdtemp, readdir, rm } from 'node:fs/promises'
import { join, dirname } from 'node:path'
import { tmpdir } from 'node:os'
import { fileURLToPath } from 'node:url'
import { readFile } from 'node:fs/promises'
import { downloadFile } from './download.mjs'
import { zipDirectory } from './zip.mjs'
import { ensurePluginInRepo } from './build-linux.mjs'

const __dirname = dirname(fileURLToPath(import.meta.url))
const scriptRoot = join(__dirname, '..')
const repoRoot = join(scriptRoot, '..', '..')

function resourcesDir() {
  return join(repoRoot, 'resources', 'rabbitmq')
}

async function loadManifest() {
  const raw = await readFile(join(scriptRoot, 'manifest.json'), 'utf8')
  return JSON.parse(raw)
}

async function findServerDir(root) {
  const entries = await readdir(root, { withFileTypes: true })
  for (const e of entries) {
    if (e.isDirectory() && e.name.startsWith('rabbitmq_server-')) {
      return join(root, e.name)
    }
  }
  throw new Error('rabbitmq_server-* directory not found in windows zip')
}

export async function buildWindows() {
  await ensurePluginInRepo()
  const m = await loadManifest()
  const work = await mkdtemp(join(tmpdir(), 'jarmanage-rmq-win-'))
  try {
    const dl = join(work, 'dl')
    await mkdir(dl, { recursive: true })
    const winZip = join(dl, 'rabbitmq-windows.zip')
    const erlangZip = join(dl, 'erlang-windows.zip')
    console.log('[windows-amd64] downloading official windows zip...')
    await downloadFile(m.windows.zipUrl, winZip)
    console.log('[windows-amd64] downloading Erlang/OTP runtime...')
    await downloadFile(m.windows.erlangZipUrl, erlangZip)

    const extractDir = join(work, 'extract')
    await mkdir(extractDir, { recursive: true })
    const zip = new AdmZip(winZip)
    zip.extractAllTo(extractDir, true)

    const serverDir = await findServerDir(extractDir)
    const erlangExtractDir = join(work, 'erlang-extract')
    await mkdir(erlangExtractDir, { recursive: true })
    const erlangArchive = new AdmZip(erlangZip)
    erlangArchive.extractAllTo(erlangExtractDir, true)
    const staging = join(work, 'staging')
    await mkdir(staging, { recursive: true })
    await cp(serverDir, join(staging, 'rabbitmq_server-' + m.rabbitmqVersion), { recursive: true })
    await cp(erlangExtractDir, join(staging, 'erlang'), { recursive: true })

    const pluginStaging = join(staging, 'plugins')
    await mkdir(pluginStaging, { recursive: true })
    await cp(join(resourcesDir(), 'plugins', m.pluginFile), join(pluginStaging, m.pluginFile))

    const out = join(resourcesDir(), 'windows-amd64.zip')
    await mkdir(resourcesDir(), { recursive: true })
    console.log(`[windows-amd64] writing ${out}`)
    zipDirectory(staging, out)
    console.log('[windows-amd64] done')
  } finally {
    await rm(work, { recursive: true, force: true })
  }
}
