<script setup lang="ts">
import {computed,onMounted,onUnmounted,reactive,ref,nextTick} from 'vue'
import type {FileEntry,Listing} from './types'
import {collator,icons} from './types'
const props=defineProps<{currentPath:string,rootName:string,selecting:boolean,error:string}>()
const emit=defineEmits<{close:[],select:[FileEntry]}>()
const directories=reactive(new Map<string,FileEntry[]>())
const expanded=reactive(new Set<string>(['']))
const loading=reactive(new Set<string>())
const errors=reactive(new Map<string,string>())
const panel=ref<HTMLElement|null>(null)
let dead=false
async function loadDir(path:string){
 if(dead||directories.has(path)||loading.has(path))return
 loading.add(path);errors.delete(path)
 try{
  const r=await fetch('/api/list?'+new URLSearchParams({dir:path,recursive:'0'}))
  if(!r.ok)throw new Error('无法读取目录')
  const data:Listing=await r.json()
  if(!dead)directories.set(path,data.entries.filter(e=>e.dir||e.kind!=='').sort((a,b)=>a.dir!==b.dir?(a.dir?-1:1):collator.compare(a.name,b.name)||a.name.localeCompare(b.name)))
 }catch(e){if(!dead)errors.set(path,String(e))}
 finally{loading.delete(path)}
}
async function toggle(path:string){if(expanded.has(path)){expanded.delete(path);return};expanded.add(path);await loadDir(path)}
type Row={entry:FileEntry,depth:number}
const rows=computed(()=>{const out:Row[]=[];const walk=(path:string,depth:number)=>{for(const entry of directories.get(path)||[]){out.push({entry,depth});if(entry.dir&&expanded.has(entry.path))walk(entry.path,depth+1)}};if(expanded.has(''))walk('',0);return out})
async function locate(){
 await loadDir('')
 const parts=props.currentPath.split('/');parts.pop();let path=''
 for(const part of parts){if(dead)return;path=path?path+'/'+part:part;expanded.add(path);await loadDir(path)}
 await nextTick();panel.value?.querySelector('.tree-row.current')?.scrollIntoView({block:'nearest'})
}
function keys(e:KeyboardEvent){if(e.key==='Escape'){e.preventDefault();emit('close')}}
onMounted(()=>{void locate();window.addEventListener('keydown',keys)})
onUnmounted(()=>{dead=true;window.removeEventListener('keydown',keys)})
</script>
<template>
  <div class="tree-overlay" role="presentation" @click.self="emit('close')">
    <aside class="tree-drawer" ref="panel" role="dialog" aria-modal="true" aria-label="目录树">
      <header class="tree-header"><div><h2>目录树</h2><small>点击文件直接切换预览</small></div><button class="tree-close" aria-label="关闭目录树" @click="emit('close')"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="m6 6 12 12M18 6 6 18"/></svg></button></header>
      <div class="tree-root"><button class="tree-row root-row" @click="toggle('')" :aria-expanded="expanded.has('')"><span class="tree-caret" :class="{expanded:expanded.has('')}">›</span><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7"><path d="M3 6h7l2 3h9v11H3z"/></svg><strong>{{rootName}}</strong></button></div>
      <div class="tree-content" role="tree" aria-label="文件与目录">
        <p v-if="loading.has('')" class="tree-message">正在读取目录…</p>
        <p v-if="errors.has('')" class="tree-message">{{errors.get('')}}</p>
        <template v-for="row in rows" :key="row.entry.path">
          <button v-if="row.entry.dir" class="tree-row" role="treeitem" :aria-expanded="expanded.has(row.entry.path)" :data-tree-path="row.entry.path" :style="{paddingLeft:(row.depth*16+10)+'px'}" @click="toggle(row.entry.path)">
            <span class="tree-caret" :class="{expanded:expanded.has(row.entry.path)}">›</span><svg class="tree-folder-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7"><path d="M3 6h7l2 3h9v11H3z"/></svg><span class="tree-label">{{row.entry.name}}</span><small v-if="loading.has(row.entry.path)">…</small>
          </button>
          <button v-else class="tree-row tree-file" role="treeitem" :aria-selected="row.entry.path===currentPath" :class="{current:row.entry.path===currentPath}" :data-tree-path="row.entry.path" :style="{paddingLeft:(row.depth*16+29)+'px'}" :disabled="selecting" @click="emit('select',row.entry)">
            <span class="tree-file-icon">{{icons[row.entry.kind]||'FILE'}}</span><span class="tree-label">{{row.entry.name}}</span><span v-if="row.entry.path===currentPath" class="tree-current-mark">●</span>
          </button>
          <p v-if="row.entry.dir&&expanded.has(row.entry.path)&&errors.has(row.entry.path)" class="tree-message" :style="{paddingLeft:(row.depth*16+29)+'px'}">{{errors.get(row.entry.path)}}</p>
        </template>
      </div>
      <p v-if="error" class="tree-error" role="status">{{error}}</p>
      <p v-else-if="selecting" class="tree-error" role="status">正在切换…</p>
    </aside>
  </div>
</template>
