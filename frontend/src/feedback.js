import { shallowRef } from 'vue'

export const confirmation = shallowRef(null)
export const toast = shallowRef(null)
let timer

function show(entry) {
  clearTimeout(timer)
  toast.value = entry
  timer = setTimeout(() => { toast.value = null }, entry.error ? 6000 : 2600)
}

export function notify(message, error = false) {
  show({ message, error })
}

export async function copyText(text, failure = 'copyManually') {
  try {
    await navigator.clipboard.writeText(text)
    show({ key: 'copied' })
  } catch {
    show({ key: failure, error: true })
  }
}

export function ask(message, action = 'delete') {
  if (confirmation.value) return Promise.resolve(false)
  return new Promise(resolve => {
    confirmation.value = { message, action, resolve }
  })
}

export function answer(accepted) {
  confirmation.value?.resolve(accepted)
  confirmation.value = null
}
