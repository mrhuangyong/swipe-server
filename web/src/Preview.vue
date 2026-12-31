<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, ref, watch, defineAsyncComponent } from 'vue'
import type { FileEntry } from './types'
import { formatSize, rawURL, typeName } from './types'
import MarkdownIt from 'markdown-it'
import DOMPurify from 'dompurify'
const PdfView=defineAsyncComponent(()=>import('./PdfView.vue'))
const props=defineProps<{entry:FileEntry,position:number,total:number,autoPlay:boolean,startAtEnd:boolean,allowDownload:boolean,treeOpen:boolean}>()
const emit=defineEmits<{step:[number],close:[],tree:[]}>()
const pane=ref<HTMLElement|null>(null), video=ref<HTMLVideoElement|null>(null), audio=ref<HTMLAudioElement|null>(null), iframe=ref<HTMLIFrameElement|null>(null)
const text=ref(''), waiting=ref(false), failure=ref(''), hint=ref(''), edgeTop=ref(true), edgeBottom=ref(false)
const url=computed(()=>rawURL(props.entry.path)), isDocument=computed(()=>['text','markdown','pdf','html'].includes(props.entry.kind))
const md=new MarkdownIt({html:false,linkify:true,breaks:true})
const rendered=computed(()=>{const sanitized=DOMPurify.sanitize(md.render(text.value),{FORBID_TAGS:['iframe','form','script','style'],FORBID_ATTR:['style']});const template=document.createElement('template');template.innerHTML=sanitized;const doc=template.content;for(const el of doc.querySelectorAll('img')){let src=el.getAttribute('src')||'';try{const target=new URL(src,location.origin+url.value);if(target.origin===location.origin&&target.pathname.startsWith('/file/'))el.src=target.href;else if(!src.startsWith('data:image/'))el.removeAttribute('src')}catch{el.removeAttribute('src')}}for(const a of doc.querySelectorAll('a')){let href=a.getAttribute('href')||'';if(href.startsWith('#'))continue;try{a.href=new URL(href,location.origin+url.value).href;a.target='_blank';a.rel='noopener noreferrer'}catch{a.removeAttribute('href')}}// Build trusted controls after sanitizing the user-supplied Markdown.
 for(const pre of doc.querySelectorAll('pre')){if(!pre.querySelector(':scope > code'))continue;const wrapper=document.createElement('div');wrapper.className='code-block';const toolbar=document.createElement('div');toolbar.className='code-toolbar';const button=document.createElement('button');button.type='button';button.className='code-copy';button.setAttribute('aria-label','复制代码块');button.title='复制代码块';toolbar.append(button);pre.replaceWith(wrapper);wrapper.append(toolbar,pre)}
 return template.innerHTML})
let abort:AbortController|null=null, hintTimer=0, lastSwitch=0
let pendingEnd=false
const fallbackMuted=ref(false)
let preferredMuted=false,preferredVolume=1
function volumeChanged(e:Event){const v=e.target as HTMLVideoElement;if(v!==video.value)return;preferredVolume=v.volume;if(fallbackMuted.value){if(!v.muted){fallbackMuted.value=false;preferredMuted=false}}else{preferredMuted=v.muted}}
async function playVideo(signal:AbortSignal){
 const v=video.value;if(!v||signal.aborted)return
 v.muted=preferredMuted;v.volume=preferredVolume
 try{await v.play()}catch(e){
  if(signal.aborted||v!==video.value||v.muted)return
  if(e instanceof DOMException&&e.name==='NotAllowedError'){fallbackMuted.value=true;v.muted=true;try{await v.play()}catch{}}
 }
}
function unmuteVideo(){const v=video.value;if(!v)return;fallbackMuted.value=false;preferredMuted=false;v.muted=false;void v.play().catch(()=>{if(v===video.value){fallbackMuted.value=true;v.muted=true;void v.play().catch(()=>{})}})}

