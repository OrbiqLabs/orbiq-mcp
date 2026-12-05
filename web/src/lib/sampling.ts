// Model-driven sampling metadata fallback, caution detection, and parameter normalization.
import type { ParamSpec, SamplingSpec, SpeechParams } from './api'

const DEFAULT_SEED = 42

export const FALLBACK_SAMPLING: SamplingSpec = {
  seed_min: 1,
  seed_note:
    'Reproducible GPU RNG for both semantic and acoustic streams. Same voice, text, params, and seed produce identical takes. Engine maps 0 to 42; use >= 1.',
  params: [
    {
      key: 'temperature',
      label: 'Temperature',
      min: 0.05,
      max: 1.2,
      step: 0.05,
      default: 0.7,
      digits: 2,
      recommended_min: 0.5,
      recommended_max: 0.85,
      left_label: 'Steady',
      right_label: 'Expressive',
      summary:
        'Controls randomness and vocal expressiveness across both the semantic prosody head and the 13-layer acoustic codebook predictor (MTP).',
      engine_note:
        'Scales both the Semantic LM head and the 13-layer Codebook-MTP predictor. C API default is 0.7; Orbiq benchmarks use 0.5 for crisp, stable reads.',
      caution_low: 0.15,
      caution_low_text: 'Near-greedy decoding on Drama-3 risks silence loops and flat delivery.',
      caution_high: 1.05,
      caution_high_text: 'Above 1.0 on 2-bit OQ2_M increases audio artifacts and pronunciation drift.',
    },
    {
      key: 'top_p',
      label: 'Top-p',
      min: 0.1,
      max: 1.0,
      step: 0.05,
      default: 0.8,
      digits: 2,
      recommended_min: 0.7,
      recommended_max: 0.9,
      left_label: 'Focused',
      right_label: 'Diverse',
      summary:
        'Nucleus sampling cutoff: keeps only the smallest set of audio tokens whose cumulative probability reaches top_p.',
      engine_note:
        'Applied to both semantic tokens and residual MTP codebooks. Set to 1.0 to disable nucleus truncation.',
      caution_low: 0.35,
      caution_low_text: 'Very narrow nucleus reduces vocal naturalness and can cause repetitive cadence.',
    },
    {
      key: 'top_k',
      label: 'Top-k',
      min: 1,
      max: 256,
      step: 1,
      default: 30,
      digits: 0,
      recommended_min: 20,
      recommended_max: 60,
      left_label: 'Strict',
      right_label: 'Open',
      summary: 'Caps each sampling step to the k highest-probability semantic and acoustic tokens.',
      engine_note:
        "Orbiq's CUDA kernel runs exact GPU bitonic Top-K up to 256 across both semantic and residual codebook steps.",
      caution_low: 1,
      caution_low_text: 'top_k = 1 forces greedy argmax (same silence-loop risk as temperature = 0).',
    },
    {
      key: 'repetition_penalty',
      label: 'Repetition penalty',
      min: 1.0,
      max: 1.35,
      step: 0.01,
      default: 1.1,
      digits: 2,
      recommended_min: 1.05,
      recommended_max: 1.15,
      left_label: 'Off (1.0)',
      right_label: 'Strong',
      summary: 'Penalizes recently generated semantic audio tokens to prevent loops and stuttering.',
      engine_note:
        'Applied only to semantic tokens over a 32-frame (~1.5 s) window (EOS exempt; not applied to residual MTP codebooks). 1.0 disables it. Orbiq also runs automatic RAS (16-frame window).',
      caution_high: 1.25,
      caution_high_text: 'High penalty can clip held vowels or cause rushed, choppy syllables.',
    },
  ],
}

export function paramCaution(spec: ParamSpec, value: number): string {
  const eps = Math.max(spec.step * 0.01, 1e-6)
  if (spec.caution_low !== undefined && value <= spec.caution_low + eps) {
    return spec.caution_low_text || `Values at or below ${spec.caution_low.toFixed(spec.digits)} may degrade output.`
  }
  if (spec.caution_high !== undefined && value >= spec.caution_high - eps) {
    return spec.caution_high_text || `Values at or above ${spec.caution_high.toFixed(spec.digits)} may degrade output.`
  }
  return ''
}

export function normalizeSeed(seed: number, spec: SamplingSpec = FALLBACK_SAMPLING): number {
  const minSeed = Math.max(1, spec.seed_min || 1)
  if (!Number.isFinite(seed) || seed < minSeed) return Math.max(minSeed, DEFAULT_SEED)
  return Math.floor(seed)
}

export function defaultParamsFrom(spec: SamplingSpec = FALLBACK_SAMPLING): SpeechParams {
  const out: SpeechParams = {
    temperature: 0.7,
    top_p: 0.8,
    top_k: 30,
    repetition_penalty: 1.1,
    seed: DEFAULT_SEED,
  }
  for (const p of spec.params) {
    out[p.key] = p.default
  }
  return out
}

function parseFinite(v: unknown): number {
  if (v === null || v === undefined) return Number.NaN
  if (typeof v === 'string' && !v.trim()) return Number.NaN
  return Number(v)
}

export function normalizeParams(params: SpeechParams, spec: SamplingSpec = FALLBACK_SAMPLING): SpeechParams {
  const out: SpeechParams = { ...defaultParamsFrom(spec), ...params }
  for (const p of spec.params) {
    const raw = parseFinite(out[p.key])
    if (!Number.isFinite(raw)) {
      out[p.key] = p.default
      continue
    }
    const clamped = Math.min(p.max, Math.max(p.min, raw))
    out[p.key] = p.digits === 0 ? Math.round(clamped) : Number(clamped.toFixed(p.digits))
  }
  out.seed = normalizeSeed(parseFinite(out.seed), spec)
  return out
}
