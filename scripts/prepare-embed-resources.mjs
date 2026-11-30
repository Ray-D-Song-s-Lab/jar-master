#!/usr/bin/env node
import { cp, mkdir, readFile, readdir, rm, stat, writeFile } from 'node:fs/promises'
import { dirname, join, relative, resolve, sep } from 'node:path'
import { fileURLToPath } from 'node:url'
import { execFileSync } from 'node:child_process'
import { prepareBackupWorker } from './prepare-backup-worker.mjs'

const scriptDir = dirname(fileURLToPath(import.meta.url))
const repoRoot = join(scriptDir, '..')
const resourcesRoot = join(repoRoot, 'resources')
const embedRoot = join(resourcesRoot, 'embed')
const supportedTargets = new Set(['linux-amd64', 'linux-arm64', 'windows-amd64'])
const passwordSections = new Set(['redis', 'mysql', 'postgres', 'rabbitmq'])

export function defaultPasswordFromEnv(env = process.env) {
  const password = env.DEFAULT_PWD
  if (!password) throw new Error('缺少 DEFAULT_PWD；构建发行包必须提供组件默认密码')
  if (password.length < 8 || password.length > 64) {
    throw new Error('DEFAULT_PWD 长度必须在 8 到 64 个字符之间')
  }
  for (const character of password) {
    if (character < '!' || character > '~') {
      throw new Error('DEFAULT_PWD 只能包含可打印的 ASCII 字符，且不能含空格')
    }
    if (['"', "'", '\\', '`', '#'].includes(character)) {
      throw new Error('DEFAULT_PWD 不能包含引号、反斜杠、反引号或 #')
    }
  }
  return password
}

