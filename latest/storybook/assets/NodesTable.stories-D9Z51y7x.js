import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{D as t,E as n}from"./emotion-EJbHKSKA.js";import{At as r,Dt as i,n as a,t as o}from"./preview-BvolRjHP.js";import{t as s}from"./jsx-runtime-DclU3Yl9.js";import{j as c,u as l}from"./queryString-Bpx7qnpW.js";import{n as u,t as d}from"./NodesTable-BTtacFna.js";function f(e){return{total:e.length,online:e.filter(e=>e.enabled&&e.last_seen_at!==null&&!e.last_error).length,enabled:e.filter(e=>e.enabled).length,disabled:e.filter(e=>!e.enabled).length,attention:e.filter(e=>e.enabled&&!!e.last_error).length}}async function p(e){let t=_(e).getByRole(`table`),n=_(t).getAllByRole(`columnheader`),r=n[n.length-1],i=_(t).getAllByRole(`row`).slice(1),a=r.getBoundingClientRect();for(let e of i){let t=_(e).getAllByRole(`cell`),n=t[0],i=t[t.length-1],o=_(i).getAllByRole(`button`).slice(-1)[0],s=getComputedStyle(i),c=getComputedStyle(r),l=a.right-Number.parseFloat(c.paddingRight||`0`),u=i.getBoundingClientRect().right-Number.parseFloat(s.paddingRight||`0`),d=o.getBoundingClientRect();h(Math.abs(l-u)).toBeLessThanOrEqual(2),h(Math.abs(u-d.right)).toBeLessThanOrEqual(2),h(_(n).queryByText(/\.example\.com/)).toBeNull();let f=e.getBoundingClientRect(),p=(f.top+f.bottom)/2;for(let e of t){let t=e.firstElementChild;if(t){let e=t.getBoundingClientRect();h(Math.abs((e.top+e.bottom)/2-p)).toBeLessThanOrEqual(2)}}}}var m,h,g,_,v,y,b,x,S,C,w,T,E,D,O,k,A,j,M,N,P;function F(){return(F=e((()=>{n(),o(),r(),l(),u(),m=s(),t(),{expect:h,fn:g,within:_}=__STORYBOOK_MODULE_TEST__,v=[{...i[0],core_running:!0},{...i[1],public_domain:``,public_ipv6:``,core_running:!0},{...i[2],core_running:!1},{...i[3],public_domain:``,last_seen_at:null}],y=[{...i[0],id:11,name:`edge-ip-only-01`,public_domain:``,public_ipv4:`192.0.2.11`,public_ipv6:`2001:db8::11`,agent_addr:`10.250.0.11:9223`,core_running:!0},{...i[1],id:12,name:`relay-v4-only-02`,public_domain:``,public_ipv4:`198.51.100.12`,public_ipv6:``,agent_addr:`10.250.0.12:9223`,core_running:!0},{...i[3],id:13,name:`agent-no-public-ip-03`,public_domain:``,public_ipv4:``,public_ipv6:``,agent_addr:`10.250.0.13:9223`}],b=[{...i[0],id:31,name:`eu-central-frankfurt-primary-edge-gateway-node-alpha-01`,public_domain:`very-long-edge-gateway-subdomain.eu-central.example.com`,public_ipv4:`192.0.2.31`,public_ipv6:`2001:0db8:85a3:0000:0000:8a2e:0370:7334`,agent_addr:`10.250.0.31:9223`,core_running:!0},{...i[2],id:32,name:`us-east-ashburn-egress-relay-with-extended-diagnostic-name-02`,public_domain:`us-east-ashburn-egress-relay.internal-cluster.example.com`,public_ipv4:`203.0.113.32`,public_ipv6:`2001:0db8:0001:0002:0003:0004:0005:0006`,agent_addr:`10.250.0.32:9223`,core_running:!1,last_error:`agent heartbeat delayed: dial tcp [2001:0db8:0001:0002:0003:0004:0005:0006]:9223: context deadline exceeded`}],x=[{...i[0],id:41,name:`pending-xray-41`,core_running:!1,last_seen_at:null,config_mode:`raw`,client_transport:`ws`,transit_transport:`xhttp`,public_domain:`pending-41.example.com`},{...i[1],id:42,name:`disabled-haproxy-42`,enabled:!1,core_running:!1,config_mode:`raw`,public_domain:``}],S=a.meta({title:`Nodes/NodesTable`,component:d,args:{nodes:v,loading:!1,error:null,onRetry:g(),counts:f(v),filter:`all`,onFilterChange:g(),coreFilter:`all`,onCoreFilterChange:g(),search:``,onSearchChange:g(),isFiltered:!1,onClearFilters:g(),onAddNode:g(),pendingActionNodeId:null,onSync:g(),onRestart:g(),onToggleEnabled:g(),onDelete:g()}}),C=S.story({play:async({canvasElement:e})=>{let t=_(e).getByRole(`table`),n=_(t).getByText(`core-de-02`).closest(`tr`),r=_(n).getAllByRole(`cell`)[0];h(_(r).queryByText(`core-de-02.example.com`)).toBeNull(),h(_(n).getByTestId(`node-endpoint-domain-1`)).toHaveTextContent(`core-de-02.example.com`);let i=_(t).getByText(`edge-eu-01`).closest(`tr`);h(_(i).queryByTestId(`node-endpoint-domain-2`)).toBeNull(),await p(e)}}),w=S.story({args:{nodes:y,counts:f(y)},play:async({canvasElement:e})=>{let t=_(e).getByRole(`table`),n=_(t).getByText(`edge-ip-only-01`).closest(`tr`),r=_(n).getAllByRole(`cell`)[0];h(_(r).queryByText(`192.0.2.11`)).toBeNull(),h(_(r).queryByText(/10\.250\.0\.11:9223/)).toBeNull(),h(_(n).queryByTestId(`node-endpoint-domain-11`)).toBeNull(),await p(e)}}),T=S.story({args:{nodes:b,counts:f(b)}}),E=S.story({args:{nodes:x,counts:f(x)}}),D=S.story({render:e=>(0,m.jsx)(`div`,{className:`mx-auto w-[840px] max-w-full`,children:(0,m.jsx)(d,{...e})}),play:async({canvasElement:e})=>{await p(e)}}),O=S.story({args:{nodes:[],loading:!0,counts:f([])}}),k=S.story({args:{nodes:[],error:`Failed to reach control plane API (502 Bad Gateway)`,counts:f([])}}),A=S.story({args:{nodes:[],isFiltered:!1,counts:f([])}}),j=S.story({args:{nodes:[],isFiltered:!0,search:`nonexistent-node`,counts:f(v)}}),M=S.story({args:{renderIpBadges:e=>e.id===3?(0,m.jsxs)(`div`,{className:`flex flex-wrap items-center gap-1`,children:[(0,m.jsx)(c,{variant:`verifying`,label:`Rot #801 · Verifying`,size:`sm`}),(0,m.jsx)(c,{variant:`failed`,label:`IP Failed`,size:`sm`})]}):null},play:async({canvasElement:e})=>{let t=_(e).getByRole(`table`);await h(_(t).getByText(`Rot #801 · Verifying`)).toBeVisible(),await h(_(t).getByText(`IP Failed`)).toBeVisible(),await p(e)}}),N=S.story({globals:{locale:`ru`},play:async({canvasElement:e})=>{await p(e)}}),P=[`DefaultCluster`,`WithoutPublicDomains`,`LongNamesAndDomains`,`PendingDisabledAndRawOverride`,`NarrowDesktopScroll`,`LoadingState`,`ErrorState`,`EmptyState`,`FilteredEmptyState`,`WithIpShowcaseBadges`,`RussianLocale`],C.input.parameters={...C.input.parameters,docs:{...C.input.parameters?.docs,source:{originalSource:`meta.story({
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
})`,...C.input.parameters?.docs?.source}}},w.input.parameters={...w.input.parameters,docs:{...w.input.parameters?.docs,source:{originalSource:`meta.story({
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
})`,...w.input.parameters?.docs?.source}}},T.input.parameters={...T.input.parameters,docs:{...T.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    nodes: LONG_STRINGS_NODES,
    counts: computeCounts(LONG_STRINGS_NODES),
  },
})`,...T.input.parameters?.docs?.source}}},E.input.parameters={...E.input.parameters,docs:{...E.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    nodes: PENDING_DISABLED_RAW_NODES,
    counts: computeCounts(PENDING_DISABLED_RAW_NODES),
  },
})`,...E.input.parameters?.docs?.source}}},D.input.parameters={...D.input.parameters,docs:{...D.input.parameters?.docs,source:{originalSource:`meta.story({
  render: (args) => (
    <div className="mx-auto w-[840px] max-w-full">
      <NodesTable {...args} />
    </div>
  ),
  play: async ({ canvasElement }) => {
    await assertTableAlignmentAndCleanColumns(canvasElement);
  },
})`,...D.input.parameters?.docs?.source}}},O.input.parameters={...O.input.parameters,docs:{...O.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    nodes: [],
    loading: true,
    counts: computeCounts([]),
  },
})`,...O.input.parameters?.docs?.source}}},k.input.parameters={...k.input.parameters,docs:{...k.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    nodes: [],
    error: 'Failed to reach control plane API (502 Bad Gateway)',
    counts: computeCounts([]),
  },
})`,...k.input.parameters?.docs?.source}}},A.input.parameters={...A.input.parameters,docs:{...A.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    nodes: [],
    isFiltered: false,
    counts: computeCounts([]),
  },
})`,...A.input.parameters?.docs?.source}}},j.input.parameters={...j.input.parameters,docs:{...j.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    nodes: [],
    isFiltered: true,
    search: 'nonexistent-node',
    counts: computeCounts(MIXED_CLUSTER_NODES),
  },
})`,...j.input.parameters?.docs?.source}}},M.input.parameters={...M.input.parameters,docs:{...M.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    renderIpBadges: (node) =>
      node.id === 3 ? (
        <div className="flex flex-wrap items-center gap-1">
          <StatusBadge variant="verifying" label="Rot #801 · Verifying" size="sm" />
          <StatusBadge variant="failed" label="IP Failed" size="sm" />
        </div>
      ) : null,
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    const table = canvas.getByRole('table');
    await expect(within(table).getByText('Rot #801 · Verifying')).toBeVisible();
    await expect(within(table).getByText('IP Failed')).toBeVisible();
    await assertTableAlignmentAndCleanColumns(canvasElement);
  },
})`,...M.input.parameters?.docs?.source}}},N.input.parameters={...N.input.parameters,docs:{...N.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: {
    locale: 'ru',
  },
  play: async ({ canvasElement }) => {
    await assertTableAlignmentAndCleanColumns(canvasElement);
  },
})`,...N.input.parameters?.docs?.source}}}})))()}F();export{C as DefaultCluster,A as EmptyState,k as ErrorState,j as FilteredEmptyState,O as LoadingState,T as LongNamesAndDomains,D as NarrowDesktopScroll,E as PendingDisabledAndRawOverride,N as RussianLocale,M as WithIpShowcaseBadges,w as WithoutPublicDomains,P as __namedExportsOrder};