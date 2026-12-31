import {cpSync,mkdirSync,existsSync} from 'node:fs'
mkdirSync('dist/pdf',{recursive:true})
for(const d of ['cmaps','standard_fonts','wasm'])if(existsSync('node_modules/pdfjs-dist/'+d))cpSync('node_modules/pdfjs-dist/'+d,'dist/pdf/'+d,{recursive:true})
