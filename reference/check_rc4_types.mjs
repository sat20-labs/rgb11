// Compare the published rc.4 schemata and Rust exports with the data used by Go.
// The original fixtures stay in place: a new release is not a reason to rewrite them.
import { deepStrictEqual, equal, ok } from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { createHash } from 'node:crypto'
import { copyFileSync, mkdirSync, mkdtempSync, readdirSync, readFileSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'

const root = fileURLToPath(new URL('..', import.meta.url))
const manifest = join(root, 'reference/rust-rc4/Cargo.toml')
const frozen = join(root, 'testvectors/rc4')
const cli = join(root, 'testvectors/rc3')
const temp = mkdtempSync(join(tmpdir(), 'rgb11-rc4-types-'))
const cargo = (command, ...args) => execFileSync(process.env.CARGO || 'cargo', [
  command, '--manifest-path', manifest, '--locked', ...args,
], {
  cwd: root, encoding: 'utf8', maxBuffer: 16 * 1024 * 1024,
  env: { ...process.env, CARGO_TARGET_DIR: process.argv[2] || join(temp, 'target') },
})
const sha = data => createHash('sha256').update(data).digest('hex')
const read = path => readFileSync(path)
const match = (expected, ...paths) => {
  for (const path of paths) {
    const actual = read(path)
    if (!expected.equals(actual)) throw new Error(`${path}: got ${sha(actual)}, expected ${sha(expected)}`)
  }
}
const names = dir => readdirSync(dir).filter(name => name.endsWith('.json')).sort()
const schemas = {
  bfa: 'BridgedFungibleAsset', cfa: 'CollectibleFungibleAsset', ifa: 'InflatableFungibleAsset',
  nia: 'NonInflatableAsset', pfa: 'PermissionedFungibleAsset', uda: 'UniqueDigitalAsset',
}

try {
  // The official checkout includes rgb-api and rgb-schemas at the pinned gitlinks.
  const sources = JSON.parse(read(join(frozen, 'upstream/sources.json')))
  const inputs = Object.entries(sources.sha256)
  if (process.argv[3]) {
    const checkout = join(process.argv[3], '../..')
    for (const [name, digest] of inputs) {
      const path = join(checkout, name.replace(/^rgb-tests\//, ''))
      equal(sha(read(path)), digest, name)
      if (name.startsWith('rgb-api/')) match(read(path), join(cli, name.split('/').pop()))
    }
  }
  // Resolve the exact upstream source from the locked graph, not a guessed Cargo cache.
  const host = execFileSync(process.env.RUSTC || 'rustc', ['-vV'], { encoding: 'utf8' }).match(/^host: (\S+)/m)[1]
  const graph = JSON.parse(cargo('metadata', '--format-version', '1', '--filter-platform', host))
  function pinned(name) {
    const packages = graph.packages.filter(p => p.name === name)
    equal(packages.length, 1, name)
    equal(packages[0].version, name === 'rgb-aluvm' ? '0.11.2-rc.3' : '0.11.2-rc.4', name)
    return packages[0]
  }
  // Cargo feature unification changes the Script LibId even for non-curve instructions.
  const alu = pinned('rgb-aluvm')
  const features = graph.resolve.nodes.find(n => n.id === alu.id).features
  ok(!features.includes('secp256k1'), 'secp-oracle is only for AluVM execution vectors')
  const upstream = dirname(pinned('rgb-schemas').manifest_path)
  const examples = join(temp, 'upstream')
  mkdirSync(examples)
  for (const kind of Object.keys(schemas)) {
    const file = `${kind}-example.rgb`
    const source = join(upstream, 'test', file)
    match(read(source), join(frozen, 'upstream', file))
    copyFileSync(source, join(examples, file))
    const armor = file + 'a'
    match(read(join(upstream, 'test', armor)), join(frozen, armor))
    if (kind === 'ifa') match(read(join(frozen, armor)), join(root, 'issuance/templates/ifa.rgba'))
  }

  const types = join(temp, 'types')
  cargo('run', '-j1', '--quiet', '--bin', 'export_types', '--', types)
  const registry = join(root, 'strict_types/schema/rc4')
  const libs = names(types)
  equal(libs.length, 13)
  deepStrictEqual(names(registry), libs)
  for (const name of libs) {
    match(read(join(types, name)), join(registry, name))
  }
  const extra = join(root, 'strict_types/schema/rc2_extra')
  const supplements = names(extra)
  deepStrictEqual(supplements, ['BPCore.json', 'Bitcoin.json'])
  for (const name of [...supplements, 'anchor-vectors.json', 'anchor/diagnostic.json']) {
    const expected = read(join(temp, 'supplemental', name))
    match(expected, join(root, 'testvectors/rc2/supplemental', name))
    if (supplements.includes(name)) match(expected, join(extra, name))
  }

  const pins = {}
  for (const [kind, name] of Object.entries(schemas)) {
    const published = read(join(upstream, 'schemata', name + '.rgb'))
    match(published, join(temp, 'schemas', kind + '.rgb'), join(frozen, 'schemas', kind + '.rgb'))
    if (kind === 'nia') match(published, join(cli, name + '.rgb'))
    const full = read(join(temp, 'schemas', kind + '.json'))
    match(full, join(frozen, 'schemas', kind + '.json'))
    // schemas/definition.go embeds just this projection, not the full Rust JSON.
    const { schemaId, schemaHex, typeSystemHex, scriptsHex, sd2Hex, sd2Sha256, scripts } = JSON.parse(full)
    const compact = { schemaId, schemaHex, typeSystemHex, scriptsHex, sd2Hex, sd2Sha256,
      scripts: scripts.map(({ id, strictHex }) => ({ id, strictHex })) }
    match(Buffer.from(JSON.stringify(compact, null, 2) + '\n'), join(root, 'schemas/data/rc4', kind + '.json'))
    for (const ext of ['rgb', 'rgba']) {
      const file = `${kind}-example.${ext}`
      match(read(join(temp, file)), join(frozen, file))
    }
    pins[kind] = sha(published)
    equal(sd2Sha256, pins[kind], kind)
  }
  for (const bin of ['ifa_inflate_transfer', 'pfa_transfer', 'bfa_burn']) {
    cargo('run', '--quiet', '--bin', bin, '--', temp)
  }
  if (process.argv[3]) cargo('run', '--quiet', '--bin', 'fixtures', '--', process.argv[3], temp)
  for (const name of readdirSync(temp).filter(n => /\.(?:rgba?|json)$/.test(n))) {
    match(read(join(temp, name)), join(frozen, name))
  }
  console.log(JSON.stringify({
    status: 'ok', release: '0.11.2-rc.4', manifestSHA256: sha(read(manifest)),
    lockSHA256: sha(read(join(dirname(manifest), 'Cargo.lock'))), aluFeatures: features,
    upstreamFiles: process.argv[3] ? inputs.length : 0,
    typeLibs: libs.length, supplemental: supplements.length, anchorChecks: 2, examples: Object.keys(pins).length,
    schemaSHA256: pins,
  }, null, 2))
} finally {
  rmSync(temp, { recursive: true, force: true })
}
