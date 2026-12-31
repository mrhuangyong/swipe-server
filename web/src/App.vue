<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch, nextTick } from 'vue'
import type { FileEntry, Listing } from './types'
import { collator, formatSize, icons, rawURL, typeName } from './types'
import VideoThumb from "./VideoThumb.vue"
import Preview from './Preview.vue'
import DirectoryDrawer from './DirectoryDrawer.vue'
const getPref=(key:string, fallback:string)=>{try{return localStorage.getItem('swipe-'+key)||fallback}catch{return fallback}}
const savePref=(key:string,val:string)=>{try{localStorage.setItem('swipe-'+key,val)}catch{}}
const sortBy=ref(getPref('sort','name')), descending=ref(getPref('descending','false')==='true')
const grid=ref(getPref('view','grid')==='grid'), recursive=ref(getPref('recursive','false')==='true')
const autoPlay=ref(getPref('autoplay','true')==='true')
watch([sortBy,descending,grid,recursive,autoPlay],()=>{savePref('sort',sortBy.value);savePref('descending',String(descending.value));savePref('view',grid.value?'grid':'list');savePref('recursive',String(recursive.value));savePref('autoplay',String(autoPlay.value))})
const siteTitle=ref('swipe'),allowDownload=ref(false)
const drawerOpen=ref(false),treeSelecting=ref(false),treeError=ref('')
const directory=ref(''), rootName=ref('文件'), entries=ref<FileEntry[]>([]), selected=ref(''), search=ref(''), filter=ref('all'), loading=ref(false), error=ref(''), listPane=ref<HTMLElement|null>(null), showSettings=ref(false)
const thumbnailErrors=ref(new Set<string>()), loadSequence=ref(0)
const crumbs=computed(()=>directory.value.split('/').filter(Boolean).map((name,i,parts)=>({name,path:parts.slice(0,i+1).join('/')})))
const visible=computed(()=>{let q=search.value.trim().toLocaleLowerCase();return entries.value.filter(e=>(!q||e.path.toLocaleLowerCase().includes(q))&&(e.dir||filter.value==='all'||e.kind===filter.value)).sort((a,b)=>{if(a.dir!==b.dir)return a.dir?-1:1;let n=sortBy.value==='modified'?a.modified-b.modified:sortBy.value==='size'?a.size-b.size:collator.compare(a.name,b.name);if(!n)n=collator.compare(a.path,b.path)||a.path.localeCompare(b.path);return descending.value?-n:n})})
const files=computed(()=>visible.value.filter(e=>!e.dir))
const currentIndex=computed(()=>files.value.findIndex(e=>e.path===selected.value))
const active=computed(()=>currentIndex.value<0?null:files.value[currentIndex.value])
const breadcrumbsLabel=computed(()=>directory.value||rootName.value)
const countLabel=computed(()=>visible.value.filter(e=>e.dir).length+' 个文件夹 · '+files.value.length+' 个文件')
function updateURL(mode:'push'|'replace'='replace'){const p=new URLSearchParams();if(directory.value)p.set('dir',directory.value);if(selected.value)p.set('file',selected.value);const url='/'+(p.size?'?'+p.toString():'');history[mode==='push'?'pushState':'replaceState']({swipe:true,preview:!!selected.value},'',url)}
async function load(dir:string, target=''){startAtEnd.value=false;const seq=++loadSequence.value;loading.value=true;error.value='';directory.value=dir;selected.value='';try{const qs=new URLSearchParams({dir,recursive:recursive.value?'1':'0'});const response=await fetch('/api/list?'+qs);if(!response.ok)throw new Error(await response.text());const data:Listing=await response.json();if(seq!==loadSequence.value)return;entries.value=data.entries;rootName.value=data.name;allowDownload.value=!!data.downloadAllowed;siteTitle.value=data.title||'swipe';document.title=data.title||'Swipe';directory.value=data.directory;thumbnailErrors.value=new Set();if(target&&entries.value.some(e=>!e.dir&&e.path===target)){search.value='';filter.value='all';selected.value=target}}catch(e){if(seq===loadSequence.value){entries.value=[];error.value=String(e)}}finally{if(seq===loadSequence.value)loading.value=false}}
async function go(dir:string){search.value='';filter.value='all';await load(dir);updateURL('push');await nextTick();listPane.value?.scrollTo(0,0)}
function parent(){const parts=directory.value.split('/');parts.pop();go(parts.join('/'))}
function open(e:FileEntry){if(e.dir){go(e.path);return}startAtEnd.value=false;selected.value=e.path;updateURL('push')}
function openTree(){treeError.value='';drawerOpen.value=true}
async function selectTree(entry:FileEntry){
 if(treeSelecting.value||entry.dir)return
 if(entry.path===selected.value){drawerOpen.value=false;return}
 treeSelecting.value=true;treeError.value=''
 try{
  const parent=entry.path.split('/').slice(0,-1).join('/')
  if(parent!==directory.value||!entries.value.some(e=>e.path===entry.path)){
   const response=await fetch('/api/list?'+new URLSearchParams({dir:parent,recursive:recursive.value?'1':'0'}))
   if(!response.ok)throw new Error('无法读取目标目录')
   const data:Listing=await response.json();if(!data.entries.some(e=>e.path===entry.path&&!e.dir))throw new Error('文件已不存在')
   directory.value=data.directory;entries.value=data.entries;rootName.value=data.name;allowDownload.value=!!data.downloadAllowed
  }
  search.value='';filter.value='all';startAtEnd.value=false;selected.value=entry.path;updateURL();drawerOpen.value=false
 }catch(e){treeError.value=String(e)}finally{treeSelecting.value=false}
}
function step(dir:number){const next=currentIndex.value+dir;if(next<0||next>=files.value.length)return;startAtEnd.value=dir<0;selected.value=files.value[next].path;updateURL()}
function close(){drawerOpen.value=false;selected.value='';updateURL();nextTick(()=>document.querySelector<HTMLElement>('[data-path="'+CSS.escape(lastViewed.value)+'"]')?.focus({preventScroll:true}))}
const startAtEnd=ref(false);const lastViewed=ref('');watch(selected,v=>{if(v)lastViewed.value=v})
async function readRoute(){startAtEnd.value=false;const p=new URLSearchParams(location.search);const dir=p.get('dir')||'';const target=p.get('file')||'';if(dir===directory.value&&entries.value.length&&(!target||entries.value.some(e=>e.path===target))){if(target){search.value='';filter.value='all'}selected.value=target;return}await load(dir,target)}
function refresh(){load(directory.value,selected.value)}
watch(recursive,()=>{refresh()})
onMounted(()=>{readRoute();window.addEventListener('popstate',readRoute)})
onUnmounted(()=>window.removeEventListener('popstate',readRoute))
function badThumb(path:string){const s=new Set(thumbnailErrors.value);s.add(path);thumbnailErrors.value=s}
function dateStr(n:number){return new Date(n).toLocaleDateString('zh-CN',{month:'2-digit',day:'2-digit',year:'numeric'})}
</script>
<template>
 <div class="app-shell">
  <header class="app-header"><div class="brand"><span class="logo-mark"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="M4 6h6l2 3h8v11H4z"/><path d="m12 12-3 3 3 3m3-3h-6"/></svg></span><strong class="site-title" :title="siteTitle">{{siteTitle}}</strong><span class="read-only">本地 · 只读</span></div><button class="icon-button" title="设置" aria-label="设置" @click="showSettings=!showSettings"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8"><path d="M4 7h16M4 17h16"/><circle cx="9" cy="7" r="3" fill="var(--surface)"/><circle cx="15" cy="17" r="3" fill="var(--surface)"/></svg></button></header>
  <main class="browser" ref="listPane" v-show="!active">
   <nav class="breadcrumbs" aria-label="目录"><button @click="go('')">{{rootName}}</button><template v-for="c in crumbs" :key="c.path"><span>›</span><button @click="go(c.path)">{{c.name}}</button></template></nav>
   <div class="folder-head"><div><h1>{{directory.split('/').at(-1)||rootName}}</h1><p>{{countLabel}}</p></div><button v-if="directory" class="text-button" @click="parent">‹ 上一级</button><button class="icon-button" @click="refresh" title="刷新" aria-label="刷新"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round"><path d="M20 11a8 8 0 1 0-2.3 5.7M20 4v7h-7"/></svg></button></div>
   <div class="toolbar"><label class="search"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8"><circle cx="10" cy="10" r="6"/><path d="m15 15 5 5"/></svg><input v-model="search" type="search" placeholder="搜索文件名"></label><div class="toolbar-end"><label class="select-wrap"><select v-model="sortBy" aria-label="排序方式"><option value="name">名称</option><option value="modified">修改时间</option><option value="size">大小</option></select></label><button class="icon-button" @click="descending=!descending" :title="descending?'降序':'升序'" aria-label="切换升降序"><span style="font-size:19px">{{descending?'↓':'↑'}}</span></button><button class="icon-button" @click="grid=!grid" :title="grid?'列表':'网格'" aria-label="切换显示方式"><svg v-if="grid" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8"><path d="M8 5h13M8 12h13M8 19h13"/><path d="M3 5h1M3 12h1M3 19h1"/></svg><svg v-else viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8"><rect x="3" y="3" width="7" height="7" rx="1"/><rect x="14" y="3" width="7" height="7" rx="1"/><rect x="3" y="14" width="7" height="7" rx="1"/><rect x="14" y="14" width="7" height="7" rx="1"/></svg></button></div></div>
   <div class="types"><button v-for="t in [{k:'all',n:'全部'},{k:'image',n:'图片'},{k:'video',n:'视频'},{k:'audio',n:'音频'},{k:'pdf',n:'PDF'},{k:'markdown',n:'Markdown'},{k:'text',n:'文本'},{k:'html',n:'网页'},{k:'other',n:'其他'}]" :key="t.k" :class="{chosen:filter===t.k}" @click="filter=t.k">{{t.n}}</button></div>
   <div v-if="loading" class="empty">正在读取目录…</div><div v-else-if="error" class="empty"><strong>无法打开目录</strong><p>{{error}}</p><button class="text-button" @click="go('')">返回根目录</button></div><div v-else-if="!visible.length" class="empty">这里没有符合条件的文件</div>
   <div v-else :class="grid?'file-grid':'file-list'">
    <button v-for="e in visible" :key="e.path" :data-path="e.path" class="file-item" @click="open(e)" :title="e.path">
     <div class="thumb" :class="'kind-'+e.kind"><img v-if="e.kind==='image'&&!thumbnailErrors.has(e.path)" :src="rawURL(e.path)" alt="" loading="lazy" @error="badThumb(e.path)"><VideoThumb v-else-if="e.kind==='video'" :url="rawURL(e.path)"/><span v-else-if="e.dir" class="folder-icon"><svg viewBox="0 0 48 40" fill="none"><path d="M3 9a5 5 0 0 1 5-5h12l5 7h15a5 5 0 0 1 5 5v16a5 5 0 0 1-5 5H8a5 5 0 0 1-5-5z" fill="#6f9fe5"/><path d="M3 16h42v16a5 5 0 0 1-5 5H8a5 5 0 0 1-5-5z" fill="#8eb8f0"/></svg></span><span v-else class="type-icon">{{icons[e.kind]||'FILE'}}</span><span v-if="e.kind==='video'" class="file-badge">VIDEO</span></div>
     <div class="file-details"><strong>{{e.name}}</strong><small v-if="recursive&&e.path.includes('/')&&!e.dir">{{e.path.substring(0,e.path.lastIndexOf('/'))}}</small><small v-else>{{e.dir?'文件夹':typeName[e.kind]+' · '+formatSize(e.size)}}</small></div><span v-if="!grid&&!e.dir" class="modified">{{dateStr(e.modified)}}</span>
    </button>
   </div>
  </main>
  <div v-if="showSettings" class="modal-backdrop" @click.self="showSettings=false"><section class="settings"><div class="setting-title"><h2>浏览设置</h2><button class="icon-button" @click="showSettings=false" aria-label="关闭设置">✕</button></div><label class="setting-row"><span><strong>包含子目录</strong><small>文件列表与滑动序列一起递归浏览</small></span><input type="checkbox" v-model="recursive"></label><label class="setting-row"><span><strong>自动播放视频</strong><small>根据浏览器播放权限自动尝试</small></span><input type="checkbox" v-model="autoPlay"></label><p class="setting-note">使用上下滑动切换文件。长文档先滑到边界，下一次滑动才切换。</p></section></div>
  <Preview v-if="active" :entry="active" :position="currentIndex" :total="files.length" :auto-play="autoPlay" :start-at-end="startAtEnd" :allow-download="allowDownload" :tree-open="drawerOpen" @tree="openTree" @step="step" @close="close"/>
  <Transition name="tree"><DirectoryDrawer v-if="active&&drawerOpen" :current-path="selected" :root-name="rootName" :selecting="treeSelecting" :error="treeError" @close="drawerOpen=false" @select="selectTree"/></Transition>
 </div>
</template>
