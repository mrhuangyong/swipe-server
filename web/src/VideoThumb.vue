<script setup lang="ts">
import {onMounted,onUnmounted,ref} from 'vue'
const props=defineProps<{url:string}>()
const shell=ref<HTMLElement|null>(null), still=ref('')
let observer:IntersectionObserver|null=null,v:HTMLVideoElement|null=null,timer=0,dead=false
function release(){if(v){v.pause();v.removeAttribute('src');v.load();v=null}clearTimeout(timer)}
function capture(){if(!v||dead||!v.videoWidth||!v.videoHeight)return;try{const c=document.createElement('canvas');c.width=260;c.height=Math.round(c.width*v.videoHeight/v.videoWidth);if(c.height>360){c.height=360;c.width=Math.round(c.height*v.videoWidth/v.videoHeight)}c.getContext('2d')?.drawImage(v,0,0,c.width,c.height);still.value=c.toDataURL('image/jpeg',.72)}catch{}release()}
function load(){if(dead||v||still.value)return;v=document.createElement('video');v.muted=true;v.playsInline=true;v.preload='metadata';v.onloadedmetadata=()=>{if(!v)return;try{v.currentTime=Math.min(.7,v.duration/3||0)}catch{capture()}};v.onseeked=capture;v.onloadeddata=()=>{if(v&&v.currentTime===0&&v.duration<.7)capture()};v.onerror=release;v.src=props.url;timer=window.setTimeout(release,6000)}
onMounted(()=>{observer=new IntersectionObserver(e=>{if(e.some(x=>x.isIntersecting)){load();observer?.disconnect()}},{rootMargin:'80px'});if(shell.value)observer.observe(shell.value)})
onUnmounted(()=>{dead=true;observer?.disconnect();release()})
</script>
<template><div class="video-thumb" ref="shell"><img v-if="still" :src="still" alt=""><span v-else class="type-icon">▶</span><span v-if="still" class="play-overlay">▶</span></div></template>
<style scoped>.video-thumb{width:100%;height:100%;display:grid;place-items:center;position:relative}.video-thumb img{object-fit:cover;display:block;width:100%;height:100%}.play-overlay{position:absolute;left:50%;top:50%;transform:translate(-50%,-50%);width:34px;height:34px;display:grid;place-items:center;border-radius:50%;background:#1119;color:#fff;font-size:14px}</style>
