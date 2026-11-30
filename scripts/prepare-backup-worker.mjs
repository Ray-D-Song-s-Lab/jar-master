#!/usr/bin/env node
import { execFileSync } from 'node:child_process'
import { mkdir, rm } from 'node:fs/promises'
import { dirname, join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

const repoRoot = resolve(dirname(fileURLToPath(import.meta.url)), '..')
const workerRoot = join(repoRoot, 'resources', 'embed', 'backup-worker')
const supportedTargets = new Set(['linux-amd64', 'linux-arm64', 'windows-amd64'])

export function workerBuildOptions(target, outputRoot = workerRoot, tags = '', env = process.env) {
  if (!supportedTargets.has(target)) throw new Error(`不支持的 backup-worker 目标平台: ${target}`)
  const [goos, goarch] = target.split('-')
  const output = join(outputRoot, target, `backup-worker${goos === 'windows' ? '.exe' : ''}`)
  return {
    output,
    args: ['build', ...(tags ? ['-tags', tags] : []), '-o', output, './cmd/backup-worker'],
    options: { cwd: repoRoot, env: { ...env, GOOS: goos, GOARCH: goarch, CGO_ENABLED: '0' }, stdio: 'inherit' },
  }
}

export async function prepareBackupWorker(target, tags = '') {
  const build = workerBuildOptions(target, workerRoot, tags)
  // Never reuse a worker from a previous platform or a failed build.
  await rm(workerRoot, { recursive: true, force: true })
  await mkdir(dirname(build.output), { recursive: true })
  execFileSync('go', build.args, build.options)
  console.log(`已准备 ${target} 的内嵌 backup-worker: ${build.output}`)
}

if (process.argv[1] && fileURLToPath(import.meta.url) === resolve(process.argv[1])) {
  const target = process.argv.find(arg => arg.startsWith('--target='))?.slice('--target='.length)
  const tags = process.argv.find(arg => arg.startsWith('--tags='))?.slice('--tags='.length) ?? ''
  prepareBackupWorker(target, tags).catch(error => {
    console.error(`准备内嵌 backup-worker 失败: ${error.message}`)
    process.exit(1)
  })
}
