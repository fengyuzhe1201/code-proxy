import assert from 'node:assert/strict'
import { test } from 'node:test'
import { readFileSync, readdirSync } from 'node:fs'
import { createI18n } from 'vue-i18n'

const read = path => readFileSync(new URL('../src/' + path, import.meta.url), 'utf8')
const dictionary = locale => JSON.parse(read('i18n/locales/' + locale + '.json'))
const en = dictionary('en')
const zh = dictionary('zh-CN')

test('translations have the same keys and named parameters', () => {
  assert.deepEqual(Object.keys(en).sort(), Object.keys(zh).sort())
  const params = value => [...value.matchAll(/\{(\w+)\}/g)].map(m => m[1]).sort()
  for (const key of Object.keys(en)) {
    assert.ok(zh[key].trim(), key)
    assert.deepEqual(params(zh[key]), params(en[key]), key)
  }
})

test('both dictionaries compile and render with Vue I18n', () => {
  for (const [locale, messages] of Object.entries({ en, 'zh-CN': zh })) {
    const { t } = createI18n({ legacy: false, locale, messages: { [locale]: messages } }).global
    for (const [key, value] of Object.entries(messages)) {
      const args = { count: '3', mode: 'Session', name: 'Codex', status: '429', time: '12:00', source: 'file' }
      assert.equal(t(key, args), value.replace(/\{(\w+)\}/g, (_, p) => args[p]), key)
    }
  }
})

test('literal translation keys in views and components exist', () => {
  const files = readdirSync(new URL('../src/', import.meta.url), { recursive: true })
  for (const file of files.filter(f => /\.(vue|js)$/.test(f))) {
    for (const [, key] of read(file).matchAll(/\bt\(['"]([^'"]+)['"]/g)) {
      assert.ok(Object.hasOwn(en, key), file + ' ' + key)
    }
  }
})
