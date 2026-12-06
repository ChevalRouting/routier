import{f as m,a_ as l,g as w}from"./index-BMk9neus.js";/**
 * @license lucide-react v0.447.0 - ISC
 *
 * This source code is licensed under the ISC license.
 * See the LICENSE file in the root directory of this source tree.
 */const k=m("Pause",[["rect",{x:"14",y:"4",width:"4",height:"16",rx:"1",key:"zuxfzm"}],["rect",{x:"6",y:"4",width:"4",height:"16",rx:"1",key:"1okwgv"}]]);class x extends Error{constructor(e){super(`Stream failed (HTTP ${e})`),this.status=e}}function y(t){return t.split(`
`).filter(e=>e.startsWith("data:")).map(e=>e.slice(5).trimStart()).join(`
`)}async function p(t,e,i,a){const r=await fetch(`${l()}${t}`,{headers:{Authorization:`Bearer ${w()??""}`},signal:e});if(!r.ok||!r.body)throw new x(r.status);a==null||a();const d=r.body.getReader(),n=new TextDecoder;let s="";for(;!e.aborted;){const{done:f,value:u}=await d.read();if(f)return;s+=n.decode(u,{stream:!0});const o=s.split(`

`);s=o.pop()??"";for(const h of o){const c=y(h);c&&i(c)}}}export{k as P,p as r};
