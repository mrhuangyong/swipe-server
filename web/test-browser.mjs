import { chromium } from 'playwright-core'
import assert from 'node:assert/strict'
import {mkdirSync} from 'node:fs'
import {join} from 'node:path'
const output=process.env.SWIPE_TEST_OUTPUT||'../test-results';mkdirSync(output,{recursive:true})
const browser=await chromium.launch({executablePath:process.env.SWIPE_CHROME_PATH||'/Applications/Google Chrome.app/Contents/MacOS/Google Chrome',headless:true,args:['--no-first-run','--no-default-browser-check','--autoplay-policy=no-user-gesture-required']})
const context=await browser.newContext({viewport:{width:390,height:844},deviceScaleFactor:2,isMobile:true,hasTouch:true})
const page=await context.newPage();const errs=[];page.on('pageerror',e=>errs.push(String(e)));page.on('console',m=>{if(m.type()==='error')console.log('console error:',m.text())})
const base=process.env.SWIPE_TEST_URL||'http://127.0.0.1:18982/'
const cd=await context.newCDPSession(page)
async function swipe(y1,y2,hold=0){await cd.send('Input.dispatchTouchEvent',{type:'touchStart',touchPoints:[{x:195,y:y1}]});if(hold)await page.waitForTimeout(hold);for(let i=1;i<=10;i++){await cd.send('Input.dispatchTouchEvent',{type:'touchMove',touchPoints:[{x:195,y:y1+(y2-y1)*i/10}]});await page.waitForTimeout(18)}await cd.send('Input.dispatchTouchEvent',{type:'touchEnd',touchPoints:[]});await page.waitForTimeout(500)}
async function textSelection(locator,expected){
 const result=await locator.evaluate(el=>{
  const doc=el.ownerDocument,selection=doc.getSelection(),range=doc.createRange();
  range.selectNodeContents(el);selection.removeAllRanges();selection.addRange(range);
  const permitted=el.dispatchEvent(new doc.defaultView.MouseEvent('contextmenu',{bubbles:true,cancelable:true}));
  return {permitted,text:selection.toString()}
 });assert.equal(result.permitted,true,'native text context menu must not be blocked');assert.equal(result.text,expected)
}
const title=()=>page.locator('.preview-title strong').innerText()
const clickFile=async(name)=>{await page.locator('[data-path="'+name+'"]').click();await page.locator('.preview-title strong').waitFor();assert.equal(await title(),name)}
const back=async()=>{await page.getByRole('button',{name:'返回文件列表'}).click();await page.locator('.file-item').first().waitFor()}
try{
 await page.goto(base);await page.locator('.file-item').first().waitFor();
 await page.evaluate(()=>{window.swipeTransitions=[];document.addEventListener('transitionrun',e=>{if(e.propertyName==='transform'&&e.target instanceof HTMLElement&&e.target.classList.contains('preview-pane'))window.swipeTransitions.push(e.target.className)})});assert.equal(await page.title(),await page.locator('.site-title').innerText());assert.equal(await page.title(),await page.locator('.folder-head h1').innerText())
 const names=await page.locator('.file-item .file-details strong').allTextContents();assert.deepEqual(names.slice(1,7),['1.mp4','2.mp4','3.mp4','10.mp4','11.mp4','20.mp4']);console.log('PASS natural sorted file list')
 await page.screenshot({path:join(output,'mobile-grid.png')}).catch(()=>{})
 await clickFile('1.mp4');await page.locator('video').waitFor();assert.equal(await page.getByRole('link',{name:'下载',exact:true}).count(),0);assert.equal(await page.locator('video').getAttribute('controlslist'),'nodownload');await page.waitForFunction(()=>document.querySelector('video')?.readyState>=2);assert.ok(await page.locator('video').evaluate(v=>v.duration>0));await swipe(590,180);assert.equal(await title(),'2.mp4');await page.waitForFunction(()=>{const v=document.querySelector('video');return v&&v.currentTime>0&&!v.paused});await swipe(180,590);assert.equal(await title(),'1.mp4');await page.waitForFunction(()=>{const v=document.querySelector('video');return v&&v.currentTime>0&&!v.paused});assert.ok(await page.evaluate(()=>window.swipeTransitions.some(x=>x.includes('swipe-forward-enter-active'))&&window.swipeTransitions.some(x=>x.includes('swipe-backward-enter-active'))));console.log('PASS real video load + up/down touchscreen switching + direction-aware transition')
 await back();await clickFile('21.png');await page.locator('.media-image').waitFor();await page.waitForFunction(()=>document.querySelector('.media-image')?.complete);assert.equal(await page.locator('.media-image').evaluate(el=>el.dispatchEvent(new MouseEvent('contextmenu',{bubbles:true,cancelable:true}))),false);await swipe(650,200);assert.equal(await title(),'22.md');await page.locator('.markdown h1').waitFor();console.log('PASS mixed image to Markdown')
 await textSelection(page.locator('.markdown h1'),'Long document');await page.evaluate(()=>getSelection().removeAllRanges());
 // Code blocks have independent copy controls; inline code does not.
 const blocks=page.locator('.markdown .code-block');
 assert.equal(await blocks.count(),2);
 await context.grantPermissions(['clipboard-read','clipboard-write'],{origin:new URL(base).origin});
 const expectedFirst='  print("你好 < & >")\n\n    second = 2\n';
 const expectedSecond='纯文本提示词\n  第二行\n';
 assert.equal(await blocks.nth(0).locator('pre code').textContent(),expectedFirst);
 assert.equal(await blocks.nth(1).locator('pre code').textContent(),expectedSecond);
 await blocks.nth(0).getByRole('button',{name:'复制代码块'}).tap();
 await page.getByText('已复制代码块',{exact:true}).waitFor();
 assert.equal(await page.evaluate(()=>navigator.clipboard.readText()),expectedFirst);
 // Force the insecure-LAN branch, while using the browser's real clipboard
 // to verify exact bytes (no fences, label, whitespace trimming or language name).
 await page.evaluate(()=>Object.defineProperty(window,'isSecureContext',{configurable:true,value:false}));
 await blocks.nth(1).getByRole('button',{name:'复制代码块'}).tap();
 await page.getByText('已复制代码块',{exact:true}).waitFor();
 assert.equal(await page.evaluate(()=>navigator.clipboard.readText()),expectedSecond);
 await page.evaluate(()=>{delete window.isSecureContext});
 assert.equal(await blocks.nth(1).evaluate(el=>el.textContent),expectedSecond);
 assert.equal(await title(),'22.md');
 assert.equal(await page.getByRole('link',{name:'下载',exact:true}).count(),0);
 await page.locator('.preview-pane').evaluate(e=>e.scrollTop=0);
 console.log('PASS Markdown code block clipboard, exact whitespace and insecure HTTP fallback');

 const pane=page.locator('.preview-pane');let bounds=await pane.evaluate(e=>({top:e.scrollTop,max:e.scrollHeight-e.clientHeight}));assert.ok(bounds.max>1000)
 await swipe(650,230);assert.equal(await title(),'22.md');assert.ok((await pane.evaluate(e=>e.scrollTop))>0)
 await pane.evaluate(e=>{e.scrollTop=e.scrollHeight-e.clientHeight-100});await page.waitForTimeout(300)
 await swipe(650,200);assert.equal(await title(),'22.md');await page.waitForTimeout(800);assert.ok((await pane.evaluate(e=>e.scrollHeight-e.clientHeight-e.scrollTop))<5)
 await swipe(650,200);assert.equal(await title(),'23.txt');console.log('PASS long Markdown normal scroll, first edge touch stays, next gesture switches');
 await page.locator('.plain-text').waitFor();await textSelection(page.locator('.plain-text'),'Hello short text');
 await page.evaluate(()=>{window.copiedSelection='';document.addEventListener('copy',()=>{window.copiedSelection=getSelection()?.toString()||''},{once:true})});
 await page.keyboard.press('ControlOrMeta+c');await page.waitForFunction(()=>window.copiedSelection==='Hello short text');
 await swipe(650,200);assert.equal(await title(),'23.txt','selection adjustment must not switch file');
 await page.evaluate(()=>getSelection().removeAllRanges());
 await swipe(500,200,500);assert.equal(await title(),'23.txt','long press before drag must not switch file');
 await page.evaluate(()=>getSelection().removeAllRanges());console.log('PASS text native menu, copy event, selection gestures, and download restriction independence');
 await swipe(180,650);assert.equal(await title(),'22.md');await page.locator('.markdown h1').waitFor();await page.waitForTimeout(150);assert.ok((await pane.evaluate(e=>e.scrollHeight-e.clientHeight-e.scrollTop))<5);console.log('PASS previous document returns to bottom')
 await back();await clickFile('27.txt');await page.locator('.plain-text').waitFor();
 const longPane=page.locator('.preview-pane');await longPane.evaluate(e=>{e.scrollTop=e.scrollHeight/2});await page.waitForTimeout(150);
 const selectionResult=async()=>page.evaluate(()=>{const root=document.querySelector('.plain-text'),s=getSelection();return {text:s.toString(),anchorIn:root.contains(s.anchorNode),focusIn:root.contains(s.focusNode),backward:s.anchorOffset>s.focusOffset,headerSelect:getComputedStyle(document.querySelector('.preview-title strong')).userSelect,footerSelect:getComputedStyle(document.querySelector('.preview-footer')).userSelect}});
 await page.evaluate(()=>{const root=document.querySelector('.plain-text'),title=document.querySelector('.preview-title strong').firstChild,s=getSelection();s.setBaseAndExtent(title,0,root.firstChild,1500)});
 await page.waitForFunction(()=>{const root=document.querySelector('.plain-text'),s=getSelection();return root.contains(s.anchorNode)&&root.contains(s.focusNode)});
 let selected=await selectionResult();assert.equal(selected.headerSelect,'none');assert.equal(selected.footerSelect,'none');assert.ok(selected.text.startsWith('Long text line 000'));assert.ok(selected.text.length>1000);assert.ok(!selected.text.includes('27.txt'));
 // Reverse extension into the title must retain direction and the same body-only range.
 await page.evaluate(()=>{const root=document.querySelector('.plain-text'),title=document.querySelector('.preview-title strong').firstChild;getSelection().setBaseAndExtent(root.firstChild,1500,title,0)});
 await page.waitForFunction(()=>{const root=document.querySelector('.plain-text'),s=getSelection();return root.contains(s.anchorNode)&&root.contains(s.focusNode)});
 selected=await selectionResult();assert.equal(selected.backward,true);assert.ok(!selected.text.includes('27.txt'));assert.ok(selected.text.startsWith('Long text line 000'));
 // Synchronous copy before selectionchange runs is clipped too.
 const clippedCopy=await page.evaluate(()=>{const root=document.querySelector('.plain-text'),title=document.querySelector('.preview-title strong').firstChild;getSelection().setBaseAndExtent(title,0,root.firstChild,1500);const data=new DataTransfer();const event=new ClipboardEvent('copy',{bubbles:true,cancelable:true,clipboardData:data});root.dispatchEvent(event);return {text:data.getData('text/plain'),prevented:event.defaultPrevented}});
 assert.equal(clippedCopy.prevented,true);assert.ok(clippedCopy.text.startsWith('Long text line 000'));assert.ok(clippedCopy.text.length>1000);assert.ok(!clippedCopy.text.includes('27.txt'));
 await page.evaluate(()=>getSelection().removeAllRanges());console.log('PASS cross-screen body-only TXT selection, reverse selection, and copy excludes title/footer');
 await back();await clickFile('24.html');await page.frameLocator('iframe').locator('h1').waitFor();await textSelection(page.frameLocator('iframe').locator('h1'),'HTML preview');await page.frameLocator('iframe').locator('body').evaluate(()=>getSelection().removeAllRanges());await page.frameLocator('iframe').locator('body').evaluate(()=>window.scrollTo(0,document.documentElement.scrollHeight));await page.waitForTimeout(300);await swipe(650,200);assert.equal(await title(),'25.bin');console.log('PASS static HTML iframe boundary gesture')
 await back();await clickFile('26.pdf');await page.locator('.pdf-page').first().waitFor({timeout:15000});assert.equal(await page.locator('.pdf-page').count(),3);await page.waitForFunction(()=>document.querySelector('canvas')?.width>10);console.log('PASS PDF 3 pages rendered');
 await page.screenshot({path:join(output,'mobile-pdf.png')}).catch(()=>{})
 await back();await clickFile('21.png');await page.getByRole('button',{name:'目录树',exact:true}).click();
 await page.locator('[data-tree-path="21.png"][aria-selected="true"]').waitFor();
 await page.locator('[data-tree-path="sub"]').click();await page.locator('[data-tree-path="sub/1.txt"]').click();
 await page.locator('.preview-title strong').filter({hasText:'1.txt'}).waitFor();assert.equal(await title(),'1.txt');await page.getByText('Nested',{exact:true}).waitFor();assert.match(await page.locator('.preview-title small').innerText(),/\/ 2 ·/);await page.waitForTimeout(300);
 await page.getByRole('button',{name:'目录树',exact:true}).click();
 await page.locator('[data-tree-path="sub/1.txt"][aria-selected="true"]').waitFor();await page.locator('[data-tree-path="1.mp4"]').click();
 await page.locator('.preview-title strong').filter({hasText:'1.mp4'}).waitFor();assert.equal(await title(),'1.mp4');await page.waitForFunction(()=>{const v=document.querySelector('video');return v&&v.currentTime>0&&!v.paused});
 console.log('PASS preview drawer: current highlight, lazy expand, cross-directory direct switch and autoplay')
 await back();await page.getByRole('button',{name:'设置'}).click();await page.getByText('包含子目录',{exact:true}).click();await page.getByRole('button',{name:'关闭设置'}).click();await page.locator('[data-path="sub/1.txt"]').waitFor();
 const recursivePaths=await page.locator('.file-item[data-path]').evaluateAll(items=>items.map(x=>x.getAttribute('data-path')).filter(x=>x!=='sub'));const nextRecursive=recursivePaths[recursivePaths.indexOf('sub/1.txt')+1].split('/').at(-1);
 await clickFile('21.png');await page.getByRole('button',{name:'目录树',exact:true}).click();await page.locator('[data-tree-path="sub"]').click();await page.locator('[data-tree-path="sub/1.txt"]').click();
 await page.locator('.preview-title strong').filter({hasText:'1.txt'}).waitFor();await page.getByText('Nested',{exact:true}).waitFor();assert.match(await page.locator('.preview-title small').innerText(),new RegExp('/ '+recursivePaths.length+' ·'));
 await page.waitForTimeout(350);await swipe(650,200);assert.equal(await title(),nextRecursive);await back();console.log('PASS recursive tree selection preserves the original swipe pool')
 const desktop=await browser.newPage({viewport:{width:1280,height:800}});await desktop.goto(base);await desktop.locator('.file-item').first().waitFor();await desktop.screenshot({path:join(output,'desktop-grid.png')}).catch(()=>{});await desktop.locator('[data-path="1.mp4"]').click();await desktop.keyboard.press('ArrowRight');assert.equal(await desktop.locator('.preview-title strong').innerText(),'2.mp4');await desktop.keyboard.press('Escape');await desktop.locator('.file-item').first().waitFor();console.log('PASS desktop keyboard and close')
 assert.deepEqual(errs,[]);console.log('PASS no page errors')
}catch(e){await page.screenshot({path:join(output,'browser-failure.png')}).catch(()=>{});throw e}finally{await browser.close()}
