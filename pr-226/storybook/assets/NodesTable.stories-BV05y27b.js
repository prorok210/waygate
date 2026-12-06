import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{D as t,E as n}from"./emotion-EJbHKSKA.js";import{ht as r,n as i,t as a,vt as o}from"./preview-DhfAGrUr.js";import{t as s}from"./jsx-runtime-DclU3Yl9.js";import{n as c,t as l}from"./NodesTable-CpzJ72Zt.js";function u(e){return{total:e.length,online:e.filter(e=>e.enabled&&e.last_seen_at!==null&&!e.last_error).length,enabled:e.filter(e=>e.enabled).length,disabled:e.filter(e=>!e.enabled).length,attention:e.filter(e=>e.enabled&&!!e.last_error).length}}async function d(e){let t=h(e).getByRole(`table`),n=h(t).getAllByRole(`columnheader`),r=n[n.length-1],i=h(t).getAllByRole(`row`).slice(1),a=r.getBoundingClientRect();for(let e of i){let t=h(e).getAllByRole(`cell`),n=t[0],i=t[t.length-1],o=h(i).getAllByRole(`button`).slice(-1)[0],s=getComputedStyle(i),c=getComputedStyle(r),l=a.right-Number.parseFloat(c.paddingRight||`0`),u=i.getBoundingClientRect().right-Number.parseFloat(s.paddingRight||`0`),d=o.getBoundingClientRect();p(Math.abs(l-u)).toBeLessThanOrEqual(2),p(Math.abs(u-d.right)).toBeLessThanOrEqual(2),p(h(n).queryByText(/\.example\.com/)).toBeNull();let f=e.getBoundingClientRect(),m=(f.top+f.bottom)/2;for(let e of t){let t=e.firstElementChild;if(t){let e=t.getBoundingClientRect();p(Math.abs((e.top+e.bottom)/2-m)).toBeLessThanOrEqual(2)}}}}var f,p,m,h,g,_,v,y,b,x,S,C,w,T,E,D,O,k,A,j;function M(){return(M=e((()=>{n(),a(),o(),c(),f=s(),t(),{expect:p,fn:m,within:h}=__STORYBOOK_MODULE_TEST__,g=[{...r[0],core_running:!0},{...r[1],public_domain:``,public_ipv6:``,core_running:!0},{...r[2],core_running:!1},{...r[3],public_domain:``,last_seen_at:null}],_=[{...r[0],id:11,name:`edge-ip-only-01`,public_domain:``,public_ipv4:`192.0.2.11`,public_ipv6:`2001:db8::11`,agent_addr:`10.250.0.11:9223`,core_running:!0},{...r[1],id:12,name:`relay-v4-only-02`,public_domain:``,public_ipv4:`198.51.100.12`,public_ipv6:``,agent_addr:`10.250.0.12:9223`,core_running:!0},{...r[3],id:13,name:`agent-no-public-ip-03`,public_domain:``,public_ipv4:``,public_ipv6:``,agent_addr:`10.250.0.13:9223`}],v=[{...r[0],id:31,name:`eu-central-frankfurt-primary-edge-gateway-node-alpha-01`,public_domain:`very-long-edge-gateway-subdomain.eu-central.example.com`,public_ipv4:`192.0.2.31`,public_ipv6:`2001:0db8:85a3:0000:0000:8a2e:0370:7334`,agent_addr:`10.250.0.31:9223`,core_running:!0},{...r[2],id:32,name:`us-east-ashburn-egress-relay-with-extended-diagnostic-name-02`,public_domain:`us-east-ashburn-egress-relay.internal-cluster.example.com`,public_ipv4:`203.0.113.32`,public_ipv6:`2001:0db8:0001:0002:0003:0004:0005:0006`,agent_addr:`10.250.0.32:9223`,core_running:!1,last_error:`agent heartbeat delayed: dial tcp [2001:0db8:0001:0002:0003:0004:0005:0006]:9223: context deadline exceeded`}],y=[{...r[0],id:41,name:`pending-xray-41`,core_running:!1,last_seen_at:null,config_mode:`raw`,client_transport:`ws`,transit_transport:`xhttp`,public_domain:`pending-41.example.com`},{...r[1],id:42,name:`disabled-haproxy-42`,enabled:!1,core_running:!1,config_mode:`raw`,public_domain:``}],b=i.meta({title:`Nodes/NodesTable`,component:l,args:{nodes:g,loading:!1,error:null,onRetry:m(),counts:u(g),filter:`all`,onFilterChange:m(),coreFilter:`all`,onCoreFilterChange:m(),search:``,onSearchChange:m(),isFiltered:!1,onClearFilters:m(),onAddNode:m(),pendingActionNodeId:null,onSync:m(),onRestart:m(),onToggleEnabled:m(),onDelete:m()}}),x=b.story({play:async({canvasElement:e})=>{let t=h(e).getByRole(`table`),n=h(t).getByText(`core-de-02`).closest(`tr`),r=h(n).getAllByRole(`cell`)[0];p(h(r).queryByText(`core-de-02.example.com`)).toBeNull(),p(h(n).getByTestId(`node-endpoint-domain-1`)).toHaveTextContent(`core-de-02.example.com`);let i=h(t).getByText(`edge-eu-01`).closest(`tr`);p(h(i).queryByTestId(`node-endpoint-domain-2`)).toBeNull(),await d(e)}}),S=b.story({args:{nodes:_,counts:u(_)},play:async({canvasElement:e})=>{let t=h(e).getByRole(`table`),n=h(t).getByText(`edge-ip-only-01`).closest(`tr`),r=h(n).getAllByRole(`cell`)[0];p(h(r).queryByText(`192.0.2.11`)).toBeNull(),p(h(r).queryByText(/10\.250\.0\.11:9223/)).toBeNull(),p(h(n).queryByTestId(`node-endpoint-domain-11`)).toBeNull(),await d(e)}}),C=b.story({args:{nodes:v,counts:u(v)}}),w=b.story({args:{nodes:y,counts:u(y)}}),T=b.story({render:e=>(0,f.jsx)(`div`,{className:`mx-auto w-[840px] max-w-full`,children:(0,f.jsx)(l,{...e})}),play:async({canvasElement:e})=>{await d(e)}}),E=b.story({args:{nodes:[],loading:!0,counts:u([])}}),D=b.story({args:{nodes:[],error:`Failed to reach control plane API (502 Bad Gateway)`,counts:u([])}}),O=b.story({args:{nodes:[],isFiltered:!1,counts:u([])}}),k=b.story({args:{nodes:[],isFiltered:!0,search:`nonexistent-node`,counts:u(g)}}),A=b.story({globals:{locale:`ru`},play:async({canvasElement:e})=>{await d(e)}}),j=[`DefaultCluster`,`WithoutPublicDomains`,`LongNamesAndDomains`,`PendingDisabledAndRawOverride`,`NarrowDesktopScroll`,`LoadingState`,`ErrorState`,`EmptyState`,`FilteredEmptyState`,`RussianLocale`],x.input.parameters={...x.input.parameters,docs:{...x.input.parameters?.docs,source:{originalSource:`meta.story({
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    const table = canvas.getByRole('table');
    const row1 = within(table).getByText('core-de-02').closest('tr')!;
    const firstCell1 = within(row1).getAllByRole('cell')[0]!;
    expect(within(firstCell1).queryByText('core-de-02.example.com')).toBeNull();
    expect(within(row1).getByTestId('node-endpoint-domain-1')).toHaveTextContent('core-de-02.example.com');

    const row2 = within(table).getByText('edge-eu-01').closest('tr')!;
    expect(within(row2).queryByTestId('node-endpoint-domain-2')).toBeNull();

    await assertTableAlignmentAndCleanColumns(canvasElement);
  },
})`,...x.input.parameters?.docs?.source}}},S.input.parameters={...S.input.parameters,docs:{...S.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    nodes: NO_DOMAIN_NODES,
    counts: computeCounts(NO_DOMAIN_NODES),
  },
  play: async ({ canvasElement }) => {
    const table = within(canvasElement).getByRole('table');
    const row11 = within(table).getByText('edge-ip-only-01').closest('tr')!;
    const firstCell11 = within(row11).getAllByRole('cell')[0]!;
    expect(within(firstCell11).queryByText('192.0.2.11')).toBeNull();
    expect(within(firstCell11).queryByText(/10\\.250\\.0\\.11:9223/)).toBeNull();
    expect(within(row11).queryByTestId('node-endpoint-domain-11')).toBeNull();
    await assertTableAlignmentAndCleanColumns(canvasElement);
  },
})`,...S.input.parameters?.docs?.source}}},C.input.parameters={...C.input.parameters,docs:{...C.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    nodes: LONG_STRINGS_NODES,
    counts: computeCounts(LONG_STRINGS_NODES),
  },
})`,...C.input.parameters?.docs?.source}}},w.input.parameters={...w.input.parameters,docs:{...w.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    nodes: PENDING_DISABLED_RAW_NODES,
    counts: computeCounts(PENDING_DISABLED_RAW_NODES),
  },
})`,...w.input.parameters?.docs?.source}}},T.input.parameters={...T.input.parameters,docs:{...T.input.parameters?.docs,source:{originalSource:`meta.story({
  render: (args) => (
    <div className="mx-auto w-[840px] max-w-full">
      <NodesTable {...args} />
    </div>
  ),
  play: async ({ canvasElement }) => {
    await assertTableAlignmentAndCleanColumns(canvasElement);
  },
})`,...T.input.parameters?.docs?.source}}},E.input.parameters={...E.input.parameters,docs:{...E.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    nodes: [],
    loading: true,
    counts: computeCounts([]),
  },
})`,...E.input.parameters?.docs?.source}}},D.input.parameters={...D.input.parameters,docs:{...D.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    nodes: [],
    error: 'Failed to reach control plane API (502 Bad Gateway)',
    counts: computeCounts([]),
  },
})`,...D.input.parameters?.docs?.source}}},O.input.parameters={...O.input.parameters,docs:{...O.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    nodes: [],
    isFiltered: false,
    counts: computeCounts([]),
  },
})`,...O.input.parameters?.docs?.source}}},k.input.parameters={...k.input.parameters,docs:{...k.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    nodes: [],
    isFiltered: true,
    search: 'nonexistent-node',
    counts: computeCounts(MIXED_CLUSTER_NODES),
  },
})`,...k.input.parameters?.docs?.source}}},A.input.parameters={...A.input.parameters,docs:{...A.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: {
    locale: 'ru',
  },
  play: async ({ canvasElement }) => {
    await assertTableAlignmentAndCleanColumns(canvasElement);
  },
})`,...A.input.parameters?.docs?.source}}}})))()}M();export{x as DefaultCluster,O as EmptyState,D as ErrorState,k as FilteredEmptyState,E as LoadingState,C as LongNamesAndDomains,T as NarrowDesktopScroll,w as PendingDisabledAndRawOverride,A as RussianLocale,S as WithoutPublicDomains,j as __namedExportsOrder};