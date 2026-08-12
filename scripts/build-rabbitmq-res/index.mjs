#!/usr/bin/env node
import { buildLinux } from './lib/build-linux.mjs'
import { buildWindows } from './lib/build-windows.mjs'

const args = new Set(process.argv.slice(2))

async function main() {
  const all = args.has('--all') || args.size === 0
  if (all || args.has('--windows')) {
    await buildWindows()
  }
  if (all || args.has('--linux-amd64')) {
    await buildLinux('linux-amd64')
  }
  if (all || args.has('--linux-arm64')) {
    await buildLinux('linux-arm64')
  }
  if (args.has('--linux')) {
    await buildLinux('linux-amd64')
    await buildLinux('linux-arm64')
  }
}

main().catch(err => {
  console.error(err)
  process.exit(1)
})
