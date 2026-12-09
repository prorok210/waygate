import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{D as t,E as n}from"./emotion-EJbHKSKA.js";import{At as r,Dt as i,Ft as a,Mt as o,jt as s,n as c,t as l}from"./preview-D2wwZ2FX.js";import{t as u}from"./jsx-runtime-DclU3Yl9.js";import{f as d,n as f,t as p,u as m}from"./ChainCanvas-B2_znBEf.js";import{p as h,s as g}from"./chainEntryPort-C2LmwdW0.js";import{d as _,f as v}from"./probeStates-C_Ck9e7G.js";function y(e,t={}){let n=_(e,{nodes:w,gateways:o,editingChainId:null});return(0,b.jsx)(m,{children:(0,b.jsx)(p,{draft:e,analysis:n,nodes:w,gateways:o,defaultContainerWidth:1040,draggingHopIdx:null,isDragging:!1,dropSlot:null,dropCardIdx:null,onAddHop:S(),onHopChange:S(),onMoveLeft:S(),onMoveRight:S(),onRemoveHop:S(),...t})})}var b,x,S,C,w,T,E,D,O,k,A,j,M;function N(){return(N=e((()=>{n(),d(),l(),a(),r(),h(),v(),f(),b=u(),t(),{expect:x,fn:S}=__STORYBOOK_MODULE_TEST__,C={...i[1],id:20,name:`edge-ha-8443`,core_type:`haproxy`,core_config:{...i[1].core_config??{},default_listen_port:8443}},w=[...i,C],T={...g(s[0]),name:`eu-ha-auto-8443`,entryPort:0,hops:[{clientKey:`h1`,kind:`node`,nodeId:20,gatewayId:null,transitFamily:`wg0`,transitUuid:``},{clientKey:`h2`,kind:`node`,nodeId:1,gatewayId:null,transitFamily:`ipv4`,transitUuid:``}]},E={...g(s[1]),name:`missing-hop-target`,entryPort:0,egressMode:`direct`,gatewayId:null,hops:[{clientKey:`h1`,kind:`node`,nodeId:20,gatewayId:null,transitFamily:`wg0`,transitUuid:``},{clientKey:`h2`,kind:`node`,nodeId:null,gatewayId:null,transitFamily:`ipv4`,transitUuid:``}]},D=c.meta({title:`Chains/ChainCanvas`,component:p,render:()=>y(g(s[0]))}),O=D.story({render:()=>y(T),play:async({canvas:e})=>{let t=e.getByTestId(`canvas-entry-node`);await x(t.textContent).toContain(`Clients :8443`),await x(t.textContent).toContain(`(default)`),await x(t.textContent).not.toMatch(/:Auto\b/i)}}),k=D.story({render:()=>y({...g(s[1]),entryPort:10443}),play:async({canvas:e})=>{let t=e.getByTestId(`canvas-entry-node`);await x(t.textContent).toContain(`Clients :10443`),await x(t.textContent).not.toContain(`default`)}}),A=D.story({render:()=>y(E)}),j=D.story({globals:{locale:`ru`},render:()=>y(T),play:async({canvas:e})=>{let t=e.getByTestId(`canvas-entry-node`);await x(t.textContent).toContain(`Клиенты :8443`),await x(t.textContent).toContain(`(по умолч.)`)}}),M=[`HaproxyCustomDefaultEntryZero`,`ExplicitCustomPort`,`ValidationErrorNoTermination`,`RussianLocale`],O.input.parameters={...O.input.parameters,docs:{...O.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () => renderCanvasWithDraft(HAPROXY_AUTO_DRAFT),
  play: async ({ canvas }) => {
    const entryNode = canvas.getByTestId('canvas-entry-node');
    await expect(entryNode.textContent).toContain('Clients :8443');
    await expect(entryNode.textContent).toContain('(default)');
    await expect(entryNode.textContent).not.toMatch(/:Auto\\b/i);
  },
})`,...O.input.parameters?.docs?.source}}},k.input.parameters={...k.input.parameters,docs:{...k.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () =>
    renderCanvasWithDraft({
      ...draftFromChain(MOCK_CHAINS[1]!),
      entryPort: 10443,
    }),
  play: async ({ canvas }) => {
    const entryNode = canvas.getByTestId('canvas-entry-node');
    await expect(entryNode.textContent).toContain('Clients :10443');
    await expect(entryNode.textContent).not.toContain('default');
  },
})`,...k.input.parameters?.docs?.source}}},A.input.parameters={...A.input.parameters,docs:{...A.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () => renderCanvasWithDraft(INVALID_DRAFT),
})`,...A.input.parameters?.docs?.source}}},j.input.parameters={...j.input.parameters,docs:{...j.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: { locale: 'ru' },
  render: () => renderCanvasWithDraft(HAPROXY_AUTO_DRAFT),
  play: async ({ canvas }) => {
    const entryNode = canvas.getByTestId('canvas-entry-node');
    await expect(entryNode.textContent).toContain('Клиенты :8443');
    await expect(entryNode.textContent).toContain('(по умолч.)');
  },
})`,...j.input.parameters?.docs?.source}}}})))()}N();export{k as ExplicitCustomPort,O as HaproxyCustomDefaultEntryZero,j as RussianLocale,A as ValidationErrorNoTermination,M as __namedExportsOrder};