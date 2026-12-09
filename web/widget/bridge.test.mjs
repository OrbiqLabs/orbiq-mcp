import test from 'node:test'
import assert from 'node:assert/strict'
import { filterHostStyleVariables, parseHostCapabilities } from './hostStyles.ts'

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

test('parseHostCapabilities defaults to false and enables advertised object capabilities', () => {
  assert.deepEqual(parseHostCapabilities(undefined), {
    message: false,
    openLinks: false,
    updateModelContext: false,
    serverTools: false,
  })
  assert.deepEqual(parseHostCapabilities(null), {
    message: false,
    openLinks: false,
    updateModelContext: false,
    serverTools: false,
  })
  assert.deepEqual(parseHostCapabilities({ message: {}, openLinks: {}, serverTools: {} }), {
    message: true,
    openLinks: true,
    updateModelContext: false,
    serverTools: true,
  })
  assert.deepEqual(parseHostCapabilities({ message: null, openLinks: false, updateModelContext: { text: {} } }), {
    message: false,
    openLinks: false,
    updateModelContext: true,
    serverTools: false,
  })
})
