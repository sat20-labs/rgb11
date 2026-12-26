import { spawnSync } from 'node:child_process'
import { createHash } from 'node:crypto'
import { mkdtempSync, rmSync, readFileSync, mkdirSync, writeFileSync, cpSync, existsSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { basename, join } from 'node:path'

const root = new URL('..', import.meta.url)
const cargo = process.env.CARGO || 'cargo'
const go = process.env.GO || 'go'
const release = 'rc.4'
const rustManifest = 'reference/rust-rc4/Cargo.toml'
const target = process.argv[2] ? ['--target-dir', process.argv[2]] : []
const temp = mkdtempSync(join(tmpdir(), 'rgb11-interop-'))
const transferPath = join(temp, 'go-built-transfer.rgba')
const regtestContractPath = join(temp, 'go-built-regtest-contract.rgba')
const validationDir = join(temp, 'validation')
const differential = []

const run = (command, args, env = process.env) => {
  const result = spawnSync(command, args, {
    cwd: root,
    env,
    encoding: 'utf8',
    maxBuffer: 32 * 1024 * 1024,
  })
  if (result.error) throw result.error
  if (result.status !== 0) {
    process.stderr.write(result.stderr || result.stdout)
    throw new Error(`${command} exited with status ${result.status ?? 1}`)
  }
  return result.stdout.trim()
}

try {
  const goResult = JSON.parse(run(go, [
	'run', './cmd/rgb11-interop-fixture',
	'--output', transferPath,
	'--regtest-output', regtestContractPath,
	'--validation-dir', validationDir,
  ]))
  const build = run(cargo, [
    'build', '-j1', '--manifest-path', rustManifest, ...target, '--locked', '--quiet',
    '--message-format=json', '--bin', 'rgb11-reference',
  ])
  const inspector = build.split('\n').map(line => JSON.parse(line))
    .find(item => item.target?.name === 'rgb11-reference' && item.executable)?.executable
  if (!inspector) throw new Error('missing Rust reference executable')
  const cases = JSON.parse(readFileSync(join(validationDir, 'cases.json'), 'utf8'))
  const original = cases.find(item => item.name === 'nia-official-transfer')
  if (!original) throw new Error('original official Transfer validation case is missing')
  const rustTransfer = JSON.parse(run(inspector, ['inspect-transfer', transferPath, original.evidence]))
  if (rustTransfer.outcome !== 'valid') throw new Error(`official full validation rejected Go Transfer: ${rustTransfer.error}`)
  for (const item of cases) {
    const official = JSON.parse(run(inspector, [item.binary ? 'inspect-transfer-payload' : 'inspect-transfer', item.path, item.evidence]))
    const { payload_hex, ...result } = official
    const payload = item.binary ? readFileSync(item.path) : Buffer.from(payload_hex ?? '', 'hex')
    const payloadSHA256 = createHash('sha256').update(payload).digest('hex')
    differential.push({ name: item.name, expected: item.expected, goOutcome: item.go_outcome, goStage: item.go_stage, goError: item.go_error, payloadSHA256, official: result })
    if (official.outcome !== item.go_outcome || official.outcome !== item.expected) {
      const { payload_hex, ...failure } = official
      throw new Error(`${item.name}: official=${official.outcome}, Go=${item.go_outcome}, expected=${item.expected}; ${JSON.stringify(failure)}`)
    }
    if (item.payload_hex && official.payload_hex !== item.payload_hex) {
      throw new Error(`${item.name}: Go and official strict payload bytes differ`)
    }
    if (payload_hex && !official.canonical_roundtrip) {
      throw new Error(`${item.name}: official payload did not canonically round-trip`)
    }
    if (item.go_stage === 'schema_script' && !official.error?.includes('ScriptFailure(')) {
      throw new Error(`${item.name}: official validation did not reach the schema script: ${official.error}`)
    }
    process.stderr.write(`validated ${item.name}: ${official.outcome}\n`)
  }
  if (createHash('sha256').update(Buffer.from(rustTransfer.payload_hex, 'hex')).digest('hex') !== goResult.payload_sha256) {
    throw new Error('Go and official Transfer payload bytes differ')
  }
  const rustRegtestContract = JSON.parse(run(inspector, ['inspect-contract', regtestContractPath]))
  if (goResult.ifa_contracts?.length !== 3) throw new Error('missing IFA issuance cases')
  for (const [i, id] of goResult.ifa_contracts.entries()) {
    const path = join(validationDir, `ifa-contract-${i}.rgba`)
    const parsed = JSON.parse(run(inspector, ['inspect-contract', path]))
    if (!parsed.canonical_roundtrip || !parsed.consensus_valid || parsed.contract_id !== id ||
        parsed.chain_net !== 'bcrt') throw new Error(`Rust rejected IFA contract ${i}: ${JSON.stringify(parsed)}`)
  }
  const rustInvoice = JSON.parse(run(inspector, ['inspect-invoice', goResult.invoice]))
	const rustRegtestInvoice = JSON.parse(run(inspector, ['inspect-invoice', goResult.regtest_invoice]))

  for (const field of ['id', 'contract_id', 'schema_id']) {
    if (rustTransfer[field] !== goResult[field]) {
      throw new Error(`Go -> official Rust transfer mismatch for ${field}: ${goResult[field]} != ${rustTransfer[field]}`)
    }
  }
  if (!rustTransfer.canonical_roundtrip || rustInvoice.invoice !== goResult.invoice ||
	  !rustRegtestContract.canonical_roundtrip || !rustRegtestContract.consensus_valid ||
	  rustRegtestContract.chain_net !== 'bcrt' ||
	  rustRegtestContract.contract_id !== goResult.regtest_contract_id ||
	  rustRegtestContract.schema_id !== goResult.regtest_schema_id ||
	  rustRegtestInvoice.invoice !== goResult.regtest_invoice) {
    throw new Error('official Rust parser did not canonically round-trip Go artifacts')
  }
  console.log(JSON.stringify({
    status: 'ok',
    protocolOracle: 'rgb-protocol 0.11.2-' + release + ' exact pinned release set',
    transfer: { ...rustTransfer, payload_hex: undefined },
    invoice: rustInvoice.invoice,
	regtestContract: rustRegtestContract,
	regtestInvoice: rustRegtestInvoice.invoice,
    goPayloadSHA256: goResult.payload_sha256,
    ifaContracts: goResult.ifa_contracts,
    fullValidationCases: differential,
  }, null, 2))
} finally {
  if (process.env.RGB11_INTEROP_EVIDENCE_DIR) {
    const savedInputs = join(process.env.RGB11_INTEROP_EVIDENCE_DIR, 'inputs')
    mkdirSync(savedInputs, { recursive: true })
    for (const name of ['go-built-transfer.rgba', 'go-built-regtest-contract.rgba', 'validation']) {
      if (existsSync(join(temp, name))) cpSync(join(temp, name), join(savedInputs, name), { recursive: true })
    }
    const savedManifest = join(savedInputs, 'validation', 'cases.json')
    if (existsSync(savedManifest)) {
      const savedCases = JSON.parse(readFileSync(savedManifest, 'utf8'))
      for (const item of savedCases) {
        item.path = join(savedInputs, 'validation', basename(item.path))
        item.evidence = join(savedInputs, 'validation', basename(item.evidence))
      }
      writeFileSync(savedManifest, JSON.stringify(savedCases, null, 2) + '\n')
    }
    writeFileSync(join(process.env.RGB11_INTEROP_EVIDENCE_DIR, 'differential-summary.json'), JSON.stringify(differential, null, 2) + '\n')
  }
  rmSync(temp, { recursive: true, force: true })
}
