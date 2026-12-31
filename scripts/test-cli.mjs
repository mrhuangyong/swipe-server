import assert from 'node:assert/strict'
import {spawn,spawnSync} from 'node:child_process'
import {mkdtempSync,writeFileSync,rmSync} from 'node:fs'
import {tmpdir} from 'node:os'
import {basename,join,resolve} from 'node:path'

const exe=resolve(process.argv[2]||('bin/dir-serve'+(process.platform==='win32'?'.exe':'')))
const root=mkdtempSync(join(tmpdir(),'swipe-cli-'))
const ports=[]
let follower
writeFileSync(join(root,'1.txt'),'hello')
writeFileSync(join(root,'2.bin'),Buffer.from([1,2,3]))
function cli(args,shouldPass=true){
  const r=spawnSync(exe,args,{cwd:root,encoding:'utf8',timeout:20000,windowsHide:true})
  if(r.error)throw r.error
  if(shouldPass)assert.equal(r.status,0,r.stderr||r.stdout)
  else assert.notEqual(r.status,0,'expected port conflict')
  return r.stdout
}
function start(options=[]){const args=['-d','--host','127.0.0.1',...options];if(process.env.SWIPE_TEST_PORT_BASE)args.push('-p',String(Number(process.env.SWIPE_TEST_PORT_BASE)+ports.length));const out=cli(args);const p=Number(out.match(/^端口: (\d+)$/m)?.[1]);assert.ok(p,out);ports.push(p);return p}
try{
  const p1=start(),p2=start(['--download','-t','测试素材库']);assert.notEqual(p1,p2)
  cli(['-d','-p',String(p1),'--host','127.0.0.1'],false)
  const ls=cli(['ls']);assert.match(ls,/PORT\s+STATUS\s+BOOT\s+PID\s+TITLE\s+PATH\s+URL/);assert.match(ls,new RegExp('^'+p1+'\\s+running\\s+off','m'));assert.match(ls,new RegExp('^'+p2+'\\s+running\\s+off','m'));assert.ok(ls.includes(root)||ls.includes(basename(root)))
  const origin='http://127.0.0.1:'+p1
  const list=await fetch(origin+'/api/list').then(r=>r.json())
  assert.equal(list.entries[0].name,'1.txt')
  assert.equal(list.downloadAllowed,false)
  assert.equal(list.title,basename(root))
  assert.equal((await fetch(origin+'/file/1.txt?download=1')).status,403)
  assert.equal((await fetch(origin+'/file/2.bin')).status,403)
  const enabled='http://127.0.0.1:'+p2
  const config=await fetch(enabled+'/api/list').then(r=>r.json())
  assert.equal(config.downloadAllowed,true)
  assert.equal(config.title,'测试素材库')
  const download=await fetch(enabled+'/file/1.txt?download=1')
  assert.equal(download.status,200);assert.match(download.headers.get('content-disposition'),/^attachment/)
  assert.equal(await download.text(),'hello')
  assert.equal((await fetch(enabled+'/file/2.bin')).status,200)
  console.log('PASS default download disabled, opt-in downloads and Chinese title')
  const range=await fetch(origin+'/file/1.txt',{headers:{Range:'bytes=1-3'}})
  assert.equal(range.status,206);assert.equal(await range.text(),'ell')
  assert.equal((await fetch(origin+'/file/1.txt',{method:'PUT'})).status,405)
  assert.equal((await fetch(origin+'/_swipe/stop',{method:'POST'})).status,404)
  const recent=cli(['logs',String(p1)])
  assert.match(recent,/START port=/);assert.match(recent,/HTTP 206 GET/);assert.match(recent,/HTTP 405 PUT/)
  assert.match(cli(['logs',String(p1),'-n','1']),/HTTP 404 POST/)
  follower=spawn(exe,['logs',String(p1),'-f','-n','1'],{cwd:root,stdio:['ignore','pipe','pipe'],windowsHide:true})
  let streamed=''; follower.stdout.setEncoding('utf8');follower.stdout.on('data',chunk=>streamed+=chunk)
  const until=async(test)=>{for(let i=0;i<50;i++){if(test())return;await new Promise(r=>setTimeout(r,100))}throw new Error('log follow timed out: '+streamed)}
  await until(()=>streamed.includes('HTTP 404 POST'))
  await fetch(origin+'/file/1.txt').then(r=>r.text())
  await until(()=>streamed.includes('HTTP 200 GET "/file/1.txt"'))
  cli(['stop',String(p1)]);ports.shift()
  await until(()=>follower.exitCode!==null)
  assert.match(cli(['logs',String(p1)]),/STOP port=/)
  console.log('PASS logs tail, live follow and history after stop')
  const next=cli(['ls']);assert.ok(!new RegExp('^'+p1+'\\s+running','m').test(next)&&new RegExp('^'+p2+'\\s+running','m').test(next))
  cli(['stop',String(p2)]);ports.shift()
  console.log('PASS CLI: cwd, multiple daemons, automatic ports, explicit conflict, list, Range, read-only, authorized stop')
} finally {
  if(follower&&follower.exitCode===null)follower.kill()
  for(const p of ports){try{cli(['stop',String(p)])}catch(e){console.error('cleanup:',e)}}
  rmSync(root,{recursive:true,force:true})
}
