// End-to-end installer regression, isolated from user files and PATH.
// Uses the native CI-built executable served as a synthetic GitHub Release.
import assert from 'node:assert/strict'
import { createHash } from 'node:crypto'
import { spawn, spawnSync } from 'node:child_process'
import { createServer } from 'node:http'
import { mkdtempSync, readFileSync, rmSync, mkdirSync, existsSync, copyFileSync, chmodSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { basename, dirname, join, resolve } from 'node:path'

const windows = process.platform === 'win32'
const os = windows ? 'windows' : process.platform
const arch = process.arch === 'x64' ? 'amd64' : process.arch
assert.ok(['darwin', 'linux', 'windows'].includes(os))
assert.ok(['amd64', 'arm64'].includes(arch))
const executable = windows ? 'dir-serve.exe' : 'dir-serve'
const legacy = windows ? 'swipe.exe' : 'swipe'
const exe = resolve(process.argv[2] || join('bin', executable))
const root = mkdtempSync(join(tmpdir(), 'swipe-install-test-'))
const destination = join(root, 'install with spaces')
const asset = 'swipe-' + os + '-' + arch + (windows ? '.zip' : '.tar.gz')
const archive = join(root, asset)
const installer = resolve(windows ? 'install.ps1' : 'install.sh')
const ps = ['-NoProfile', '-NonInteractive', '-ExecutionPolicy', 'Bypass']
const hash = b => createHash('sha256').update(b).digest('hex')
const run = (cmd, args, env = process.env) => {
  const r = spawnSync(cmd, args, { env, encoding: 'utf8', timeout: 60000, windowsHide: true })
  if (r.error) throw r.error
  assert.equal(r.status, 0, r.stdout + r.stderr)
  return r.stdout.trim()
}
let server
try {
  const packageDir = join(root, 'package')
  mkdirSync(packageDir)
  for (const name of [legacy, executable]) {
    copyFileSync(exe, join(packageDir, name))
    if (!windows) chmodSync(join(packageDir, name), 0o755)
  }
  if (windows) {
    run('powershell.exe', [...ps, '-Command', 'Compress-Archive -Path (Join-Path $env:SWIPE_TEST_SOURCE "*") -DestinationPath $env:SWIPE_TEST_ARCHIVE'], { ...process.env, SWIPE_TEST_SOURCE: packageDir, SWIPE_TEST_ARCHIVE: archive })
  } else {
    run('tar', ['-czf', archive, '-C', packageDir, legacy, executable])
  }
  const bytes = readFileSync(archive)
  const manifest = hash(bytes) + '  ' + asset + '\n' + '0'.repeat(64) + '  some-other-asset.zip\n'
  let corrupt = false
  let missingChecksum = false
  const requests = []
  server = createServer((req, res) => {
    requests.push(req.url)
    const path = req.url
    const base = ['/latest/download/', '/download/v0.2.1/'].find(p => path.startsWith(p))
    if (!base) { res.writeHead(404).end(); return }
    const name = path.slice(base.length)
    if (name === asset) res.end(corrupt ? Buffer.from('broken archive') : bytes)
    else if (name === 'SHA256SUMS') res.end(missingChecksum ? 'invalid\n' : manifest)
    else res.writeHead(404).end()
  })
  await new Promise(r => server.listen(0, '127.0.0.1', r))
  const env = { ...process.env, SWIPE_RELEASE_BASE_URL: 'http://127.0.0.1:' + server.address().port, SWIPE_INSTALL_DIR: destination, SWIPE_NO_PATH: '1', SWIPE_VERSION: 'latest' }
  async function install(extra = {}, expectedSuccess = true) {
    const child = windows
      ? spawn('powershell.exe', [...ps, '-File', installer], { env: { ...env, ...extra }, windowsHide: true })
      : spawn('sh', [installer], { env: { ...env, ...extra } })
    let output = ''
    child.stdout.on('data', c => output += c)
    child.stderr.on('data', c => output += c)
    const timer = setTimeout(() => child.kill(), 90000)
    const code = await new Promise((resolve, reject) => { child.on('error', reject); child.on('close', resolve) }).finally(() => clearTimeout(timer))
    if (expectedSuccess) assert.equal(code, 0, output)
    else assert.notEqual(code, 0, output)
    return output
  }
  const target = join(destination, executable)
  const expectInstalled = () => {
    assert.equal(hash(readFileSync(target)), hash(readFileSync(exe)))
    assert.equal(run(target, ['--version']), run(exe, ['--version']))
    assert.equal(hash(readFileSync(join(destination, legacy))), hash(readFileSync(exe)))
    assert.equal(run(join(destination, legacy), ['--version']), run(exe, ['--version']))
  }
  mkdirSync(destination)
  copyFileSync(exe, join(destination, legacy))
  if (!windows) chmodSync(join(destination, legacy), 0o755)
  assert.match(await install(), /SHA-256 verified/)
  assert.ok(requests.includes('/latest/download/' + asset))
  expectInstalled()
  assert.match(await install({ SWIPE_VERSION: 'v0.2.1' }), /Installed dir-serve/)
  assert.ok(requests.includes('/download/v0.2.1/' + asset))
  expectInstalled()
  corrupt = true
  assert.match(await install({}, false), /SHA-256 mismatch/)
  expectInstalled()
  corrupt = false
  missingChecksum = true
  assert.match(await install({}, false), /Missing or invalid SHA-256/)
  expectInstalled()
  missingChecksum = false
  if (!windows) {
    const home = join(root, 'home')
    mkdirSync(home)
    const profile = os === 'darwin' ? '.zshrc' : '.bashrc'
    const extra = { HOME: home, ZDOTDIR: home, SHELL: os === 'darwin' ? '/bin/zsh' : '/bin/bash', SWIPE_INSTALL_DIR: '', SWIPE_NO_PATH: '0' }
    await install(extra)
    assert.ok(existsSync(join(home, '.local', 'bin', executable)))
    assert.ok(existsSync(join(home, '.local', 'bin', legacy)))
    const rc = join(home, profile)
    const entry = 'export PATH="$HOME/.local/bin:$PATH" # Swipe installer'
    assert.ok(readFileSync(rc, 'utf8').includes(entry))
    const before = readFileSync(rc, 'utf8')
    await install(extra)
    assert.equal(readFileSync(rc, 'utf8'), before, 'PATH entry must be idempotent')
  }
  if (!windows) {
    const separate = join(root, 'unrelated alias')
    mkdirSync(separate)
    const existing = join(separate, legacy)
    writeFileSync(existing, '#!/bin/sh\nprintf unrelated\n', { mode: 0o755 })
    await install({ SWIPE_INSTALL_DIR: separate })
    assert.equal(run(existing, []), 'unrelated')
    assert.equal(run(join(separate, executable), ['--version']), run(exe, ['--version']))
  }
  console.log('PASS installer: primary dir-serve, compatible swipe alias, native release, version pin, path with spaces, reinstall, checksum rejection, old binary retained' + (windows ? '' : ', isolated user PATH'))
} finally {
  if (server) await new Promise(r => server.close(r))
  rmSync(root, { recursive: true, force: true })
}
