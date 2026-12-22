import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-BPhwHI6z.js";import{t as a}from"./jsx-runtime-DclU3Yl9.js";import{c as o,r as s}from"./fixtures-CIl3XDD7.js";import{a as c,n as l,t as u}from"./fixturesEntities-BWABlNUK.js";import{f as d,n as f,t as p,u as m}from"./ChainCanvas-QvPQWXs0.js";import{C as h,v as g}from"./chainEntryPort-BeoBQeP9.js";import{f as _,p as v}from"./probeStates-m_3aGIg_.js";function y(e,t={}){let n=_(e,{nodes:w,gateways:l,editingChainId:null});return(0,b.jsx)(m,{children:(0,b.jsx)(p,{draft:e,analysis:n,nodes:w,gateways:l,defaultContainerWidth:1040,draggingHopIdx:null,isDragging:!1,dropSlot:null,dropCardIdx:null,onAddHop:S(),onHopChange:S(),onMoveLeft:S(),onMoveRight:S(),onRemoveHop:S(),...t})})}var b,x,S,C,w,T,E,D,O,k,A,j,M,N;function P(){return(P=e((()=>{n(),d(),i(),c(),o(),h(),v(),f(),b=a(),t(),{expect:x,fn:S}=__STORYBOOK_MODULE_TEST__,C={...s[1],id:20,name:`edge-ha-8443`,core_type:`haproxy`,core_config:{...s[1].core_config??{},default_listen_port:8443}},w=[...s,C],T={...g(u[0]),name:`eu-ha-auto-8443`,entryPort:0,hops:[{clientKey:`h1`,kind:`node`,nodeId:20,gatewayId:null,transitFamily:`wg0`,transitInboundTag:``,fallbackTransitInboundTag:``,transitUuid:``},{clientKey:`h2`,kind:`node`,nodeId:1,gatewayId:null,transitFamily:`ipv4`,transitInboundTag:``,fallbackTransitInboundTag:``,transitUuid:``}]},E={...g(u[1]),name:`missing-hop-target`,entryPort:0,egressMode:`direct`,gatewayId:null,hops:[{clientKey:`h1`,kind:`node`,nodeId:20,gatewayId:null,transitFamily:`wg0`,transitInboundTag:``,fallbackTransitInboundTag:``,transitUuid:``},{clientKey:`h2`,kind:`node`,nodeId:null,gatewayId:null,transitFamily:`ipv4`,transitInboundTag:``,fallbackTransitInboundTag:``,transitUuid:``}]},D=r.meta({title:`Chains/ChainCanvas`,component:p,render:()=>y(g(u[0]))}),O=D.story({render:()=>y(T),play:async({canvas:e})=>{let t=e.getByTestId(`canvas-entry-node`);await x(t.textContent).toContain(`Clients :8443`),await x(t.textContent).toContain(`(default)`),await x(t.textContent).not.toMatch(/:Auto\b/i)}}),k=D.story({render:()=>y({...g(u[1]),clientInboundTag:``,entryPort:10443}),play:async({canvas:e})=>{let t=e.getByTestId(`canvas-entry-node`);await x(t.textContent).toContain(`Clients :10443`),await x(t.textContent).not.toContain(`default`)}}),A=D.story({render:()=>y(g(u[1])),play:async({canvas:e})=>{let t=e.getByTestId(`canvas-entry-node`);await x(t.textContent).toContain(`Clients :2443`),await x(e.getByTestId(`canvas-hop-inbound-0`)).toHaveTextContent(`vision-2443`)}}),j=D.story({render:()=>y(E)}),M=D.story({globals:{locale:`ru`},render:()=>y(T),play:async({canvas:e})=>{let t=e.getByTestId(`canvas-entry-node`);await x(t.textContent).toContain(`Клиенты :8443`),await x(t.textContent).toContain(`(по умолч.)`)}}),N=[`HaproxyCustomDefaultEntryZero`,`ExplicitCustomPort`,`NamedInboundDirect`,`ValidationErrorNoTermination`,`RussianLocale`],O.input.parameters={...O.input.parameters,docs:{...O.input.parameters?.docs,source:{originalSource:`meta.story({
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
      clientInboundTag: '',
      entryPort: 10443,
    }),
  play: async ({ canvas }) => {
    const entryNode = canvas.getByTestId('canvas-entry-node');
    await expect(entryNode.textContent).toContain('Clients :10443');
    await expect(entryNode.textContent).not.toContain('default');
  },
})`,...k.input.parameters?.docs?.source}}},A.input.parameters={...A.input.parameters,docs:{...A.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () => renderCanvasWithDraft(draftFromChain(MOCK_CHAINS[1]!)),
  play: async ({ canvas }) => {
    const entryNode = canvas.getByTestId('canvas-entry-node');
    await expect(entryNode.textContent).toContain('Clients :2443');
    await expect(canvas.getByTestId('canvas-hop-inbound-0')).toHaveTextContent('vision-2443');
  },
})`,...A.input.parameters?.docs?.source}}},j.input.parameters={...j.input.parameters,docs:{...j.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () => renderCanvasWithDraft(INVALID_DRAFT),
})`,...j.input.parameters?.docs?.source}}},M.input.parameters={...M.input.parameters,docs:{...M.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: { locale: 'ru' },
  render: () => renderCanvasWithDraft(HAPROXY_AUTO_DRAFT),
  play: async ({ canvas }) => {
    const entryNode = canvas.getByTestId('canvas-entry-node');
    await expect(entryNode.textContent).toContain('Клиенты :8443');
    await expect(entryNode.textContent).toContain('(по умолч.)');
  },
})`,...M.input.parameters?.docs?.source}}}})))()}P();export{k as ExplicitCustomPort,O as HaproxyCustomDefaultEntryZero,A as NamedInboundDirect,M as RussianLocale,j as ValidationErrorNoTermination,N as __namedExportsOrder};