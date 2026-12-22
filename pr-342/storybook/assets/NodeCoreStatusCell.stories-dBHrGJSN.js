import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-BkNuQHf7.js";import{t as a}from"./jsx-runtime-DclU3Yl9.js";import{c as o,r as s}from"./fixtures-D6Ap_CZX.js";import{n as c,t as l}from"./NodeCoreStatusCell-BMajOHav.js";var u,d,f,p,m,h,g,_,v,y,b,x,S,C,w,T,E,D,O,k,A,j,M;function N(){return(N=e((()=>{n(),i(),o(),c(),u=a(),t(),{expect:d}=__STORYBOOK_MODULE_TEST__,f={...s[0],core_type:`xray`,core_configured:!0,core_running:!0},p={...s[1],core_type:`haproxy`,core_configured:!0,core_running:!0},m={...s[2],core_type:`xray`,core_configured:!0,core_running:!1,enabled:!0},h={...s[1],id:5,name:`relay-disabled-05`,core_type:`haproxy`,core_configured:!0,core_running:!1,enabled:!1},g={...s[3],core_type:`none`,core_configured:!1,core_running:!1},_={...s[0],id:6,name:`sb-edge-06`,core_type:`singbox`,core_configured:!0,core_running:!0},v={...s[2],id:7,name:`sb-down-07`,core_type:`singbox`,core_configured:!0,core_running:!1,enabled:!0},y=r.meta({title:`Nodes/NodeCoreStatusCell`,component:l,args:{node:f,layout:`cell`}}),b=y.story({}),x=y.story({args:{node:p}}),S=y.story({args:{node:m}}),C=y.story({args:{node:h}}),w=y.story({args:{node:g}}),T=y.story({args:{node:_}}),E=y.story({args:{node:v}}),D=y.story({args:{node:f,layout:`inline`}}),O=[{label:`Xray Running`,node:f},{label:`HAProxy Running`,node:p},{label:`Xray Down (crit)`,node:m},{label:`HAProxy Disabled (muted)`,node:h},{label:`Agent only (none)`,node:g}],k=()=>(0,u.jsx)(`div`,{className:`flex flex-col gap-3`,children:O.map(e=>(0,u.jsxs)(`div`,{className:`grid grid-cols-[13rem_10rem_1fr] items-start gap-4 rounded-md border border-line-divider bg-elevated px-3 py-2.5`,children:[(0,u.jsx)(`span`,{className:`type-mono-sm pt-0.5 text-fg-secondary`,children:e.label}),(0,u.jsx)(l,{node:e.node,layout:`cell`}),(0,u.jsx)(l,{node:e.node,layout:`inline`})]},e.label))}),A=y.story({render:k,play:async({canvasElement:e})=>{let t=Array.from(e.querySelectorAll(`.waygate-pill`));await d(t.length).toBe(5);let n=Array.from(e.querySelectorAll(`[data-testid^="node-core-cell-"]`));await d(n.length).toBe(5);let r=Array.from(e.querySelectorAll(`[data-testid^="node-core-state-"]`));await d(r.length).toBe(4);let i=e.querySelector(`[data-testid="node-core-cell-${g.id}"]`);await d(i).not.toBeNull(),await d(i?.querySelector(`.wg-live-dot`)).toBeNull()}}),j=y.story({globals:{locale:`ru`},render:k}),M=[`XrayRunning`,`HAProxyRunning`,`XrayDown`,`HAProxyDisabled`,`AgentOnlyNotConfigured`,`SingboxRunning`,`SingboxDown`,`InlineLayout`,`AllStatesComparison`,`RussianLocale`],b.input.parameters={...b.input.parameters,docs:{...b.input.parameters?.docs,source:{originalSource:`meta.story({})`,...b.input.parameters?.docs?.source}}},x.input.parameters={...x.input.parameters,docs:{...x.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    node: haproxyRunning,
  },
})`,...x.input.parameters?.docs?.source}}},S.input.parameters={...S.input.parameters,docs:{...S.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    node: xrayDownError,
  },
})`,...S.input.parameters?.docs?.source}}},C.input.parameters={...C.input.parameters,docs:{...C.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    node: haproxyDisabled,
  },
})`,...C.input.parameters?.docs?.source}}},w.input.parameters={...w.input.parameters,docs:{...w.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    node: agentOnly,
  },
})`,...w.input.parameters?.docs?.source}}},T.input.parameters={...T.input.parameters,docs:{...T.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    node: singboxRunning,
  },
})`,...T.input.parameters?.docs?.source}}},E.input.parameters={...E.input.parameters,docs:{...E.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    node: singboxDown,
  },
})`,...E.input.parameters?.docs?.source}}},D.input.parameters={...D.input.parameters,docs:{...D.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    node: xrayRunning,
    layout: 'inline',
  },
})`,...D.input.parameters?.docs?.source}}},A.input.parameters={...A.input.parameters,docs:{...A.input.parameters?.docs,source:{originalSource:`meta.story({
  render: renderAllStatesComparison,
  play: async ({ canvasElement }) => {
    const inlinePills = Array.from(canvasElement.querySelectorAll('.waygate-pill'));
    await expect(inlinePills.length).toBe(5);
    const coreCells = Array.from(canvasElement.querySelectorAll('[data-testid^="node-core-cell-"]'));
    await expect(coreCells.length).toBe(5);
    const stateIndicators = Array.from(canvasElement.querySelectorAll('[data-testid^="node-core-state-"]'));
    await expect(stateIndicators.length).toBe(4);
    const unconfiguredCell = canvasElement.querySelector(\`[data-testid="node-core-cell-\${agentOnly.id}"]\`);
    await expect(unconfiguredCell).not.toBeNull();
    await expect(unconfiguredCell?.querySelector('.wg-live-dot')).toBeNull();
  },
})`,...A.input.parameters?.docs?.source}}},j.input.parameters={...j.input.parameters,docs:{...j.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: {
    locale: 'ru',
  },
  render: renderAllStatesComparison,
})`,...j.input.parameters?.docs?.source}}}})))()}N();export{w as AgentOnlyNotConfigured,A as AllStatesComparison,C as HAProxyDisabled,x as HAProxyRunning,D as InlineLayout,j as RussianLocale,E as SingboxDown,T as SingboxRunning,S as XrayDown,b as XrayRunning,M as __namedExportsOrder};