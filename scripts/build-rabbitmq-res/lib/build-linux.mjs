import { execSync } from 'node:child_process'
import { cp, mkdir, mkdtemp, rm, stat } from 'node:fs/promises'
import { join, dirname } from 'node:path'
import { tmpdir } from 'node:os'
import { fileURLToPath } from 'node:url'
import { readFile } from 'node:fs/promises'
import { downloadFile } from './download.mjs'
import { zipDirectory } from './zip.mjs'

const __dirname = dirname(fileURLToPath(import.meta.url))
const scriptRoot = join(__dirname, '..')
const repoRoot = join(scriptRoot, '..', '..')

function resourcesDir() {
  return join(repoRoot, 'resources', 'rabbitmq')
}

function outZip(platform) {
  return join(resourcesDir(), `${platform}.zip`)
}

async function loadManifest() {
  const raw = await readFile(join(scriptRoot, 'manifest.json'), 'utf8')
  return JSON.parse(raw)
}

/** Locate OTP root inside rpm2cpio output (usr/lib64/erlang or usr/lib/erlang). */
async function findOTPRoot(rpmExtractDir) {
  const candidates = [
    join(rpmExtractDir, 'usr/lib64/erlang'),
    join(rpmExtractDir, 'usr/lib/erlang'),
  ]
  for (const p of candidates) {
    try {
      await stat(join(p, 'bin', 'erl'))
      return p
    } catch {
      /* try next */
    }
  }
  throw new Error('OTP root not found in Erlang RPM (expected usr/lib64/erlang/bin/erl)')
}

export async function ensurePluginInRepo() {
  const m = await loadManifest()
  const pluginPath = join(resourcesDir(), 'plugins', m.pluginFile)
  try {
    await stat(pluginPath)
  } catch {
    await mkdir(join(resourcesDir(), 'plugins'), { recursive: true })
    console.log('downloading plugin .ez into resources/rabbitmq/plugins/...')
    await downloadFile(m.pluginUrl, pluginPath)
  }
}

export async function buildLinux(platform) {
  await ensurePluginInRepo()
  const m = await loadManifest()
  const cfg = m.linux.platforms[platform]
  if (!cfg) throw new Error(`unknown platform ${platform}`)

  const work = await mkdtemp(join(tmpdir(), 'jarmanage-rmq-'))
  try {
    const dl = join(work, 'dl')
    await mkdir(dl, { recursive: true })

    console.log(`[${platform}] downloading RabbitMQ generic unix...`)
    const rmqTar = join(dl, 'rabbitmq.tar.xz')
    await downloadFile(m.linux.genericUnixUrl, rmqTar)
    execSync(`tar -xJf "${rmqTar}" -C "${work}"`, { stdio: 'inherit' })

    console.log(`[${platform}] downloading Erlang RPM...`)
    const erlangRpm = join(dl, 'erlang.rpm')
    await downloadFile(cfg.erlangRpmUrl, erlangRpm)
    const erlangRaw = join(work, 'erlang-raw')
    await mkdir(erlangRaw, { recursive: true })
    execSync(`rpm2cpio "${erlangRpm}" | (cd "${erlangRaw}" && cpio -idmv 2>/dev/null)`, {
      stdio: 'inherit',
      shell: '/bin/bash',
    })

    const otpRoot = await findOTPRoot(erlangRaw)
    console.log(`[${platform}] OTP root: ${otpRoot}`)

    const staging = join(work, 'staging')
    await mkdir(staging, { recursive: true })
    await cp(join(work, m.linux.genericUnixDir), join(staging, m.linux.genericUnixDir), { recursive: true })
    // Portable layout: erlang/bin/erl ... (no broken usr/bin symlinks from RPM)
    await cp(otpRoot, join(staging, 'erlang'), { recursive: true })

    const pluginStaging = join(staging, 'plugins')
    await mkdir(pluginStaging, { recursive: true })
    await cp(join(resourcesDir(), 'plugins', m.pluginFile), join(pluginStaging, m.pluginFile))

    await mkdir(resourcesDir(), { recursive: true })
    const zipPath = outZip(platform)
    console.log(`[${platform}] writing ${zipPath}`)
    zipDirectory(staging, zipPath)
    console.log(`[${platform}] done`)
  } finally {
    await rm(work, { recursive: true, force: true })
  }
}
