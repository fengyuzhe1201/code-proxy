import test from 'node:test'
import assert from 'node:assert/strict'
import { answer, ask, confirmation, copyText, notify, toast } from '../src/feedback.js'

test('a second confirmation cannot replace a pending action', async () => {
  const first = ask('Reset?', 'resetSession')
  assert.equal(await ask('Delete?'), false)
  assert.equal(confirmation.value.action, 'resetSession')
  answer(false)
  assert.equal(await first, false)
  assert.equal(confirmation.value, null)
  const next = ask('Delete?')
  answer(true)
  assert.equal(await next, true)
})

test('copy feedback reflects the clipboard result and never displays the payload', async t => {
  const previous = Object.getOwnPropertyDescriptor(globalThis, 'navigator')
  const clipboard = { writeText: async () => {} }
  Object.defineProperty(globalThis, 'navigator', { value: { clipboard }, configurable: true })
  t.after(() => {
    if (previous) Object.defineProperty(globalThis, 'navigator', previous)
    else delete globalThis.navigator
  })
  await copyText('sample')
  assert.deepEqual(toast.value, { key: 'copied' })
  clipboard.writeText = async () => { throw new Error('blocked') }
  await copyText('sample')
  assert.deepEqual(toast.value, { key: 'copyManually', error: true })
  notify('Saved')
  assert.equal(toast.value.message, 'Saved')
})
