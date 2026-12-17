const version = import.meta.env.VITE_APP_VERSION || 'dev'
const channel = import.meta.env.VITE_BUILD_CHANNEL || 'dev'
const lts = channel === 'stable' && import.meta.env.VITE_LTS === 'true'

export const build = {
  version,
  channel,
  lts,
  short: version.split('-')[0],
  label: lts ? 'LTS' : channel.toUpperCase(),
  commit: import.meta.env.VITE_BUILD_COMMIT || '',
  time: import.meta.env.VITE_BUILD_TIME || '',
}
