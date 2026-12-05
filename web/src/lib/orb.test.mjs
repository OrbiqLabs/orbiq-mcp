import test from 'node:test'
import assert from 'node:assert/strict'
import { orbBackground, voiceInitials } from './orb.ts'

test('voiceInitials handles single, multi-word, Vietnamese, CJK, punctuation, and empty names', () => {
  assert.equal(voiceInitials('Sunny'), 'S')
  assert.equal(voiceInitials('Bảo'), 'B')
  assert.equal(voiceInitials('Warm Narrator'), 'WN')
  assert.equal(voiceInitials('  Linh — Hà Nội  '), 'LH')
  assert.equal(voiceInitials('小明'), '小')
  assert.equal(voiceInitials(''), '')
  assert.equal(voiceInitials('   ---  '), '')
  assert.equal(voiceInitials(undefined), '')
})

test('orbBackground is deterministic and varies across distinct voice ids', () => {
  assert.equal(orbBackground('v_preset_vi'), orbBackground('v_preset_vi'))
  assert.notEqual(orbBackground('v_preset_vi'), orbBackground('v_preset_en'))
})
