export const sections = {
  accounts:'account', api_keys:'apiKeys', combos:'combos', settings:'settings', logs:'requestLogs'
}

export function parseBackup(text) {
  const backup = JSON.parse(text)
  const object = v => v && typeof v === 'object' && !Array.isArray(v)
  if (backup?.version !== 1 || !object(backup.settings) ||
      !Object.hasOwn(backup, 'accounts') || !Object.hasOwn(backup, 'api_keys') ||
      !Object.values(backup.settings).every(value => typeof value === 'string')) throw Error()
  for (const name of ['accounts', 'api_keys', 'combos', 'logs']) {
    const rows = backup[name] ?? []
    if (!Array.isArray(rows) || !rows.every(row => object(row) && row.id)) throw Error()
  }
  return backup
}
