import { execFileSync } from 'node:child_process'
import { existsSync, mkdirSync, readdirSync, readFileSync, unlinkSync, writeFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { gzipSync } from 'node:zlib'

const webDir = resolve(import.meta.dirname, '..')
const outDir = resolve(webDir, '../internal/webui/widget')
const viteBin = resolve(webDir, 'node_modules/vite/bin/vite.js')

const ENTRIES = ['player', 'composer', 'voices', 'clone']
const MAX_RAW_BYTES = 450 * 1024
const MAX_GZIP_BYTES = 140 * 1024
const FORBIDDEN = [
  'Root.vue',
  'Studio | Voices | Voice lab',
  'Slider.vue',
  'InfoTip.vue',
  'fontsource',
  'Browse voices',
  'Open in studio',
  'Clone a voice',
  'Try a line',
  'Change voice',
]

mkdirSync(outDir, { recursive: true })
if (!existsSync(resolve(outDir, '.keep'))) {
  writeFileSync(resolve(outDir, '.keep'), '')
}

for (const name of readdirSync(outDir)) {
  if (name.endsWith('.html')) {
    unlinkSync(resolve(outDir, name))
  }
}

for (const entry of ENTRIES) {
  execFileSync(process.execPath, [viteBin, 'build', '--config', 'vite.widget.config.ts'], {
    cwd: webDir,
    stdio: 'inherit',
    env: { ...process.env, WIDGET_ENTRY: entry },
  })
}

console.log('\nStandalone widget bundle report:')
let failed = false
for (const entry of ENTRIES) {
  const file = resolve(outDir, `${entry}.html`)
  const buf = readFileSync(file)
  const raw = buf.length
  const gz = gzipSync(buf, { level: 9 }).length
  const html = buf.toString('utf8')
  const leaks = FORBIDDEN.filter((token) => html.includes(token))
  console.log(
    `  ${entry}.html: ${raw} B (${(raw / 1024).toFixed(1)} KB) raw | ${gz} B (${(gz / 1024).toFixed(1)} KB) gzip`,
  )
  if (raw >= MAX_RAW_BYTES) {
    console.error(`  ERROR: ${entry}.html exceeds 450 KB raw budget (${raw} >= ${MAX_RAW_BYTES})`)
    failed = true
  }
  if (gz >= MAX_GZIP_BYTES) {
    console.error(`  ERROR: ${entry}.html exceeds 140 KB gzip budget (${gz} >= ${MAX_GZIP_BYTES})`)
    failed = true
  }
  if (leaks.length) {
    console.error(`  ERROR: ${entry}.html contains forbidden strings: ${leaks.join(', ')}`)
    failed = true
  }
}

if (failed) process.exit(1)
