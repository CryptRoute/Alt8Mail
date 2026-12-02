import fs from "node:fs";
import path from "node:path";
import { parse } from "../.i18n-tools/node_modules/acorn/dist/acorn.mjs";
const root=path.resolve(import.meta.dirname,"..");
const files=fs.readFileSync(path.join(root,"artifacts/js-modules.txt"),"utf8").split(/\r?\n/).filter(Boolean);
const rows=[];
const natural=(v)=>{
  if(typeof v!=="string"||v.length<3||v.length>240)return false;
  if(/[<>{}=;\[\]]/.test(v))return false;
  if(/@|https?:|www\.|var\(--|@media|\bpx\b/.test(v))return false;
  const words=v.trim().split(/\s+/);
  if(words.length<1)return false;
  const letters=words.filter(w=>/[A-Za-z]{2,}/.test(w));
  if(!letters.length)return false;
  if(words.length===1){const w=letters[0].replace(/[^A-Za-z'’\-]/g,"");if(w.length<4&&!/^[A-Z]/.test(w))return false;if(/^(true|false|null|none|auto|button|text|email|password|search|hidden|block|flex|grid|content|value|name|type|src|href|alt|title|role|tab|menu|dialog|link|code|pre|div|span|svg|path|use|input|select|option|label|form|html|body|head|meta|script|style)$/i.test(w))return false;}
  if(words.length>1&&!letters.some(w=>/[A-Za-z]{3,}/.test(w)))return false;
  return true;
};
for(const rel of files){
  const file=path.join(root,rel);
  const source=fs.readFileSync(file,"utf8");
  if(rel.includes("vendor/"))continue;
  let ast;
  try{ast=parse(source,{ecmaVersion:"latest",sourceType:"module",allowAwaitOutsideFunction:true,allowHashBang:true});}catch(e){continue;}
  const walk=(node)=>{
    if(!node||typeof node!=="object")return;
    if(Array.isArray(node)){for(const n of node)walk(n);return;}
    if(node.type==="Literal"&&natural(node.value)){
      const line=source.slice(0,node.start).split(/\r?\n/).length;
      rows.push({file:rel,line,value:node.value});
    }
    if(node.type==="TemplateLiteral"){
      for(const q of node.quasis) if(natural(q.value.cooked||"")) rows.push({file:rel,line:source.slice(0,node.start).split(/\r?\n/).length,value:q.value.cooked});
    }
    for(const k of Object.keys(node)){if(["start","end","loc","range"].includes(k))continue;walk(node[k]);}
  };
  walk(ast);
}
const seen=new Set();
console.log("module candidates",rows.length);
for(const r of rows){const k=r.file+":"+r.line+":"+r.value;if(seen.has(k))continue;seen.add(k);console.log(`${r.file}:${r.line}\t${String(r.value).replace(/\s+/g," ").slice(0,150)}`);}
