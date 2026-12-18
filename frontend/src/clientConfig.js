// Never import local startup preferences, tokens or arbitrary extra fields.
export function readRoutes(text) {
  const value = JSON.parse(text)
  if (value?.version !== 1 || Object.keys(value).length !== 2) throw Error('clientInvalid')
  return validateRoutes(value.endpoints)
}

export function validateRoutes(endpoints) {
  if (!Array.isArray(endpoints) || !endpoints.length || endpoints.length > 4) throw Error('clientInvalid')
  const seen = new Set()
  return endpoints.map(item => {
    if (typeof item?.name !== 'string' || !item.name.trim() || [...item.name.trim()].length > 64 ||
        typeof item.url !== 'string' || Object.keys(item).length !== 2 ||
        !/^https:\/\/(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}(?:\/v1)?\/?$/i.test(item.url)) throw Error('clientInvalid')
    const url = new URL(item.url).origin + '/v1'
    if (seen.has(url)) throw Error('clientInvalid')
    seen.add(url)
    return { name:item.name.trim(), url }
  })
}

export function tunnelRoutes(instances, modes) {
  return modes.filter(m => instances[m.id]?.state === 'online' && instances[m.id].url)
    .map(m => ({ name:m.name, url:instances[m.id].url + '/v1' }))
}

export function serializeRoutes(items) {
  const endpoints = items.map(({ name, url }) => ({ name, url }))
  return JSON.stringify({ version:1, endpoints }, null, 2)
}

export function downloadRoutes(items) {
  downloadJSON('code-proxy-client.json', serializeRoutes(items))
}

export function downloadJSON(filename, text) {
  const blob = new Blob([text], { type:'application/json' })
  const link = document.createElement('a')
  link.href = URL.createObjectURL(blob)
  link.download = filename
  link.click()
  setTimeout(() => URL.revokeObjectURL(link.href), 1000)
}
