export const BRAND = {
  name: 'Stratos',
  cnName: '云枢运维平台',
  tagline: '统一云原生与基础设施可观测运维控制台',
  shortTagline: '云原生基础设施运维平台',
  badge: 'Enterprise',
  legacyNames: ['OpsHub', 'QuantumOps'],
  legacyDescriptions: ['量子运维平台', '运维平台']
} as const

export const BRAND_FAVICON = '/stratos-favicon.svg?v=2.2.1'

export function resolveBrandName(raw?: string): string {
  const trimmed = raw?.trim()
  if (!trimmed) return BRAND.name
  if ((BRAND.legacyNames as readonly string[]).includes(trimmed)) {
    return BRAND.name
  }
  return trimmed
}

export function resolveBrandDescription(raw?: string): string {
  const trimmed = raw?.trim()
  if (!trimmed) return BRAND.cnName
  if ((BRAND.legacyDescriptions as readonly string[]).includes(trimmed)) {
    return BRAND.cnName
  }
  return trimmed
}
