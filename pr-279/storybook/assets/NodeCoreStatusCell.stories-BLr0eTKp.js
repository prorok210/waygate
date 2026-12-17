import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-ByRFCLAr.js";import{t as a}from"./jsx-runtime-DclU3Yl9.js";import{i as o,l as s}from"./fixtures-s7_lKReF.js";import{n as c,t as l}from"./NodeCoreStatusCell-DcUWnBUE.js";var u,d,f,p,m,h,g,_,v,y,b,x,S,C,w,T,E,D,O;function k(){return(k=e((()=>{n(),i(),s(),c(),u=a(),t(),{expect:d}=__STORYBOOK_MODULE_TEST__,f={...o[0],core_type:`xray`,core_configured:!0,core_running:!0},p={...o[1],core_type:`haproxy`,core_configured:!0,core_running:!0},m={...o[2],core_type:`xray`,core_configured:!0,core_running:!1,enabled:!0},h={...o[1],id:5,name:`relay-disabled-05`,core_type:`haproxy`,core_configured:!0,core_running:!1,enabled:!1},g={...o[3],core_type:`none`,core_configured:!1,core_running:!1},_=r.meta({title:`Nodes/NodeCoreStatusCell`,component:l,args:{node:f,layout:`cell`}}),v=_.story({}),y=_.story({args:{node:p}}),b=_.story({args:{node:m}}),x=_.story({args:{node:h}}),S=_.story({args:{node:g}}),C=_.story({args:{node:f,layout:`inline`}}),w=[{label:`Xray Running`,node:f},{label:`HAProxy Running`,node:p},{label:`Xray Down (crit)`,node:m},{label:`HAProxy Disabled (muted)`,node:h},{label:`Agent only (none)`,node:g}],T=()=>(0,u.jsx)(`div`,{className:`flex flex-col gap-3`,children:w.map(e=>(0,u.jsxs)(`div`,{className:`grid grid-cols-[13rem_10rem_1fr] items-start gap-4 rounded-md border border-line-divider bg-elevated px-3 py-2.5`,children:[(0,u.jsx)(`span`,{className:`type-mono-sm pt-0.5 text-fg-secondary`,children:e.label}),(0,u.jsx)(l,{node:e.node,layout:`cell`}),(0,u.jsx)(l,{node:e.node,layout:`inline`})]},e.label))}),E=_.story({render:T,play:async({canvasElement:e})=>{let t=Array.from(e.querySelectorAll(`.waygate-pill`));await d(t.length).toBe(5);let n=Array.from(e.querySelectorAll(`[data-testid^="node-core-cell-"]`));await d(n.length).toBe(5);let r=Array.from(e.querySelectorAll(`[data-testid^="node-core-state-"]`));await d(r.length).toBe(4);let i=e.querySelector(`[data-testid="node-core-cell-${g.id}"]`);await d(i).not.toBeNull(),await d(i?.querySelector(`.wg-live-dot`)).toBeNull()}}),D=_.story({globals:{locale:`ru`},render:T}),O=[`XrayRunning`,`HAProxyRunning`,`XrayDown`,`HAProxyDisabled`,`AgentOnlyNotConfigured`,`InlineLayout`,`AllStatesComparison`,`RussianLocale`],v.input.parameters={...v.input.parameters,docs:{...v.input.parameters?.docs,source:{originalSource:`meta.story({})`,...v.input.parameters?.docs?.source}}},y.input.parameters={...y.input.parameters,docs:{...y.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    node: haproxyRunning,
  },
})`,...y.input.parameters?.docs?.source}}},b.input.parameters={...b.input.parameters,docs:{...b.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    node: xrayDownError,
  },
})`,...b.input.parameters?.docs?.source}}},x.input.parameters={...x.input.parameters,docs:{...x.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    node: haproxyDisabled,
  },
})`,...x.input.parameters?.docs?.source}}},S.input.parameters={...S.input.parameters,docs:{...S.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    node: agentOnly,
  },
})`,...S.input.parameters?.docs?.source}}},C.input.parameters={...C.input.parameters,docs:{...C.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    node: xrayRunning,
    layout: 'inline',
  },
})`,...C.input.parameters?.docs?.source}}},E.input.parameters={...E.input.parameters,docs:{...E.input.parameters?.docs,source:{originalSource:`meta.story({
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
})`,...E.input.parameters?.docs?.source}}},D.input.parameters={...D.input.parameters,docs:{...D.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: {
    locale: 'ru',
  },
  render: renderAllStatesComparison,
})`,...D.input.parameters?.docs?.source}}}})))()}k();export{S as AgentOnlyNotConfigured,E as AllStatesComparison,x as HAProxyDisabled,y as HAProxyRunning,C as InlineLayout,D as RussianLocale,b as XrayDown,v as XrayRunning,O as __namedExportsOrder};