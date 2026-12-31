import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-C8Fx_0eq.js";import{t as a}from"./jsx-runtime-DclU3Yl9.js";import{_ as o,a as s,d as c,p as l,v as u,y as d}from"./fixtures-tQGdcdEY.js";import{f,n as p,t as m,u as h}from"./ChainCanvas-BXobVMJR.js";import{S as g,y as _}from"./chainEntryPort-CuBhEdsE.js";import{m as v,p as y}from"./probeStates-Dt-uNFr0.js";function b(e,t={}){let n=y(e,{nodes:T,gateways:l,editingChainId:null});return(0,x.jsx)(h,{children:(0,x.jsx)(m,{draft:e,analysis:n,nodes:T,gateways:l,defaultContainerWidth:1040,draggingHopIdx:null,isDragging:!1,dropSlot:null,dropCardIdx:null,onAddHop:C(),onHopChange:C(),onMoveLeft:C(),onMoveRight:C(),onRemoveHop:C(),...t})})}var x,S,C,w,T,E,D,O,k,A,j,M,N,P;function F(){return(F=e((()=>{n(),f(),i(),o(),d(),c(),g(),v(),p(),x=a(),t(),{expect:S,fn:C}=__STORYBOOK_MODULE_TEST__,w={...s[1],id:20,name:`edge-ha-8443`,core_type:`haproxy`,core_config:{...s[1].core_config??{},default_listen_port:8443}},T=[...s,w],E={..._(u[0]),name:`eu-ha-auto-8443`,entryPort:0,hops:[{clientKey:`h1`,kind:`node`,nodeId:20,gatewayId:null,transitFamily:`wg0`,transitInboundTag:``,fallbackTransitInboundTag:``,transitUuid:``},{clientKey:`h2`,kind:`node`,nodeId:1,gatewayId:null,transitFamily:`ipv4`,transitInboundTag:``,fallbackTransitInboundTag:``,transitUuid:``}]},D={..._(u[1]),name:`missing-hop-target`,entryPort:0,egressMode:`direct`,gatewayId:null,hops:[{clientKey:`h1`,kind:`node`,nodeId:20,gatewayId:null,transitFamily:`wg0`,transitInboundTag:``,fallbackTransitInboundTag:``,transitUuid:``},{clientKey:`h2`,kind:`node`,nodeId:null,gatewayId:null,transitFamily:`ipv4`,transitInboundTag:``,fallbackTransitInboundTag:``,transitUuid:``}]},O=r.meta({title:`Chains/ChainCanvas`,component:m,render:()=>b(_(u[0]))}),k=O.story({render:()=>b(E),play:async({canvas:e})=>{let t=e.getByTestId(`canvas-entry-node`);await S(t.textContent).toContain(`Clients :8443`),await S(t.textContent).toContain(`(default)`),await S(t.textContent).not.toMatch(/:Auto\b/i)}}),A=O.story({render:()=>b({..._(u[1]),clientInboundTag:``,entryPort:10443}),play:async({canvas:e})=>{let t=e.getByTestId(`canvas-entry-node`);await S(t.textContent).toContain(`Clients :10443`),await S(t.textContent).not.toContain(`default`)}}),j=O.story({render:()=>b(_(u[1])),play:async({canvas:e})=>{let t=e.getByTestId(`canvas-entry-node`);await S(t.textContent).toContain(`Clients :2443`),await S(e.getByTestId(`canvas-hop-inbound-0`)).toHaveTextContent(`vision-2443`)}}),M=O.story({render:()=>b(D)}),N=O.story({globals:{locale:`ru`},render:()=>b(E),play:async({canvas:e})=>{let t=e.getByTestId(`canvas-entry-node`);await S(t.textContent).toContain(`Клиенты :8443`),await S(t.textContent).toContain(`(по умолч.)`)}}),P=[`HaproxyCustomDefaultEntryZero`,`ExplicitCustomPort`,`NamedInboundDirect`,`ValidationErrorNoTermination`,`RussianLocale`],k.input.parameters={...k.input.parameters,docs:{...k.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () => renderCanvasWithDraft(HAPROXY_AUTO_DRAFT),
  play: async ({ canvas }) => {
    const entryNode = canvas.getByTestId('canvas-entry-node');
    await expect(entryNode.textContent).toContain('Clients :8443');
    await expect(entryNode.textContent).toContain('(default)');
    await expect(entryNode.textContent).not.toMatch(/:Auto\\b/i);
  },
})`,...k.input.parameters?.docs?.source}}},A.input.parameters={...A.input.parameters,docs:{...A.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () =>
    renderCanvasWithDraft({
      ...draftFromChain(MOCK_CHAINS[1]!),
      clientInboundTag: '',
      entryPort: 10443,
    }),
  play: async ({ canvas }) => {
    const entryNode = canvas.getByTestId('canvas-entry-node');
    await expect(entryNode.textContent).toContain('Clients :10443');
    await expect(entryNode.textContent).not.toContain('default');
  },
})`,...A.input.parameters?.docs?.source}}},j.input.parameters={...j.input.parameters,docs:{...j.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () => renderCanvasWithDraft(draftFromChain(MOCK_CHAINS[1]!)),
  play: async ({ canvas }) => {
    const entryNode = canvas.getByTestId('canvas-entry-node');
    await expect(entryNode.textContent).toContain('Clients :2443');
    await expect(canvas.getByTestId('canvas-hop-inbound-0')).toHaveTextContent('vision-2443');
  },
})`,...j.input.parameters?.docs?.source}}},M.input.parameters={...M.input.parameters,docs:{...M.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () => renderCanvasWithDraft(INVALID_DRAFT),
})`,...M.input.parameters?.docs?.source}}},N.input.parameters={...N.input.parameters,docs:{...N.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: { locale: 'ru' },
  render: () => renderCanvasWithDraft(HAPROXY_AUTO_DRAFT),
  play: async ({ canvas }) => {
    const entryNode = canvas.getByTestId('canvas-entry-node');
    await expect(entryNode.textContent).toContain('Клиенты :8443');
    await expect(entryNode.textContent).toContain('(по умолч.)');
  },
})`,...N.input.parameters?.docs?.source}}}})))()}F();export{A as ExplicitCustomPort,k as HaproxyCustomDefaultEntryZero,j as NamedInboundDirect,N as RussianLocale,M as ValidationErrorNoTermination,P as __namedExportsOrder};