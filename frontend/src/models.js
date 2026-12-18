import { api } from './api.js'

export const providerNames = { 'codex-cli': 'OpenAI Codex', 'claude-cli': 'Claude Code', 'gemini-cli': 'Gemini CLI',
  'openai-api': 'OpenAI', 'anthropic-api': 'Anthropic', 'gemini-api': 'Gemini', 'antigravity': 'Antigravity', 'github-copilot': 'GitHub Copilot',
  'generic-openai': 'OpenAI compatible' }

export async function providerModels(providers) {
  const groups = await Promise.all(providers.map(async p => {
    const { models = [] } = await api.getProviderModels(p.type).catch(() => ({}))
    const unique = new Map((models || []).filter(m => m.id).map(m => [m.id, m.name]))
    return { ...p, label: providerNames[p.type] || p.name || p.type, ids: [...unique.keys()], names: unique }
  }))
  return groups.sort((a, b) => Number(b.type === 'codex-cli') - Number(a.type === 'codex-cli') || a.label.localeCompare(b.label))
}
