import fs from "node:fs";
import path from "node:path";
import { parse } from "../.i18n-tools/node_modules/acorn/dist/acorn.mjs";
const root=path.resolve(import.meta.dirname,"..");
const source=fs.readFileSync(path.join(root,"public/app.js"),"utf8");
const ast=parse(source,{ecmaVersion:"latest",sourceType:"module",allowAwaitOutsideFunction:true});
const rows=[];
const english=(v)=>{const t=String(v||"").replace(/\s+/g," ").trim();if(t.length<2||!/[A-Za-z]{2,}/.test(t))return false;if(/^[\d\s.,:%+–—·/|-]+$/.test(t))return false;if(!/[A-Za-z]{2,}\s+[A-Za-z]{2,}/.test(t)&&!/^[A-Z][a-z]{2,}[.!?]?$/.test(t))return false;return true;};
const walk=(node)=>{if(!node||typeof node!=="object")return;if(Array.isArray(node)){for(const n of node)walk(n);return;}
 if(node.type==="Literal"&&typeof node.value==="string"&&node.value.includes("<")&&node.value.includes(">")){
   for(const m of node.value.matchAll(/>([^<>]+)</g)){if(english(m[1]))rows.push({line:source.slice(0,node.start).split(/\r?\n/).length,text:m[1].trim()});}
 }
 for(const k of Object.keys(node)){if(["start","end","loc","range"].includes(k))continue;walk(node[k]);}};
walk(ast);
const seen=new Set();console.log("literal html text",rows.length);
for(const r of rows){const k=r.line+":"+r.text;if(seen.has(k))continue;seen.add(k);console.log(`${r.line}\t${r.text.slice(0,140)}`);}
