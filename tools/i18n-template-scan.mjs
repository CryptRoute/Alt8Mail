import fs from "node:fs";
import path from "node:path";
import { parse } from "../.i18n-tools/node_modules/acorn/dist/acorn.mjs";
const root=path.resolve(import.meta.dirname,"..");
const target=process.argv[2]||"public/app.js";
const source=fs.readFileSync(path.join(root,target),"utf8");
const ast=parse(source,{ecmaVersion:"latest",sourceType:"module",allowAwaitOutsideFunction:true});
const rows=[];
const english=(v)=>{
  const t=String(v||"").replace(/\s+/g," ").trim();
  if(t.length<3||!/[A-Za-z]{2,}/.test(t))return false;
  if(/^[\s\d.,:%+–—·/|-]+$/.test(t))return false;
  if(/^[a-z0-9_.:#\[\]-]+$/.test(t))return false;
  if(!/[A-Za-z]{2,}\s+[A-Za-z]{2,}/.test(t)&&!/^[A-Z][a-z]+[.!?]?$/.test(t))return false;
  return true;
};
function walk(node){
  if(!node||typeof node!=="object")return;
  if(Array.isArray(node)){for(const n of node)walk(n);return;}
  if(node.type==="TemplateLiteral"){
    for(const q of node.quasis){
      const raw=q.value.raw; if(!raw) continue;
      const found=[];
      // text between tags
      for(const m of raw.matchAll(/>([^<>]+)</g)) if(english(m[1])) found.push(m[1]);
      // attribute values for visible attributes
      for(const m of raw.matchAll(/\b(title|aria-label|placeholder|alt)="([^"]*)"/g)) if(english(m[2])) found.push(`${m[1]}=${m[2]}`);
      // leading text before first tag
      const first=raw.indexOf("<");
      if(first>0&&english(raw.slice(0,first))) found.push(raw.slice(0,first));
      // trailing text after last tag
      const last=raw.lastIndexOf(">");
      if(last>=0&&last+1<raw.length&&english(raw.slice(last+1))) found.push(raw.slice(last+1));
      if(found.length){
        const line=source.slice(0,node.start).split(/\r?\n/).length;
        rows.push({line,found:[...new Set(found.map(f=>f.replace(/\s+/g," ").trim()))]});
      }
    }
  }
  for(const k of Object.keys(node)){ if(k==="start"||k==="end"||k==="loc"||k==="range")continue; walk(node[k]); }
}
walk(ast);
console.log("template candidates",rows.length);
for(const r of rows){for(const f of r.found)console.log(`${r.line}\t${f.slice(0,160)}`);}
