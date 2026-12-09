// Filter host CSS style variables and normalize host capabilities so Orbiq's frosted tokens
// and unsupported-action gating stay predictable across MCP App hosts.

const BLOCKED_KEYS = new Set(['--shadow-sm', '--shadow-md', '--shadow-lg'])

export interface HostCapabilities {
  message: boolean
  openLinks: boolean
  updateModelContext: boolean
  serverTools: boolean
}

function isCapabilityEnabled(val: unknown): boolean {
  if (typeof val === 'object') return val !== null
  return Boolean(val)
}

export function parseHostCapabilities(raw: unknown): HostCapabilities {
  if (typeof raw !== 'object' || raw === null) {
    return { message: false, openLinks: false, updateModelContext: false, serverTools: false }
  }
  const caps = raw as Record<string, unknown>
  return {
    message: isCapabilityEnabled(caps.message),
    openLinks: isCapabilityEnabled(caps.openLinks),
    updateModelContext: isCapabilityEnabled(caps.updateModelContext),
    serverTools: isCapabilityEnabled(caps.serverTools),
  }
}

export function filterHostStyleVariables(
  vars?: Record<string, string | undefined>,
): Record<string, string> {
  if (!vars) return {}
  const out: Record<string, string> = {}
  for (const [key, val] of Object.entries(vars)) {
    if (typeof val !== 'string' || BLOCKED_KEYS.has(key)) continue
    out[key] = val
  }
  return out
}
