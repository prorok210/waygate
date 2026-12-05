import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{V as t,n,t as r,z as i}from"./preview-Cw74-0eq.js";import{t as a}from"./jsx-runtime-DclU3Yl9.js";import{n as o,t as s}from"./NodeCoreStatusCell-CMowH87h.js";var c,l,u,d,f,p,m,h,g,_,v,y,b,x,S,C,w,T;function E(){return(E=e((()=>{r(),t(),o(),c=a(),l={...i[0],core_type:`xray`,core_configured:!0,core_running:!0},u={...i[1],core_type:`haproxy`,core_configured:!0,core_running:!0},d={...i[2],core_type:`xray`,core_configured:!0,core_running:!1,enabled:!0},f={...i[1],id:5,name:`relay-disabled-05`,core_type:`haproxy`,core_configured:!0,core_running:!1,enabled:!1},p={...i[3],core_type:`none`,core_configured:!1,core_running:!1},m=n.meta({title:`Nodes/NodeCoreStatusCell`,component:s,args:{node:l,layout:`cell`}}),h=m.story({}),g=m.story({args:{node:u}}),_=m.story({args:{node:d}}),v=m.story({args:{node:f}}),y=m.story({args:{node:p}}),b=m.story({args:{node:l,layout:`inline`}}),x=[{label:`Xray Running`,node:l},{label:`HAProxy Running`,node:u},{label:`Xray Down (crit)`,node:d},{label:`HAProxy Disabled (muted)`,node:f},{label:`Agent only (none)`,node:p}],S=()=>(0,c.jsx)(`div`,{className:`flex flex-col gap-3`,children:x.map(e=>(0,c.jsxs)(`div`,{className:`grid grid-cols-[13rem_10rem_1fr] items-start gap-4 rounded-md border border-line-divider bg-elevated px-3 py-2.5`,children:[(0,c.jsx)(`span`,{className:`type-mono-sm pt-0.5 text-fg-secondary`,children:e.label}),(0,c.jsx)(s,{node:e.node,layout:`cell`}),(0,c.jsx)(s,{node:e.node,layout:`inline`})]},e.label))}),C=m.story({render:S}),w=m.story({globals:{locale:`ru`},render:S}),T=[`XrayRunning`,`HAProxyRunning`,`XrayDown`,`HAProxyDisabled`,`AgentOnlyNotConfigured`,`InlineLayout`,`AllStatesComparison`,`RussianLocale`],h.input.parameters={...h.input.parameters,docs:{...h.input.parameters?.docs,source:{originalSource:`meta.story({})`,...h.input.parameters?.docs?.source}}},g.input.parameters={...g.input.parameters,docs:{...g.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    node: haproxyRunning,
  },
})`,...g.input.parameters?.docs?.source}}},_.input.parameters={..._.input.parameters,docs:{..._.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    node: xrayDownError,
  },
})`,..._.input.parameters?.docs?.source}}},v.input.parameters={...v.input.parameters,docs:{...v.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    node: haproxyDisabled,
  },
})`,...v.input.parameters?.docs?.source}}},y.input.parameters={...y.input.parameters,docs:{...y.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    node: agentOnly,
  },
})`,...y.input.parameters?.docs?.source}}},b.input.parameters={...b.input.parameters,docs:{...b.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    node: xrayRunning,
    layout: 'inline',
  },
})`,...b.input.parameters?.docs?.source}}},C.input.parameters={...C.input.parameters,docs:{...C.input.parameters?.docs,source:{originalSource:`meta.story({
  render: renderAllStatesComparison,
})`,...C.input.parameters?.docs?.source}}},w.input.parameters={...w.input.parameters,docs:{...w.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: {
    locale: 'ru',
  },
  render: renderAllStatesComparison,
})`,...w.input.parameters?.docs?.source}}}})))()}E();export{y as AgentOnlyNotConfigured,C as AllStatesComparison,v as HAProxyDisabled,g as HAProxyRunning,b as InlineLayout,w as RussianLocale,_ as XrayDown,h as XrayRunning,T as __namedExportsOrder};