export function injectDefaultPassword(applicationYml, password) {
  if (!password) return applicationYml

  let currentSection = ''
  const updatedSections = new Set()
  const lines = applicationYml.split('\n').map(line => {
    const section = /^([a-z][a-z0-9]*):\s*(?:#.*)?\s*$/.exec(line)
    if (section) {
      currentSection = section[1]
      return line
    }
    if (passwordSections.has(currentSection) && /^\s{2}password:\s*/.test(line)) {
      updatedSections.add(currentSection)
      return `  password: ${JSON.stringify(password)}`
    }
    return line
  })
  if (updatedSections.size !== passwordSections.size) {
    throw new Error('application.yml 缺少 Redis、RabbitMQ、MySQL 或 PostgreSQL 的 password 配置项')
  }
  return lines.join('\n')
}

function targetFromArgs() {
  const targetArg = process.argv.find(arg => arg.startsWith('--target='))
  if (!targetArg) {
    throw new Error('缺少 --target=<GOOS-GOARCH> 参数')
  }
  return targetArg.slice('--target='.length)
}

async function exists(path) {
  try {
    await stat(path)
    return true
  } catch {
    return false
  }
}

async function copyCommonResources(source, destination) {
  const entries = await readdir(source, { withFileTypes: true })
  for (const entry of entries) {
    const sourcePath = join(source, entry.name)
    const destinationPath = join(destination, entry.name)
    const sourceRelativePath = relative(resourcesRoot, sourcePath).split(sep).join('/')

    // embed 是本脚本的输出目录；任何平台 zip 都由下方按 target 单独复制。
    if (sourceRelativePath === 'embed' || entry.name.endsWith('.zip') || entry.name.endsWith('.tar.gz') || entry.name.includes('Zone.Identifier')) {
      continue
    }
    if (entry.isDirectory()) {
      await mkdir(destinationPath, { recursive: true })
      await copyCommonResources(sourcePath, destinationPath)
      continue
    }
    await cp(sourcePath, destinationPath)
  }
}

async function copyTargetBundle(component, target, extension = 'zip') {
  const source = join(resourcesRoot, component, `${target}.${extension}`)
  if (!(await exists(source))) {
    throw new Error(
      `缺少 ${component} 的 ${target}.${extension}：${source}。请先准备该目标平台的安装包后再构建。`,
    )
  }
  const destinationDir = join(embedRoot, component)
  await mkdir(destinationDir, { recursive: true })
  await cp(source, join(destinationDir, `${target}.${extension}`))
}

async function injectDefaultPasswordIntoEmbeddedConfig() {
  const password = defaultPasswordFromEnv()
  if (!password) return
  const applicationPath = join(embedRoot, 'application.yml')
  const applicationYml = await readFile(applicationPath, 'utf8')
  await writeFile(applicationPath, injectDefaultPassword(applicationYml, password))
}

// chroot 发行包体积很大（数据库各约 150 MB，Redis 约 65 MB，Nginx 约 55 MB），不是所有构建都需要。
// 缺失时跳过而不是让构建失败，由 `task fetch-db-res` 按需准备。
async function copyOptionalTargetBundle(component, target, extension) {
  const source = join(resourcesRoot, component, `${target}.${extension}`)
  if (!(await exists(source))) {
    console.log(`跳过 ${component}：未找到 ${source}，该构建不含 ${component} 自动安装包。`)
    return
  }
  await copyTargetBundle(component, target, extension)
}

async function main() {
  const target = targetFromArgs()
  if (!supportedTargets.has(target)) {
    console.log(`目标 ${target} 不支持自动安装组件，将仅嵌入通用资源。`)
  }

  await rm(embedRoot, { recursive: true, force: true })
  await mkdir(embedRoot, { recursive: true })
  // 资源校验失败时也保留可匹配的 go:embed 占位文件。
  await writeFile(join(embedRoot, '.keep'), '')
  await copyCommonResources(resourcesRoot, embedRoot)
  await injectDefaultPasswordIntoEmbeddedConfig()

  if (target === 'windows-amd64') {
    await copyTargetBundle('rabbitmq', target)
    await copyTargetBundle('mysql-client', target)
    await copyTargetBundle('postgres-client', target)
  }
  // Windows 用 msys2 构建的 zip，Linux 用 chroot 发行包，linux-arm64 没有可用包。
  if (target === 'windows-amd64') {
    await copyTargetBundle('redis', target)
    // nginx.org 官方 Windows 包只有 2.7 MB，缺失时跳过而不是让构建失败。
    await copyOptionalTargetBundle('nginx', target, 'zip')
  } else if (target === 'linux-arm64') {
    console.log('linux-arm64 不含 Redis / Nginx 安装包；chroot 发行包只构建 amd64，请连接外部服务。')
  }
  if (target === 'linux-amd64') {
    const selinuxDir = join(embedRoot, 'selinux')
    await mkdir(selinuxDir, { recursive: true })
    execFileSync('zig', [
      'cc', '-target', 'x86_64-linux-gnu.2.17', '-std=gnu11', '-D_GNU_SOURCE',
      '-Os', '-Wall', '-Wextra', '-Werror',
      '-o', join(selinuxDir, 'jarmaster-selinux'),
      join(scriptDir, 'selinux', 'jarmaster-selinux.c'), '-ldl',
    ], { stdio: 'inherit' })
    // chroot 发行包只有 amd64 版本，其他目标平台不提供这些组件的自动安装。
    await copyOptionalTargetBundle('redis', target, 'tar.gz')
    await copyOptionalTargetBundle('mysql', target, 'tar.gz')
    await copyOptionalTargetBundle('postgres', target, 'tar.gz')
    await copyOptionalTargetBundle('nginx', target, 'tar.gz')
    await copyTargetBundle('rabbitmq', target, 'tar.gz')
  }
  if (target === 'linux-amd64' || target === 'windows-amd64') {
    const jreDir = join(embedRoot, 'jre')
    await mkdir(jreDir, { recursive: true })
    for (const version of ['8', '17']) {
      const file = `jre-${version}-${target}.tar.gz`
      const source = join(resourcesRoot, 'jre', file)
      if (!(await exists(source))) throw new Error(`缺少 ${target} 的内置 JRE ${version} 安装包: ${source}`)
      await cp(source, join(jreDir, file))
    }
  } else if (target === 'linux-arm64') {
    console.log('linux-arm64 不含内置 JRE；部署 Java 应用时请配置外部 Java 路径或 JAVA_HOME。')
  }
  if (supportedTargets.has(target)) await prepareBackupWorker(target)
  console.log(`已准备 ${target} 的嵌入资源: ${embedRoot}`)
}

if (process.argv[1] && fileURLToPath(import.meta.url) === resolve(process.argv[1])) {
  main().catch(error => {
    console.error(`准备嵌入资源失败: ${error.message}`)
    process.exit(1)
  })
}
