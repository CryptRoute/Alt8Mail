import fs from "node:fs";
import path from "node:path";
import { parse } from "../.i18n-tools/node_modules/acorn/dist/acorn.mjs";
const root=path.resolve(import.meta.dirname,"..");
const target=process.argv[2]||"public/app.js";
const source=fs.readFileSync(path.join(root,target),"utf8");
const ast=parse(source,{ecmaVersion:"latest",sourceType:"module",allowAwaitOutsideFunction:true});
const rows=[];
const stop=new Set("the a an and or of to in on for from with by at is are was were be been this that these those you your it its as if not no yes can will may should would could do does did has have had".split(" "));
const english=(v)=>{
  const x=String(v||"").replace(/\s+/g," ").trim();
  if(!x||x.length<2)return false;
  if(!/^[A-Za-z0-9"'“”‘’…·.,:%+–—!?()\-\s/&]+$/.test(x))return false;
  if(!/[A-Za-z]{2,}/.test(x))return false;
  const words=x.match(/[A-Za-z]{2,}/g)||[];
  // single common short words like "of" skip; require either 2+ words or a capitalized/dotted word
  if(words.length<2 && !/^[A-Z][a-z]{2,}[.!?]?$/.test(x))return false;
  if(x.length<4)return false;
  return true;
};
function textNodes(raw){
  // replace ${...} with placeholder
  const s=raw.replace(/\$\{[^}]*\}/g,"\u0001");
  let out=[]; let text=""; let i=0;
  while(i<s.length){
    if(s[i]==="<"){ if(text.trim()) out.push(text); text=""; let q=null;
      i++; while(i<s.length){ if(q){ if(s[i]===q)q=null; } else if(s[i]==='"'||s[i]==="'"){q=s[i];} else if(s[i]===">"){i++;break;} i++; }
      continue; }
    text+=s[i++];
  }
  if(text.trim()) out.push(text);
  return out.map(t=>t.trim()).filter(t=>t.includes("\u0001")||english(t));
}
function walk(node){
  if(!node||typeof node!=="object")return;
  if(Array.isArray(node)){for(const n of node)walk(n);return;}
  if(node.type==="TemplateLiteral"){
    for(const q of node.quasis){
      for(const text of textNodes(q.value.raw)){
        const clean=text.replace(/\u0001/g,"${…}");
        if(clean===text && !english(text)) continue;
        const line=source.slice(0,node.start).split(/\r?\n/).length;
        rows.push({line,text:clean});
      }
    }
  }
  for(const k of Object.keys(node)){ if(["start","end","loc","range"].includes(k))continue; walk(node[k]); }
}
walk(ast);
const seen=new Set();
console.log("template text nodes",rows.length);
for(const r of rows){const key=r.line+":"+r.text;if(seen.has(key))continue;seen.add(key);console.log(`${r.line}\t${r.text.replace(/\s+/g," ").slice(0,180)}`);}
