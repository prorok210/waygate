import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-BiOTnGkD.js";import{t as a}from"./jsx-runtime-DclU3Yl9.js";import{c as o,r as s}from"./fixtures-CEq-Kwn0.js";import{P as c,c as l}from"./i18n-DGls51_H.js";import{n as u,t as d}from"./NodesTable-DVNt4Mcc.js";function f(e){return{total:e.length,online:e.filter(e=>e.enabled&&e.last_seen_at!==null&&!e.last_error).length,enabled:e.filter(e=>e.enabled).length,disabled:e.filter(e=>!e.enabled).length,attention:e.filter(e=>e.enabled&&!!e.last_error).length}}async function p(e){let t=v(e).getByRole(`table`),n=v(t).getAllByRole(`columnheader`),r=n[n.length-1],i=v(t).getAllByRole(`row`).slice(1),a=r.getBoundingClientRect();for(let e of i){let t=v(e).getAllByRole(`cell`),n=t[0],i=t[t.length-1],o=v(i).getAllByRole(`button`).slice(-1)[0],s=getComputedStyle(i),c=getComputedStyle(r),l=a.right-Number.parseFloat(c.paddingRight||`0`),u=i.getBoundingClientRect().right-Number.parseFloat(s.paddingRight||`0`),d=o.getBoundingClientRect();h(Math.abs(l-u)).toBeLessThanOrEqual(2),h(Math.abs(u-d.right)).toBeLessThanOrEqual(2),h(v(n).queryByText(/\.example\.com/)).toBeNull();let f=e.getBoundingClientRect(),p=(f.top+f.bottom)/2;for(let e of t){let t=e.firstElementChild;if(t){let e=t.getBoundingClientRect();h(Math.abs((e.top+e.bottom)/2-p)).toBeLessThanOrEqual(2)}}}}var m,h,g,_,v,y,b,x,S,C,w,T,E,D,O,k,A,j,M,N,P,F,I,L;function R(){return(R=e((()=>{n(),i(),o(),l(),u(),m=a(),t(),{expect:h,fn:g,userEvent:_,within:v}=__STORYBOOK_MODULE_TEST__,y=[{...s[0],core_running:!0},{...s[1],public_domain:``,public_ipv6:``,core_running:!0},{...s[2],core_running:!1},{...s[3],public_domain:``,last_seen_at:null}],b=[{...s[0],id:11,name:`edge-ip-only-01`,public_domain:``,public_ipv4:`192.0.2.11`,public_ipv6:`2001:db8::11`,agent_addr:`10.250.0.11:9223`,core_running:!0},{...s[1],id:12,name:`relay-v4-only-02`,public_domain:``,public_ipv4:`198.51.100.12`,public_ipv6:``,agent_addr:`10.250.0.12:9223`,core_running:!0},{...s[3],id:13,name:`agent-no-public-ip-03`,public_domain:``,public_ipv4:``,public_ipv6:``,agent_addr:`10.250.0.13:9223`}],x=[{...s[0],id:31,name:`eu-central-frankfurt-primary-edge-gateway-node-alpha-01`,public_domain:`very-long-edge-gateway-subdomain.eu-central.example.com`,public_ipv4:`192.0.2.31`,public_ipv6:`2001:0db8:85a3:0000:0000:8a2e:0370:7334`,agent_addr:`10.250.0.31:9223`,core_running:!0},{...s[2],id:32,name:`us-east-ashburn-egress-relay-with-extended-diagnostic-name-02`,public_domain:`us-east-ashburn-egress-relay.internal-cluster.example.com`,public_ipv4:`203.0.113.32`,public_ipv6:`2001:0db8:0001:0002:0003:0004:0005:0006`,agent_addr:`10.250.0.32:9223`,core_running:!1,last_error:`agent heartbeat delayed: dial tcp [2001:0db8:0001:0002:0003:0004:0005:0006]:9223: context deadline exceeded`}],S=[{...s[0],id:41,name:`pending-xray-41`,core_running:!1,last_seen_at:null,config_mode:`raw`,client_transport:`ws`,transit_transport:`xhttp`,public_domain:`pending-41.example.com`},{...s[1],id:42,name:`disabled-haproxy-42`,enabled:!1,core_running:!1,config_mode:`raw`,public_domain:``}],C=[{...s[0],id:51,name:`sb-edge-eu-01`,core_type:`singbox`,core_running:!0,public_domain:`sb-edge-eu-01.example.com`,public_ipv4:`198.51.100.51`,public_ipv6:`2001:db8::51`,agent_addr:`10.250.0.51:9223`,core_config:{transit_transport:`vision`,transit_port:8444},client_inbounds:[{tag:`hy2-8443`,label:`Hy2`,enabled:!0,is_default:!0,protocol:`hysteria2`,transport:`hysteria2`,security_mode:`tls`,listen_port:8443,published_port:8443,listen_scope:`public`,network:`udp`,behind_sni_mux:!1,sni_routable:!1,supports_l4_passthrough:!1,wire_tag_prefix:`hy2-8443`,sni:`sb-edge-eu-01.example.com`},{tag:`tuic-9443`,label:`TUIC`,enabled:!0,is_default:!1,protocol:`tuic`,transport:`tuic`,security_mode:`tls`,listen_port:9443,published_port:9443,listen_scope:`public`,network:`udp`,behind_sni_mux:!1,sni_routable:!1,supports_l4_passthrough:!1,wire_tag_prefix:`tuic-9443`,sni:`sb-edge-eu-01.example.com`},{tag:`anytls-10443`,label:`AnyTLS`,enabled:!0,is_default:!1,protocol:`anytls`,transport:`anytls`,security_mode:`tls`,listen_port:10443,published_port:10443,listen_scope:`public`,network:`tcp`,behind_sni_mux:!1,sni_routable:!0,supports_l4_passthrough:!0,wire_tag_prefix:`anytls-10443`,sni:`sb-edge-eu-01.example.com`},{tag:`vless-443`,label:`VLESS`,enabled:!0,is_default:!1,protocol:`vless`,transport:`vision`,security_mode:`reality`,listen_port:443,published_port:443,listen_scope:`public`,network:`tcp`,behind_sni_mux:!1,sni_routable:!0,supports_l4_passthrough:!0,wire_tag_prefix:`vless-443`,sni:`sb-edge-eu-01.example.com`}]},...y.slice(0,2)],w=r.meta({title:`Nodes/NodesTable`,component:d,args:{nodes:y,loading:!1,error:null,onRetry:g(),counts:f(y),filter:`all`,onFilterChange:g(),coreFilter:`all`,onCoreFilterChange:g(),search:``,onSearchChange:g(),isFiltered:!1,onClearFilters:g(),onAddNode:g(),pendingActionNodeId:null,onSync:g(),onRestart:g(),onToggleEnabled:g(),onDelete:g()}}),T=w.story({play:async({canvasElement:e})=>{let t=v(e).getByRole(`table`),n=v(t).getByText(`core-de-02`).closest(`tr`),r=v(n).getAllByRole(`cell`)[0];h(v(r).queryByText(`core-de-02.example.com`)).toBeNull(),h(v(n).getByTestId(`node-endpoint-domain-1`)).toHaveTextContent(`core-de-02.example.com`);let i=v(t).getByText(`edge-eu-01`).closest(`tr`);h(v(i).queryByTestId(`node-endpoint-domain-2`)).toBeNull(),await p(e)}}),E=w.story({args:{nodes:b,counts:f(b)},play:async({canvasElement:e})=>{let t=v(e).getByRole(`table`),n=v(t).getByText(`edge-ip-only-01`).closest(`tr`),r=v(n).getAllByRole(`cell`)[0];h(v(r).queryByText(`192.0.2.11`)).toBeNull(),h(v(r).queryByText(/10\.250\.0\.11:9223/)).toBeNull(),h(v(n).queryByTestId(`node-endpoint-domain-11`)).toBeNull(),await p(e)}}),D=w.story({args:{nodes:x,counts:f(x)}}),O=w.story({args:{nodes:S,counts:f(S)}}),k=w.story({render:e=>(0,m.jsx)(`div`,{className:`mx-auto w-[840px] max-w-full`,children:(0,m.jsx)(d,{...e})}),play:async({canvasElement:e})=>{await p(e)}}),A=w.story({args:{nodes:C,counts:f(C)},render:e=>(0,m.jsx)(`div`,{className:`mx-auto w-[1142px] max-w-full`,children:(0,m.jsx)(d,{...e})}),play:async({canvasElement:e})=>{await p(e);let t=v(e).getByRole(`table`),n=v(t).getByText(`sb-edge-eu-01`).closest(`tr`),r=v(n).getByTestId(`node-transport-extra-overflow`),i=v(n).getByTestId(`node-actions-51`).closest(`td`),a=t.parentElement;h(a.scrollWidth).toBeLessThanOrEqual(a.clientWidth+1),h(r.getBoundingClientRect().right).toBeLessThanOrEqual(i.getBoundingClientRect().left)}}),j=w.story({args:{nodes:[],loading:!0,counts:f([])}}),M=w.story({args:{nodes:[],error:`Failed to reach control plane API (502 Bad Gateway)`,counts:f([])}}),N=w.story({args:{nodes:[],isFiltered:!1,counts:f([])}}),P=w.story({args:{nodes:[],isFiltered:!0,search:`nonexistent-node`,counts:f(y)}}),F=w.story({args:{renderIpBadges:e=>e.id===3?(0,m.jsx)(`div`,{className:`flex flex-wrap items-center gap-1`,children:(0,m.jsx)(c,{variant:`verifying`,label:`IP Rotation #801 · Verifying`,size:`sm`})}):null,getExtraErrors:e=>e.id===3?[{id:`ip-probe`,title:`IP probe failed (IPV4)`,message:`IPV4 203.0.113.77:8443 — tcp dial timeout`,actionLink:{label:`IP tab`,to:`/nodes/3`,search:{tab:`ip`}}}]:[]},play:async({canvasElement:e})=>{let t=v(e).getByRole(`table`);await h(v(t).getByText(`IP Rotation #801 · Verifying`)).toBeVisible(),await p(e);let n=v(t).getByTestId(`node-error-trigger-3`);await h(n).toHaveTextContent(`2 errors`),await _.click(n);let r=await v(document.body).findByTestId(`node-error-popover-3`);await h(r).toHaveTextContent(`IP probe failed (IPV4)`),await h(r).toHaveTextContent(`IPV4 203.0.113.77:8443 — tcp dial timeout`)}}),I=w.story({globals:{locale:`ru`},play:async({canvasElement:e})=>{await p(e)}}),L=[`DefaultCluster`,`WithoutPublicDomains`,`LongNamesAndDomains`,`PendingDisabledAndRawOverride`,`NarrowDesktopScroll`,`SingboxMultiprotocolDesktop`,`LoadingState`,`ErrorState`,`EmptyState`,`FilteredEmptyState`,`WithIpShowcaseBadges`,`RussianLocale`],T.input.parameters={...T.input.parameters,docs:{...T.input.parameters?.docs,source:{originalSource:`meta.story({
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
})`,...T.input.parameters?.docs?.source}}},E.input.parameters={...E.input.parameters,docs:{...E.input.parameters?.docs,source:{originalSource:`meta.story({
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
})`,...E.input.parameters?.docs?.source}}},D.input.parameters={...D.input.parameters,docs:{...D.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    nodes: LONG_STRINGS_NODES,
    counts: computeCounts(LONG_STRINGS_NODES),
  },
})`,...D.input.parameters?.docs?.source}}},O.input.parameters={...O.input.parameters,docs:{...O.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    nodes: PENDING_DISABLED_RAW_NODES,
    counts: computeCounts(PENDING_DISABLED_RAW_NODES),
  },
})`,...O.input.parameters?.docs?.source}}},k.input.parameters={...k.input.parameters,docs:{...k.input.parameters?.docs,source:{originalSource:`meta.story({
  render: (args) => (
    <div className="mx-auto w-[840px] max-w-full">
      <NodesTable {...args} />
    </div>
  ),
  play: async ({ canvasElement }) => {
    await assertTableAlignmentAndCleanColumns(canvasElement);
  },
})`,...k.input.parameters?.docs?.source}}},A.input.parameters={...A.input.parameters,docs:{...A.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    nodes: SINGBOX_MULTIPROTOCOL_NODES,
    counts: computeCounts(SINGBOX_MULTIPROTOCOL_NODES),
  },
  render: (args) => (
    <div className="mx-auto w-[1142px] max-w-full">
      <NodesTable {...args} />
    </div>
  ),
  play: async ({ canvasElement }) => {
    await assertTableAlignmentAndCleanColumns(canvasElement);
    const table = within(canvasElement).getByRole('table');
    const sbRow = within(table).getByText('sb-edge-eu-01').closest('tr')!;
    const overflowBadge = within(sbRow).getByTestId('node-transport-extra-overflow');
    const actionsCell = within(sbRow).getByTestId('node-actions-51').closest('td')!;
    const scrollWrap = table.parentElement!;
    expect(scrollWrap.scrollWidth).toBeLessThanOrEqual(scrollWrap.clientWidth + 1);
    expect(overflowBadge.getBoundingClientRect().right).toBeLessThanOrEqual(
      actionsCell.getBoundingClientRect().left,
    );
  },
})`,...A.input.parameters?.docs?.source}}},j.input.parameters={...j.input.parameters,docs:{...j.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    nodes: [],
    loading: true,
    counts: computeCounts([]),
  },
})`,...j.input.parameters?.docs?.source}}},M.input.parameters={...M.input.parameters,docs:{...M.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    nodes: [],
    error: 'Failed to reach control plane API (502 Bad Gateway)',
    counts: computeCounts([]),
  },
})`,...M.input.parameters?.docs?.source}}},N.input.parameters={...N.input.parameters,docs:{...N.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    nodes: [],
    isFiltered: false,
    counts: computeCounts([]),
  },
})`,...N.input.parameters?.docs?.source}}},P.input.parameters={...P.input.parameters,docs:{...P.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    nodes: [],
    isFiltered: true,
    search: 'nonexistent-node',
    counts: computeCounts(MIXED_CLUSTER_NODES),
  },
})`,...P.input.parameters?.docs?.source}}},F.input.parameters={...F.input.parameters,docs:{...F.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    renderIpBadges: (node) =>
      node.id === 3 ? (
        <div className="flex flex-wrap items-center gap-1">
          <StatusBadge variant="verifying" label="IP Rotation #801 · Verifying" size="sm" />
        </div>
      ) : null,
    getExtraErrors: (node) =>
      node.id === 3
        ? [
            {
              id: 'ip-probe',
              title: 'IP probe failed (IPV4)',
              message: 'IPV4 203.0.113.77:8443 — tcp dial timeout',
              actionLink: {
                label: 'IP tab',
                to: '/nodes/3',
                search: { tab: 'ip' },
              },
            },
          ]
        : [],
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    const table = canvas.getByRole('table');
    await expect(within(table).getByText('IP Rotation #801 · Verifying')).toBeVisible();
    await assertTableAlignmentAndCleanColumns(canvasElement);

    const errorTrigger = within(table).getByTestId('node-error-trigger-3');
    await expect(errorTrigger).toHaveTextContent('2 errors');
    await userEvent.click(errorTrigger);
    const popover = await within(document.body).findByTestId('node-error-popover-3');
    await expect(popover).toHaveTextContent('IP probe failed (IPV4)');
    await expect(popover).toHaveTextContent('IPV4 203.0.113.77:8443 — tcp dial timeout');
  },
})`,...F.input.parameters?.docs?.source}}},I.input.parameters={...I.input.parameters,docs:{...I.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: {
    locale: 'ru',
  },
  play: async ({ canvasElement }) => {
    await assertTableAlignmentAndCleanColumns(canvasElement);
  },
})`,...I.input.parameters?.docs?.source}}}})))()}R();export{T as DefaultCluster,N as EmptyState,M as ErrorState,P as FilteredEmptyState,j as LoadingState,D as LongNamesAndDomains,k as NarrowDesktopScroll,O as PendingDisabledAndRawOverride,I as RussianLocale,A as SingboxMultiprotocolDesktop,F as WithIpShowcaseBadges,E as WithoutPublicDomains,L as __namedExportsOrder};