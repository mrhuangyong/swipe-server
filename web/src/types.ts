export interface FileEntry { name:string; path:string; dir:boolean; size:number; modified:number; mime:string; kind:string }
export interface Listing { directory:string; name:string; entries:FileEntry[]; downloadAllowed:boolean; title:string }
export const rawURL=(path:string)=>'/file/'+path.split('/').map(encodeURIComponent).join('/')
export const icons:Record<string,string>={folder:'▰',image:'▧',video:'▶',audio:'♫',pdf:'PDF',markdown:'MD',text:'TXT',html:'HTML',other:'FILE'}
export const typeName:Record<string,string>={folder:'文件夹',image:'图片',video:'视频',audio:'音频',pdf:'PDF',markdown:'Markdown',text:'文本',html:'网页',other:'文件'}
export function formatSize(n:number){if(n<1024)return n+' B';if(n<1048576)return (n/1024).toFixed(1)+' KB';if(n<1073741824)return(n/1048576).toFixed(1)+' MB';return(n/1073741824).toFixed(2)+' GB'}
export const collator=new Intl.Collator('zh-CN',{numeric:true,sensitivity:'base'})
