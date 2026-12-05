import test from 'node:test'
import assert from 'node:assert/strict'
import {
  FALLBACK_SAMPLING,
  defaultParamsFrom,
  normalizeParams,
  normalizeSeed,
  paramCaution,
} from './sampling.ts'

test('normalizeParams clamps legacy out-of-range drafts and coerces seed < seed_min', () => {
  const out = normalizeParams(
    { temperature: 1.45, top_p: 0.02, top_k: 999, repetition_penalty: 1.5, seed: 0 },
    FALLBACK_SAMPLING,
  )
  assert.deepEqual(out, {
    temperature: 1.2,
    top_p: 0.1,
    top_k: 256,
    repetition_penalty: 1.35,
    seed: 42,
  })
})

test('normalizeSeed coerces 0, negative, and NaN to default seed 42 while preserving valid positive seeds', () => {
  assert.equal(normalizeSeed(0, FALLBACK_SAMPLING), 42)
  assert.equal(normalizeSeed(-5, FALLBACK_SAMPLING), 42)
  assert.equal(normalizeSeed(Number.NaN, FALLBACK_SAMPLING), 42)
  assert.equal(normalizeSeed(123.8, FALLBACK_SAMPLING), 123)
})

test('paramCaution flags greedy and distortion extremes and clears inside safe corridors', () => {
  const byKey = Object.fromEntries(FALLBACK_SAMPLING.params.map((p) => [p.key, p]))
  assert.match(paramCaution(byKey.temperature, 0.1), /silence/i)
  assert.match(paramCaution(byKey.temperature, 1.1), /artifact|drift/i)
  assert.equal(paramCaution(byKey.temperature, 0.7), '')

  assert.match(paramCaution(byKey.top_k, 1), /greedy/i)
  assert.equal(paramCaution(byKey.top_k, 30), '')

  assert.match(paramCaution(byKey.top_p, 0.25), /narrow|repetitive/i)
  assert.equal(paramCaution(byKey.top_p, 0.8), '')

  assert.match(paramCaution(byKey.repetition_penalty, 1.3), /clip|choppy/i)
  assert.equal(paramCaution(byKey.repetition_penalty, 1.1), '')
})

test('defaultParamsFrom builds Drama-3 defaults', () => {
  assert.deepEqual(defaultParamsFrom(FALLBACK_SAMPLING), {
    temperature: 0.7,
    top_p: 0.8,
    top_k: 30,
    repetition_penalty: 1.1,
    seed: 42,
  })
})

test('normalizeParams treats null and empty strings as defaults instead of zero and honors seed_min > 42', () => {
  const out = normalizeParams(
    { temperature: null, top_p: '', top_k: '  ', repetition_penalty: undefined, seed: null },
    FALLBACK_SAMPLING,
  )
  assert.deepEqual(out, {
    temperature: 0.7,
    top_p: 0.8,
    top_k: 30,
    repetition_penalty: 1.1,
    seed: 42,
  })
  assert.equal(normalizeSeed(0, { ...FALLBACK_SAMPLING, seed_min: 100 }), 100)
})
