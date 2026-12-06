import{f as a,b6 as c,J as l}from"./index-BOcQikRK.js";import{j as n}from"./vendor-xyflow-Q30hg8-J.js";/**
 * @license lucide-react v0.447.0 - ISC
 *
 * This source code is licensed under the ISC license.
 * See the LICENSE file in the root directory of this source tree.
 */const u=a("FileX",[["path",{d:"M15 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V7Z",key:"1rqfz7"}],["path",{d:"M14 2v4a2 2 0 0 0 2 2h4",key:"tnqrlb"}],["path",{d:"m14.5 12.5-5 5",key:"b62r18"}],["path",{d:"m9.5 12.5 5 5",key:"1rk7el"}]]);/**
 * @license lucide-react v0.447.0 - ISC
 *
 * This source code is licensed under the ISC license.
 * See the LICENSE file in the root directory of this source tree.
 */const h=a("Pencil",[["path",{d:"M21.174 6.812a1 1 0 0 0-3.986-3.987L3.842 16.174a2 2 0 0 0-.5.83l-1.321 4.352a.5.5 0 0 0 .623.622l4.353-1.32a2 2 0 0 0 .83-.497z",key:"1a8usu"}],["path",{d:"m15 5 4 4",key:"1mk7zo"}]]);function m(e){return n.jsx(c,{...e,hideNullValues:!0})}const i=["version","hostname","interfaces","tunnels","routing","wireguard","nftables","sysctl","dns","users","services","logging"];function d(e){return e?[...i.filter(s=>s in e),...Object.keys(e).filter(s=>!i.includes(s))].map(s=>[s,e[s]]):[]}function y({data:e,defaultOpen:s=!0}){const t=d(e);return t.length===0?n.jsx(l,{icon:n.jsx(u,{}),title:"Empty"}):n.jsx("div",{className:"md:columns-2 [column-gap:0.75rem]",children:t.map(([r,o])=>n.jsx("div",{className:"mb-3 break-inside-avoid",children:n.jsx(m,{name:r,value:o,defaultOpen:s})},r))})}export{y as C,h as P,m as S,d as o};
