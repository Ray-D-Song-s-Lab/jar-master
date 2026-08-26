import assert from 'node:assert/strict'
import test from 'node:test'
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
  password: guest
`

test('DEFAULT_PWD injection updates only component passwords', () => {
  const updated = injectDefaultPassword(applicationYml, defaultPasswordFromEnv({ DEFAULT_PWD: 'DefaultPwd1!' }))
  assert.match(updated, /jarmaster:\n  password: admin-password/)
  assert.equal((updated.match(/password: "DefaultPwd1!"/g) ?? []).length, 4)
})

test('missing DEFAULT_PWD leaves application.yml unchanged', () => {
  assert.equal(defaultPasswordFromEnv({}), '')
  assert.equal(injectDefaultPassword(applicationYml, ''), applicationYml)
})

test('DEFAULT_PWD rejects values unsupported by component installers', () => {
  for (const password of ['short7', 'has space00', "quote'value", 'hash#value', 'back\\slash']) {
    assert.throws(() => defaultPasswordFromEnv({ DEFAULT_PWD: password }))
  }
})
