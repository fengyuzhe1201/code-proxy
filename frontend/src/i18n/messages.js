import i18n from './index.js'
import en from './locales/en.json'

// Translate known gateway responses only. Preserve third-party diagnostics verbatim.
const messages = new Map(
  Object.entries(en)
    .filter(([key]) => key.startsWith('gateway_'))
    .map(([key, text]) => [text, key])
)

export function serverMessage(message) {
  if (typeof message !== 'string') return message
  const { t } = i18n.global
  const key = messages.get(message)
  if (key) return t(key)
  const count = message.match(/^(Local API reached|HTTPS and API key verified) · (\d+) models$/)
  if (count) return t(count[1] === 'Local API reached' ? 'localAPIReachedCountModels' : 'httpsAndAPIKeyVerifiedCount', { count: count[2] })
  const status = message.match(/^HTTP (\d{3}) · /)?.[1]
  if (status) {
    const pattern = message.replace(status, '{status}')
    if (pattern === en.httpStatusCheckTheProviderAnd) return t('httpStatusCheckTheProviderAnd', { status })
    if (pattern === en.httpStatusRequestDidNotReach) return t('httpStatusRequestDidNotReach', { status })
  }
  return message
}
