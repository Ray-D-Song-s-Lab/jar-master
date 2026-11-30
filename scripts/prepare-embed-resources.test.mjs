import assert from 'node:assert/strict'
import test from 'node:test'
import { join } from 'node:path'
import { workerBuildOptions } from './prepare-backup-worker.mjs'
import { defaultPasswordFromEnv, injectDefaultPassword } from './prepare-embed-resources.mjs'

const applicationYml = `jarmaster:
  password: admin-password
redis:
  password:
mysql:
  password:
postgres:
  password:
rabbitmq:
  password:
`

test('DEFAULT_PWD injection updates only component passwords', () => {
  const updated = injectDefaultPassword(applicationYml, defaultPasswordFromEnv({ DEFAULT_PWD: 'DefaultPwd1!' }))
  assert.match(updated, /jarmaster:\n  password: admin-password/)
  assert.equal((updated.match(/password: "DefaultPwd1!"/g) ?? []).length, 4)
})

test('missing DEFAULT_PWD rejects the build', () => {
  assert.throws(() => defaultPasswordFromEnv({}), /缺少 DEFAULT_PWD/)
})

test('DEFAULT_PWD rejects values unsupported by component installers', () => {
  for (const password of ['short7', 'has space00', "quote'value", 'hash#value', 'back\\slash']) {
    assert.throws(() => defaultPasswordFromEnv({ DEFAULT_PWD: password }))
  }
})

test('embedded worker target overrides host environment and does not build main', () => {
  for (const target of ['linux-amd64', 'linux-arm64', 'windows-amd64']) {
    const [goos, goarch] = target.split('-')
    const build = workerBuildOptions(target, '/test-embed', '', { GOOS: 'wrong', GOARCH: 'wrong', CGO_ENABLED: '1' })
    assert.equal(build.options.env.GOOS, goos)
    assert.equal(build.options.env.GOARCH, goarch)
    assert.equal(build.options.env.CGO_ENABLED, '0')
    assert.equal(build.output, join('/test-embed', target, `backup-worker${goos === 'windows' ? '.exe' : ''}`))
    assert.equal(build.args.at(-1), './cmd/backup-worker')
    assert.ok(!build.args.includes('.'), 'embedding main would recurse')
  }
})

test('headless integration builds embed a worker with matching fault hooks', () => {
  const build = workerBuildOptions('windows-amd64', '/test-embed', 'headless_integration')
  assert.deepEqual(build.args.slice(0, 3), ['build', '-tags', 'headless_integration'])
})

test('unknown worker targets are rejected before removing existing resources', () => {
  assert.throws(() => workerBuildOptions('../linux-amd64'), /不支持/)
})
