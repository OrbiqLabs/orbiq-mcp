// Filter host CSS style variables before applying them to :root so Orbiq's frosted glass
// elevation tokens are never clobbered while host typography and theme variables still apply.

const BLOCKED_KEYS = new Set(['--shadow-sm', '--shadow-md', '--shadow-lg'])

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
