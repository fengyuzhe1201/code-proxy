import i18n from './index.js'

export function timeAgo(timestamp) {
  if (!timestamp) return '-'
  const { t } = i18n.global
  const minutes = Math.floor((Date.now() - new Date(timestamp).getTime()) / 60000)
  if (minutes < 1) return t('now')
  if (minutes < 60) return t('minutesAgo', { count: minutes })
  const hours = Math.floor(minutes / 60)
  if (hours < 24) return t('hoursAgo', { count: hours })
  return t('daysAgo', { count: Math.floor(hours / 24) })
}

export function fmtNum(value) {
  return Number(value || 0).toLocaleString(i18n.global.locale.value)
}

export function fmtCost(value) {
  return value ? '~$' + Number(value).toFixed(4) : '$0.00'
}
