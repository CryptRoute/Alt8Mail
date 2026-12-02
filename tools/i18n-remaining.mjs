import fs from "node:fs";
import path from "node:path";
import { parse } from "../.i18n-tools/node_modules/acorn/dist/acorn.mjs";
import * as walk from "../.i18n-tools/node_modules/acorn-walk/dist/walk.mjs";
const root=path.resolve(import.meta.dirname,"..");
const source=fs.readFileSync(path.join(root,"public/app.js"),"utf8");
const ast=parse(source,{ecmaVersion:"latest",sourceType:"module",allowAwaitOutsideFunction:true});
const rows=[];
const skip=/^(https?:|\/api\/|Alt8Mail$|TLS$|SPF$|DKIM$|DMARC$|HTML$|LTR$|RTL$|GET$|POST$|PUT$|PATCH$|DELETE$|text\/|application\/|image\/|audio\/|video\/|#[0-9a-f]{3,8}$)/i;
const copy=(v)=>{const t=String(v||"").trim();if(t.length<2||!/[A-Za-z]{2,}/.test(t))return false;if(skip.test(t))return false;if(/^[a-z0-9_]+(?:[._-][a-zA-Z0-9_]+)+$/.test(t))return false;if(/^[a-z][a-z0-9_-]*$/.test(t))return false;if(/^[\d\s.,:%+–—-]+$/.test(t))return false;return true;};
walk.ancestor(ast,{Literal(node,_s,anc){
 if(typeof node.value!=="string"||!copy(node.value))return;
 const parent=anc[anc.length-2];
 if(parent?.type==="CallExpression"&&parent.arguments[0]===node){const c=parent.callee;const n=c?.type==="Identifier"?c.name:"";if(n==="t"||n==="tn")return;}
 if(parent?.type==="ImportDeclaration"||parent?.type==="ExportNamedDeclaration")return;
 if(parent?.type==="Property"&&parent.key===node)return;
 const line=source.slice(0,node.start).split(/\r?\n/).length;
 rows.push({line,value:node.value,context:source.slice(Math.max(0,node.start-40),Math.min(source.length,node.end+40)).replace(/\s+/g," ")});
}});
const unique=[...new Map(rows.map(r=>[r.line+":"+r.value,r])).values()];
console.log('remaining literals',unique.length);
for(const r of unique)console.log(`${r.line}\t${r.value.replace(/\s+/g," ").slice(0,140)}\t${r.context.slice(0,100)}`);
