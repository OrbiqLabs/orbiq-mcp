import test from 'node:test'
import assert from 'node:assert/strict'
import { filterHostStyleVariables } from './hostStyles.ts'

test('filterHostStyleVariables strips colliding shadow tokens and undefined values while preserving host typography and color tokens', () => {
  const out = filterHostStyleVariables({
    '--font-sans': '"Inter", sans-serif',
    '--font-mono': '"JetBrains Mono", monospace',
    '--color-text-primary': '#111111',
    '--color-ring-primary': '#3366ff',
    '--shadow-sm': '0 0 0 #000',
    '--shadow-md': '0 0 0 #000',
    '--shadow-lg': '0 0 0 #000',
    '--color-background-primary': undefined,
  })
  assert.deepEqual(out, {
    '--font-sans': '"Inter", sans-serif',
    '--font-mono': '"JetBrains Mono", monospace',
    '--color-text-primary': '#111111',
    '--color-ring-primary': '#3366ff',
  })
  assert.deepEqual(filterHostStyleVariables(undefined), {})
})
