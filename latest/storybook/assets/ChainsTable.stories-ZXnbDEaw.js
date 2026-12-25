import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-nyD3Ns8V.js";import{t as a}from"./react-Dl6wxFMh.js";import{t as o}from"./jsx-runtime-DclU3Yl9.js";import{a as s,d as c}from"./fixtures-DTO4psrU.js";import{n as l,r as u,s as d}from"./fixturesEntities-CB7tmBz9.js";import{n as f,t as p}from"./ChainsTable-CDPfRcqz.js";function m({chains:e=x,loading:t=!1,error:n=null,subsError:r=!1,initialFilter:i=`all`,initialSearch:a=``}){let[o,s]=(0,h.useState)(i),[c,l]=(0,h.useState)(a),u=e.filter(e=>{if(o===`enabled`&&!e.enabled||o===`disabled`&&e.enabled)return!1;if(!c.trim())return!0;let t=c.trim().toLowerCase();return e.name.toLowerCase().includes(t)||(e.label??``).toLowerCase().includes(t)});return(0,g.jsx)(p,{chains:e,filteredChains:u,nodesById:C,gatewaysById:w,subCountByChainId:T,subsError:r,probeResultsByChainId:S,probeErrorByChainId:{},probingChainIds:new Set([2]),statusFilter:o,onStatusFilterChange:s,searchQuery:c,onSearchQueryChange:l,loading:t,error:n,onRetry:v(),onCreate:v(),onOpenChain:v(),onProbeChain:v(),onDeleteChain:v()})}var h,g,_,v,y,b,x,S,C,w,T,E,D,O,k,A,j,M,N,P;function F(){return(F=e((()=>{n(),h=a(),i(),d(),c(),f(),g=o(),t(),{expect:_,fn:v}=__STORYBOOK_MODULE_TEST__,y={...s[1],id:20,name:`edge-ha-8443`,core_type:`haproxy`,core_config:{...s[1].core_config??{},default_listen_port:8443}},b=[...s,y],x=[l[0],l[1],{...l[2],id:3,name:`us-xray-default`,label:`US Xray Default Port (0 → 443)`,entry_port:0,enabled:!1},{...l[0],id:4,name:`nl-haproxy-custom-default`,label:`NL HAProxy Default (0 → 8443)`,entry_port:0,enabled:!0,egress_mode:`direct`,gateway_id:null,hops:[{id:41,hop_order:0,kind:`node`,node_id:20,node_name:`edge-ha-8443`,gateway_id:null,gateway_name:``,transit_family:`wg0`,transit_inbound_tag:``,fallback_transit_inbound_tag:``,transit_uuid:``},{id:42,hop_order:1,kind:`node`,node_id:1,node_name:`core-de-02`,gateway_id:null,gateway_name:``,transit_family:`ipv4`,transit_inbound_tag:``,fallback_transit_inbound_tag:``,transit_uuid:`11111111-2222-4333-8444-555555555542`}]}],S={1:{chain_id:1,ok:!0,degraded:!1,status:`ok`,hops:[{hop_order:0,from_kind:`node`,from_node_id:2,from_node_name:`edge-eu-01`,from_gateway_id:null,from_gateway_name:null,to_kind:`node`,to_node_id:1,to_node_name:`core-de-02`,to_gateway_id:null,to_gateway_name:null,transit_family:`wg0`,target:`10.250.0.2:8444`,ok:!0,rtt_ms:14,skipped:!0}],gateway_probe:{ok:!0,rtt_ms:28,egress_ip:`203.0.113.55`,probed_at:`2026-12-02T14:58:00Z`}},4:{chain_id:4,ok:!1,degraded:!1,status:`failed`,error:`handshake timeout`,hops:[{hop_order:0,from_kind:`node`,from_node_id:20,from_node_name:`edge-ha-8443`,from_gateway_id:null,from_gateway_name:null,to_kind:`node`,to_node_id:1,to_node_name:`core-de-02`,to_gateway_id:null,to_gateway_name:null,transit_family:`ipv4`,target:`192.0.2.10:8444`,ok:!1,rtt_ms:0,error:`handshake timeout`}]}},C=new Map(b.map(e=>[e.id,e])),w=new Map(u.map(e=>[e.id,e])),T=new Map([[1,14],[2,6],[3,0],[4,3]]),E=r.meta({title:`Chains/ChainsTable`,component:p,render:()=>(0,g.jsx)(m,{})}),D=E.story({render:()=>(0,g.jsx)(m,{}),play:async({canvasElement:e})=>{await _(e.textContent).not.toMatch(/:Auto\b/i),await _(e.textContent).toContain(`Hops`),await _(e.textContent).not.toContain(`ENTRY PORT`),await _(e.textContent).toContain(`1 hop`),await _(e.textContent).toContain(`2 hops`);let t=e.querySelector(`tbody tr`);await _(t).not.toBeNull(),await _(t?.querySelector(`button[aria-label="Probe"]`)).not.toBeNull(),await _(t?.querySelector(`button[aria-label="Delete"]`)).not.toBeNull(),await _(t?.querySelector(`button[aria-label*="More actions"]`)).toBeNull()}}),O=E.story({globals:{locale:`ru`},render:()=>(0,g.jsx)(m,{}),play:async({canvasElement:e})=>{await _(e.textContent).not.toMatch(/:Auto\b/i),await _(e.textContent).toContain(`Хопы`),await _(e.textContent).not.toContain(`ПОРТ ВХОДА`),await _(e.textContent).toContain(`1 хоп`),await _(e.textContent).toContain(`2 хопа`)}}),k=E.story({render:()=>(0,g.jsx)(m,{initialSearch:`non-existent-chain`})}),A=E.story({render:()=>(0,g.jsx)(m,{chains:[]})}),j=E.story({render:()=>(0,g.jsx)(m,{chains:[],loading:!0})}),M=E.story({render:()=>(0,g.jsx)(m,{error:`control plane returned HTTP 503 while listing chains`,subsError:!0})}),N=E.story({render:()=>(0,g.jsx)(`div`,{className:`max-w-[390px]`,children:(0,g.jsx)(m,{})})}),P=[`Default`,`RussianLocale`,`FilteredEmpty`,`Empty`,`Loading`,`ErrorState`,`NarrowMobileCardLayout`],D.input.parameters={...D.input.parameters,docs:{...D.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () => <InteractiveChainsTableStory />,
  play: async ({ canvasElement }) => {
    await expect(canvasElement.textContent).not.toMatch(/:Auto\\b/i);
    await expect(canvasElement.textContent).toContain('Hops');
    await expect(canvasElement.textContent).not.toContain('ENTRY PORT');
    await expect(canvasElement.textContent).toContain('1 hop');
    await expect(canvasElement.textContent).toContain('2 hops');
    const firstRow = canvasElement.querySelector('tbody tr');
    await expect(firstRow).not.toBeNull();
    await expect(firstRow?.querySelector('button[aria-label="Probe"]')).not.toBeNull();
    await expect(firstRow?.querySelector('button[aria-label="Delete"]')).not.toBeNull();
    await expect(firstRow?.querySelector('button[aria-label*="More actions"]')).toBeNull();
  },
})`,...D.input.parameters?.docs?.source}}},O.input.parameters={...O.input.parameters,docs:{...O.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: { locale: 'ru' },
  render: () => <InteractiveChainsTableStory />,
  play: async ({ canvasElement }) => {
    await expect(canvasElement.textContent).not.toMatch(/:Auto\\b/i);
    await expect(canvasElement.textContent).toContain('Хопы');
    await expect(canvasElement.textContent).not.toContain('ПОРТ ВХОДА');
    await expect(canvasElement.textContent).toContain('1 хоп');
    await expect(canvasElement.textContent).toContain('2 хопа');
  },
})`,...O.input.parameters?.docs?.source}}},k.input.parameters={...k.input.parameters,docs:{...k.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () => <InteractiveChainsTableStory initialSearch="non-existent-chain" />,
})`,...k.input.parameters?.docs?.source}}},A.input.parameters={...A.input.parameters,docs:{...A.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () => <InteractiveChainsTableStory chains={[]} />,
})`,...A.input.parameters?.docs?.source}}},j.input.parameters={...j.input.parameters,docs:{...j.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () => <InteractiveChainsTableStory chains={[]} loading />,
})`,...j.input.parameters?.docs?.source}}},M.input.parameters={...M.input.parameters,docs:{...M.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () => (
    <InteractiveChainsTableStory error="control plane returned HTTP 503 while listing chains" subsError />
  ),
})`,...M.input.parameters?.docs?.source}}},N.input.parameters={...N.input.parameters,docs:{...N.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () => (
    <div className="max-w-[390px]">
      <InteractiveChainsTableStory />
    </div>
  ),
})`,...N.input.parameters?.docs?.source}}}})))()}F();export{D as Default,A as Empty,M as ErrorState,k as FilteredEmpty,j as Loading,N as NarrowMobileCardLayout,O as RussianLocale,P as __namedExportsOrder};