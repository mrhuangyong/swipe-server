// Exercise real self-replacement using a native old-version fixture binary.
// The public executable is compiled with fixed official URLs, not an env override.
import assert from 'node:assert/strict'
import { createHash } from 'node:crypto'
import { spawn, spawnSync } from 'node:child_process'
import { createServer } from 'node:http'
import { mkdtempSync, readFileSync, copyFileSync, chmodSync, rmSync, mkdirSync, linkSync, symlinkSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { basename, dirname, join, resolve } from 'node:path'

const windows = process.platform === 'win32'
const platform = windows ? 'windows' : process.platform
const arch = process.arch === 'x64' ? 'amd64' : process.arch
const executable = windows ? 'dir-serve.exe' : 'dir-serve'
const legacy = windows ? 'swipe.exe' : 'swipe'
const exe = resolve(process.argv[2] || join('bin', executable))
const root = mkdtempSync(join(tmpdir(), 'swipe-upgrade-'))
const asset = 'swipe-' + platform + '-' + arch + (windows ? '.zip' : '.tar.gz')
const archive = join(root, asset)
const hash = b => createHash('sha256').update(b).digest('hex')
const run = (cmd, args, env = process.env) => {
  const r = spawnSync(cmd, args, { env, encoding: 'utf8', timeout: 180000, windowsHide: true })
  if (r.error) throw r.error
  assert.equal(r.status, 0, r.stdout + r.stderr)
  return r.stdout.trim()
}
let server
try {
  const current = run(exe, ['--version'])
  assert.match(current, /^\d+\.\d+\.\d+$/)
  const packageDir = join(root, 'package')
  mkdirSync(packageDir)
  for (const name of [legacy, executable]) {
    copyFileSync(exe, join(packageDir, name))
    if (!windows) chmodSync(join(packageDir, name), 0o755)
  }
  if (windows) {
    run('powershell.exe', ['-NoProfile', '-NonInteractive', '-Command', 'Compress-Archive -Path (Join-Path $env:SWIPE_TEST_SOURCE "*") -DestinationPath $env:SWIPE_TEST_ARCHIVE'], { ...process.env, SWIPE_TEST_SOURCE: packageDir, SWIPE_TEST_ARCHIVE: archive })
  } else {
    run('tar', ['-czf', archive, '-C', packageDir, legacy, executable])
  }
  const bytes = readFileSync(archive)
  const checksum = hash(bytes) + '  ' + asset + '\n'
  let tag = 'v' + current
  let corrupt = false
  let missing = false
  let draft = false
  const requests = []
  server = createServer((req, res) => {
    requests.push(req.url)
    if (req.url === '/latest') {
      res.setHeader('Content-Type', 'application/json')
      res.end(JSON.stringify({ tag_name: tag, draft, prerelease: false }))
    } else if (req.url === '/download/' + tag + '/SHA256SUMS') {
      res.end(missing ? '' : checksum)
    } else if (req.url === '/download/' + tag + '/' + asset) {
      res.end(corrupt ? Buffer.from('invalid package') : bytes)
    } else { res.writeHead(404).end() }
  })
  await new Promise(r => server.listen(0, '127.0.0.1', r))
  const base = 'http://127.0.0.1:' + server.address().port
  const old = join(root, 'old-' + executable)
  run(process.env.SWIPE_GO || 'go', ['build', '-trimpath', '-ldflags', '-X main.buildVersion=0.0.1 -X main.upgradeReleaseAPI=' + base + '/latest -X main.upgradeReleaseBase=' + base + '/download', '-o', old, '.'])
  assert.equal(run(old, ['--version']), '0.0.1')
  const oldHash = hash(readFileSync(old))
  const fresh = name => {
    const dir = join(root, name)
    mkdirSync(dir)
    const p = join(dir, executable)
    copyFileSync(old, p)
    if (!windows) {
      chmodSync(p, 0o755)
      symlinkSync(executable, join(dir, legacy))
    } else {
      try { linkSync(p, join(dir, legacy)) } catch { copyFileSync(p, join(dir, legacy)) }
    }
    return p
  }
  async function call(target, command, success = true) {
    const child = spawn(target, [command], { windowsHide: true })
    let output = ''
    child.stdout.on('data', s => output += s)
    child.stderr.on('data', s => output += s)
    const timer = setTimeout(() => child.kill(), 90000)
    const code = await new Promise((resolve, reject) => { child.on('error', reject); child.on('close', resolve) }).finally(() => clearTimeout(timer))
    if (success) assert.equal(code, 0, output)
    else assert.notEqual(code, 0, output)
    return output
  }
  const retained = target => {
    assert.equal(hash(readFileSync(target)), oldHash)
    assert.equal(run(target, ['--version']), '0.0.1')
    assert.equal(run(join(dirname(target), legacy), ['--version']), '0.0.1')
  }
  const target = fresh('path with spaces')
  const other = fresh('update alias')
  tag = 'v0.0.1'
  assert.match(await call(target, 'upgrade'), /已是最新版本/)
  assert.equal(requests.filter(x => x.startsWith('/download/')).length, 0)
  retained(target)
  tag = 'v0.0.0'
  assert.match(await call(target, 'update'), /无需降级/)
  retained(target)
  tag = 'v' + current
  corrupt = true
  assert.match(await call(target, 'upgrade', false), /SHA-256 校验失败/)
  retained(target)
  corrupt = false
  missing = true
  assert.match(await call(target, 'update', false), /缺少 SHA-256/)
  retained(target)
  missing = false
  draft = true
  assert.match(await call(target, 'upgrade', false), /未返回有效的稳定发行版/)
  retained(target)
  draft = false
  tag = 'v999.0.0'
  assert.match(await call(target, 'upgrade', false), /实际版本与 GitHub tag 不一致/)
  retained(target)
  tag = 'v' + current
  for (const [bin, command, via] of [[target, 'upgrade', target], [other, 'update', join(dirname(other), legacy)]]) {
    const output = await call(via, command)
    assert.match(output, /SHA-256 校验通过/)
    assert.match(output, /升级成功/)
    assert.equal(run(bin, ['--version']), current)
    assert.equal(hash(readFileSync(bin)), hash(readFileSync(exe)))
    assert.equal(run(join(dirname(bin), legacy), ['--version']), current)
    assert.equal(hash(readFileSync(join(dirname(bin), legacy))), hash(readFileSync(exe)))
  }
  console.log('PASS updater: primary and legacy aliases synchronized, both real commands, same-version and downgrade no-op, corrupt/missing checksum and wrong version preserve old binary, verified self-replacement')
} finally {
  if (server) await new Promise(r => server.close(r))
  rmSync(root, { recursive: true, force: true, maxRetries: 4, retryDelay: 200 })
}