let frameClean:(()=>void)|null=null
function flash(s:string){hint.value=s;window.clearTimeout(hintTimer);hintTimer=window.setTimeout(()=>hint.value='',1400)}
function scrollElement():Element|null{if(props.entry.kind==='html'){try{return iframe.value?.contentDocument?.scrollingElement||null}catch{return null}}return pane.value}
function documentReady(){if(pendingEnd){const el=scrollElement();if(el&&el.scrollHeight>0){el.scrollTop=el.scrollHeight;pendingEnd=false}}boundaries()}
function boundaries(){const e=scrollElement();if(!isDocument.value||!e){edgeTop.value=true;edgeBottom.value=true;return}edgeTop.value=e.scrollTop<=3;edgeBottom.value=e.scrollTop+e.clientHeight>=e.scrollHeight-3}
function forward(d:number){if(Date.now()-lastSwitch<290)return;const next=props.position+d;if(next<0||next>=props.total){flash(d>0?'已经是最后一个文件':'已经是第一个文件');return}lastSwitch=Date.now();emit('step',d)}
// Keep native text selection and copy independent of file-download policy.
function eventElement(e:Event):Element|null{const target=e.target as Node|null;return target?.nodeType===1?target as Element:target?.parentElement||null}
function textSurface(e:Event){const el=eventElement(e);if(!el)return false;if(props.entry.kind==='html'){try{return el.ownerDocument===iframe.value?.contentDocument}catch{return false}}return ['text','markdown'].includes(props.entry.kind)&&!!el.closest('.reading')}
function readingRoot(){return pane.value?.querySelector<HTMLElement>('.reading')||null}
// Text selection handles may cross the fixed app bars during a mobile scroll.
// Clamp only escaped endpoints, preserving direction and valid native ranges.
function clampReadingSelection():boolean{
 const root=readingRoot(),selected=document.getSelection()
 if(!root||!selected||selected.isCollapsed||!selected.rangeCount)return false
 const range=selected.getRangeAt(0)
 if(!range.intersectsNode(root))return false
 const startInside=root.contains(range.startContainer),endInside=root.contains(range.endContainer)
 if(startInside&&endInside)return false
 const backwards=selected.anchorNode===range.endContainer&&selected.anchorOffset===range.endOffset
 const clipped=range.cloneRange()
 if(!startInside)clipped.setStart(root,0)
 if(!endInside)clipped.setEnd(root,root.childNodes.length)
 if(backwards)selected.setBaseAndExtent(clipped.endContainer,clipped.endOffset,clipped.startContainer,clipped.startOffset)
 else selected.setBaseAndExtent(clipped.startContainer,clipped.startOffset,clipped.endContainer,clipped.endOffset)
 return true
}
function copyReadingSelection(e:ClipboardEvent){
 // Copy may occur before the asynchronous selectionchange notification.
 if(clampReadingSelection()&&e.clipboardData){
  e.clipboardData.setData('text/plain',document.getSelection()?.toString()||'')
  e.preventDefault()
 }
}
// HTTP LAN pages usually lack the secure-context Clipboard API.
function legacyCopy(value:string):boolean{
 const active=document.activeElement,selection=document.getSelection(),ranges:Range[]=[]
 if(selection)for(let i=0;i<selection.rangeCount;i++)ranges.push(selection.getRangeAt(i).cloneRange())
 const backward=!!selection&&ranges.length===1&&selection.anchorNode===ranges[0].endContainer&&selection.anchorOffset===ranges[0].endOffset
 const input=document.createElement('textarea');input.value=value;input.readOnly=true;input.tabIndex=-1;input.setAttribute('aria-hidden','true');input.style.cssText='position:fixed;left:0;top:0;width:1px;height:1px;opacity:0;pointer-events:none;font-size:16px'
 document.body.append(input)
 try{selection?.removeAllRanges();input.focus({preventScroll:true});input.select();input.setSelectionRange(0,value.length);return document.execCommand('copy')}catch{return false}
 finally{input.remove();if(active instanceof HTMLElement&&active.isConnected)active.focus({preventScroll:true});selection?.removeAllRanges();if(selection&&ranges.every(r=>r.startContainer.isConnected&&r.endContainer.isConnected)){if(backward){const r=ranges[0];selection.setBaseAndExtent(r.endContainer,r.endOffset,r.startContainer,r.startOffset)}else for(const range of ranges)selection.addRange(range)}}
}
async function copyCode(e:MouseEvent){
 const button=eventElement(e)?.closest<HTMLButtonElement>('button.code-copy')
 if(!button||!(e.currentTarget as HTMLElement)?.contains(button))return
 const code=button.closest('.code-block')?.querySelector('pre > code')
 if(!code)return
 const value=code.textContent||''
 let ok=false
 if(window.isSecureContext&&navigator.clipboard?.writeText){try{await navigator.clipboard.writeText(value);ok=true}catch{}}
 if(!ok)ok=legacyCopy(value)
 if(button.isConnected)flash(ok?'已复制代码块':'复制失败，请长按选择正文复制')
}
function selectionActive(){if(!isDocument.value)return false;try{const doc=props.entry.kind==='html'?iframe.value?.contentDocument:document;const selected=doc?.getSelection();if(!selected||selected.isCollapsed||!selected.rangeCount)return false;const root=readingRoot();return props.entry.kind==='html'?!!selected.toString():!!root&&selected.getRangeAt(0).intersectsNode(root)}catch{return false}}
let gesture:{x:number,y:number,top:boolean,bottom:boolean,ignore:boolean,textual:boolean,started:number,moved:boolean}|null=null
function startGesture(e:TouchEvent){if(e.touches.length!==1){gesture=null;return}boundaries();const t=e.touches[0];const el=eventElement(e);const isControl=!!el?.closest('button,input,select,a,textarea');const media=video.value||audio.value;const rect=media?.getBoundingClientRect();const onControls=!!(media&&rect&&el===media&&t.clientY>rect.bottom-52);gesture={x:t.clientX,y:t.clientY,top:edgeTop.value,bottom:edgeBottom.value,ignore:isControl||onControls||selectionActive(),textual:textSurface(e),started:performance.now(),moved:false}}
function moveGesture(e:TouchEvent){const g=gesture;if(!g||g.ignore)return;if(e.touches.length!==1||selectionActive()){g.ignore=true;return}const t=e.touches[0];if(!g.moved&&Math.hypot(t.clientX-g.x,t.clientY-g.y)>10){g.moved=true;if(g.textual&&performance.now()-g.started>=350)g.ignore=true}}
function endGesture(e:TouchEvent){const g=gesture;gesture=null;if(!g||g.ignore||selectionActive()||!e.changedTouches.length)return;if(g.textual&&!g.moved&&performance.now()-g.started>=350)return;const t=e.changedTouches[0];const dy=t.clientY-g.y,dx=t.clientX-g.x;if(Math.abs(dy)<56||Math.abs(dy)<Math.abs(dx)*1.3)return;const d=dy<0?1:-1;if(d>0?g.bottom:g.top)forward(d);else{boundaries();if(d>0?edgeBottom.value:edgeTop.value)flash(d>0?'再上滑一次，查看下一文件':'再下滑一次，查看上一文件')}}
function cancelGesture(){gesture=null}
let lastWheel=0,wheelLock=0
function wheel(e:WheelEvent){if(selectionActive()||e.ctrlKey||Math.abs(e.deltaY)<Math.abs(e.deltaX)||!e.deltaY)return;const now=Date.now(),newBurst=now-lastWheel>230;lastWheel=now;if(now-wheelLock<400)return;boundaries();const at=e.deltaY>0?edgeBottom.value:edgeTop.value;if(!at)return;if(isDocument.value&&!newBurst)return;if(Math.abs(e.deltaY)>15){e.preventDefault();wheelLock=now;forward(e.deltaY>0?1:-1)}}
function keys(e:KeyboardEvent){if(props.treeOpen||e.defaultPrevented||e.ctrlKey||e.metaKey||e.altKey||['INPUT','TEXTAREA','SELECT','VIDEO','AUDIO'].includes((e.target as HTMLElement)?.tagName))return;if(e.key==='Escape'){emit('close');return}if(selectionActive())return;if(e.key==='ArrowRight'){e.preventDefault();forward(1)}else if(e.key==='ArrowLeft'){e.preventDefault();forward(-1)}else if(e.key==='ArrowDown'||e.key==='ArrowUp'){boundaries();const d=e.key==='ArrowDown'?1:-1;if(d>0?edgeBottom.value:edgeTop.value){e.preventDefault();forward(d)}}}
function contextMenu(e:Event){
 const el=eventElement(e)
 if(selectionActive()||(textSurface(e)&&!el?.closest('img,video,audio,source'))){if(gesture)gesture.ignore=true;return}
 if(!props.allowDownload)e.preventDefault()
}
function frameLoaded(){frameClean?.();try{const doc=iframe.value?.contentDocument;if(!doc)return;doc.addEventListener('touchstart',startGesture,{passive:true});doc.addEventListener('touchmove',moveGesture,{passive:true});doc.addEventListener('touchend',endGesture,{passive:true});doc.addEventListener('touchcancel',cancelGesture);doc.addEventListener('scroll',boundaries,{passive:true});doc.addEventListener('keydown',keys);doc.addEventListener('wheel',wheel,{passive:false});doc.addEventListener('contextmenu',contextMenu);frameClean=()=>{doc.removeEventListener('touchstart',startGesture);doc.removeEventListener('touchmove',moveGesture);doc.removeEventListener('touchend',endGesture);doc.removeEventListener('touchcancel',cancelGesture);doc.removeEventListener('scroll',boundaries);doc.removeEventListener('keydown',keys);doc.removeEventListener('wheel',wheel);doc.removeEventListener('contextmenu',contextMenu)};documentReady()}catch{failure.value='此网页的原生预览无法检测滚动边界，请使用切换按钮'}}
async function load(){video.value?.pause();audio.value?.pause();fallbackMuted.value=false;abort?.abort();frameClean?.();frameClean=null;gesture=null;pendingEnd=props.startAtEnd&&isDocument.value;failure.value='';text.value='';waiting.value=false;hint.value='';lastWheel=0;abort=new AbortController();const signal=abort.signal;await nextTick();pane.value?.scrollTo(0,0);boundaries();
 if(['text','markdown'].includes(props.entry.kind)){if(props.entry.size>25*1024*1024){failure.value=props.allowDownload?'文件过大，不适合直接文本预览，请下载查看。':'文件过大，无法直接预览，当前服务未启用下载。';return}waiting.value=true;try{const r=await fetch(url.value,{signal});if(!r.ok)throw new Error('读取失败');const value=await r.text();if(!signal.aborted)text.value=value}catch(e){if(!signal.aborted)failure.value=String(e)}finally{if(!signal.aborted){waiting.value=false;await nextTick();documentReady()}}}
 else if(props.entry.kind==='video'&&props.autoPlay){await nextTick();void playVideo(signal)}
}
watch(()=>props.entry.path,load,{immediate:true})
onMounted(()=>{window.addEventListener('keydown',keys);window.addEventListener('resize',boundaries);document.addEventListener('selectionchange',clampReadingSelection);document.addEventListener('copy',copyReadingSelection)})
onUnmounted(()=>{abort?.abort();frameClean?.();window.removeEventListener('keydown',keys);window.removeEventListener('resize',boundaries);document.removeEventListener('selectionchange',clampReadingSelection);document.removeEventListener('copy',copyReadingSelection);clearTimeout(hintTimer)})
function badMedia(){failure.value=props.allowDownload?'当前浏览器不支持此文件的编码或格式，可下载原文件。':'当前浏览器不支持此文件的编码或格式，下载已关闭。'}
</script>
<template>
 <section class="preview" :class="{document:isDocument,'no-download':!allowDownload}" @contextmenu="contextMenu" @touchstart.passive="startGesture" @touchmove.passive="moveGesture" @touchend.passive="endGesture" @touchcancel="cancelGesture" @wheel="wheel">
  <header class="preview-head"><button class="p-icon" @click="emit('close')" aria-label="返回文件列表"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><path d="m15 5-7 7 7 7"/></svg></button><div class="preview-title"><strong>{{entry.name}}</strong><small>{{position+1}} / {{total}} · {{typeName[entry.kind]}} · {{formatSize(entry.size)}}</small></div><button class="p-icon" @click="emit('tree')" aria-label="目录树" title="目录树"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M4 5h6l2 3h8v12H4z"/><path d="M8 12h8M8 16h8"/></svg></button><a v-if="allowDownload" class="p-icon" :href="url+'?download=1'" :download="entry.name" title="下载" aria-label="下载"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round"><path d="M12 3v12m-5-5 5 5 5-5M4 17v4h16v-4"/></svg></a></header>
  <div class="preview-stage"><Transition :name="startAtEnd?'swipe-backward':'swipe-forward'"><main class="preview-pane" :key="entry.path" ref="pane" :class="{scrollable:isDocument,'media-pane':!isDocument}" @scroll.passive="boundaries">
   <div v-if="failure" class="preview-empty"><strong>{{failure}}</strong><a v-if="allowDownload" :href="url+'?download=1'" :download="entry.name">下载原文件</a></div>
   <div v-else-if="waiting" class="preview-empty">正在读取文件…</div>
   <img v-else-if="entry.kind==='image'" :key="entry.path" class="media-image" :src="url" :alt="entry.name" draggable="false" @error="badMedia">
   <video v-else-if="entry.kind==='video'" :key="entry.path" ref="video" class="media-video" :src="url" controls :controlslist="allowDownload?undefined:'nodownload'" playsinline preload="metadata" :autoplay="autoPlay" @volumechange="volumeChanged" @error="badMedia"></video>
   <div v-else-if="entry.kind==='audio'" class="audio-card"><span>♫</span><h2>{{entry.name}}</h2><audio ref="audio" :key="entry.path" :src="url" controls :controlslist="allowDownload?undefined:'nodownload'" preload="metadata" @error="badMedia"></audio></div>
   <article v-else-if="entry.kind==='markdown'" class="reading markdown" :key="entry.path" @click="copyCode" v-html="rendered"></article>
   <pre v-else-if="entry.kind==='text'" class="reading plain-text" :key="entry.path">{{text}}</pre>
   <PdfView v-else-if="entry.kind==='pdf'" :key="entry.path" :url="url" @error="(s:string)=>failure=s" @layout="documentReady"/>
   <iframe v-else-if="entry.kind==='html'" :key="entry.path" ref="iframe" class="html-frame" :src="url" sandbox="allow-same-origin" @load="frameLoaded" :title="entry.name"></iframe>
   <div v-else class="preview-empty"><span class="large-file-icon">FILE</span><strong>{{allowDownload?'浏览器无法直接预览该文件':'浏览器无法直接预览，当前服务未启用下载'}}</strong><a v-if="allowDownload" :href="url+'?download=1'" :download="entry.name">下载原文件</a></div>
  </main></Transition><button v-if="fallbackMuted&&entry.kind==='video'" class="sound-button" @click="unmuteVideo" aria-label="开启视频声音">🔇 开启声音</button></div>
  <div v-if="hint" class="gesture-hint" role="status">{{hint}}</div>
  <footer class="preview-footer"><button :disabled="position===0" @click="forward(-1)" class="nav-button"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="m6 14 6-6 6 6"/></svg>上一文件</button><span class="footer-hint">{{isDocument?(edgeBottom?'底部 · 再上滑切换':edgeTop?'顶部 · 下滑上一文件':'阅读至边界后继续滑动'):'上滑下一文件 · 下滑上一文件'}}</span><button :disabled="position+1===total" @click="forward(1)" class="nav-button">下一文件<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="m6 10 6 6 6-6"/></svg></button></footer>
 </section>
</template>
