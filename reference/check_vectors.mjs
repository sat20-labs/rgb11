import { deepStrictEqual } from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { createHash } from 'node:crypto'
import { readFileSync } from 'node:fs'

const cargo = process.env.CARGO || 'cargo'
const release = process.env.RGB11_ORACLE_RELEASE || 'rc.2'
if (!['rc.2', 'rc.3'].includes(release)) throw new Error('unsupported RGB11 oracle release')
const rustManifest = release === 'rc.3' ? 'reference/rust-rc3/Cargo.toml' : 'reference/rust/Cargo.toml'
const run = spawnSync(cargo, [
  'run', '-j1',
  '--manifest-path', rustManifest,
  '--locked',
  '--quiet',
  '--bin', 'rgb11-reference',
], {
  cwd: new URL('..', import.meta.url),
  env: process.env,
  encoding: 'utf8',
  maxBuffer: 16 * 1024 * 1024,
})

if (run.error) {
  throw new Error(`failed to start Rust oracle with ${cargo}: ${run.error.message}`, { cause: run.error })
}
if (run.status !== 0) {
  process.stderr.write(run.stderr || run.stdout || `Rust oracle exited with status ${run.status}\n`)
  process.exit(run.status ?? 1)
}

const readJSON = path => JSON.parse(readFileSync(new URL(path, import.meta.url), 'utf8'))
const oracle = JSON.parse(run.stdout)
const fixture = readJSON('../testvectors/rc2/core.json')
const canonical = JSON.stringify(oracle)
const digest = createHash('sha256').update(canonical).digest('hex')

if (Object.keys(oracle).length !== fixture.oracle_vector_count) {
  throw new Error(`Rust oracle vector count ${Object.keys(oracle).length}, expected ${fixture.oracle_vector_count}`)
}
if (digest !== fixture.oracle_canonical_sha256) {
  throw new Error(`Rust oracle digest ${digest}, expected ${fixture.oracle_canonical_sha256}`)
}
if (canonical !== JSON.stringify(readJSON('../testvectors/rc2/oracle.json'))) {
  throw new Error('frozen oracle.json differs from the Rust oracle')
}
for (const [key, expected] of Object.entries(fixture.vectors)) {
  if (oracle[key] !== expected) {
    throw new Error(`Rust oracle mismatch for ${key}`)
  }
}

const result = {
  status: 'ok',
  oracleVectors: Object.keys(oracle).length,
  goDifferentialVectors: Object.keys(fixture.vectors).length,
  oracleCanonicalSHA256: digest,
}
const gate = readJSON('../UPSTREAM_MANIFEST.json').differential_gate
deepStrictEqual(
  [gate.rust_oracle_vectors, gate.go_direct_vectors, gate.canonical_sha256],
  [result.oracleVectors, result.goDifferentialVectors, result.oracleCanonicalSHA256],
  'UPSTREAM_MANIFEST.json differential_gate is out of date',
)
const provenance = readJSON('../testvectors/rc2/validation-provenance.json')
deepStrictEqual(provenance.vector_result, result, 'validation-provenance.json vector_result is out of date')
console.log(JSON.stringify(result, null, 2))
