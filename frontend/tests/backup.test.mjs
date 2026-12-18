import test from 'node:test'
import assert from 'node:assert/strict'
import { parseBackup } from '../src/backup.js'

test('accepts empty exports and rejects route configs and malformed backups', () => {
  const backup = {version:1, accounts:null, api_keys:null, settings:{}}
  assert.deepEqual(parseBackup(JSON.stringify(backup)), backup)
  for (const value of [{version:1, endpoints:[]}, {...backup, settings:[]}, {...backup, logs:[{}]}, {...backup, version:2}]) {
    assert.throws(() => parseBackup(JSON.stringify(value)))
  }
})
