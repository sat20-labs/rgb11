import { deepStrictEqual } from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { createHash } from 'node:crypto'
import { readFileSync } from 'node:fs'

const cargo = process.env.CARGO || 'cargo'
const rustManifest = 'reference/rust-rc4/Cargo.toml'
const target = process.argv[2] ? ['--target-dir', process.argv[2]] : []
const run = spawnSync(cargo, [
  'run', '-j1',
  '--manifest-path', rustManifest, ...target,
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
const fixture = readJSON('../testvectors/rc4/core.json')
const canonical = JSON.stringify(oracle)
const digest = createHash('sha256').update(canonical).digest('hex')

if (Object.keys(oracle).length !== fixture.oracle_vector_count) {
  throw new Error(`Rust oracle vector count ${Object.keys(oracle).length}, expected ${fixture.oracle_vector_count}`)
}
if (digest !== fixture.oracle_canonical_sha256) {
  throw new Error(`Rust oracle digest ${digest}, expected ${fixture.oracle_canonical_sha256}`)
}
if (canonical !== JSON.stringify(readJSON('../testvectors/rc4/oracle.json'))) {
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
const provenance = readJSON('../testvectors/rc4/validation-provenance.json')
deepStrictEqual(provenance.vector_result, result, 'validation-provenance.json vector_result is out of date')
const sha = path => createHash('sha256').update(readFileSync(new URL(path, import.meta.url))).digest('hex')
const lock = sha('rust-rc4/Cargo.lock')
deepStrictEqual([fixture.dependency_lock_sha256, provenance.reference_lock_sha256], [lock, lock])
const cases = 'testvectors/rc4/validation-cases.json'
const count = readJSON('../' + cases).length
deepStrictEqual(
  [gate.frozen_validation_corpus, gate.full_validation_cases, provenance.validation_cases, provenance.validation_cases_sha256],
  [cases, count, count, sha('../' + cases)],
  'frozen validation cases are out of date',
)
console.log(JSON.stringify(result, null, 2))
