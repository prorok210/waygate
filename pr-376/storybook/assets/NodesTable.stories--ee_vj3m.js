import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-F7CHzjoC.js";import{t as a}from"./jsx-runtime-DclU3Yl9.js";import{t as o,y as s}from"./ui-C7Cw49sx.js";import{a as c,d as l}from"./fixtures-DTO4psrU.js";import{f as u,t as d}from"./mirrors-BBy7W9Vu.js";import{n as f,t as p}from"./NodesTable-DzplGAKl.js";function m(e){return{total:e.length,online:e.filter(e=>e.enabled&&e.last_seen_at!==null&&!e.last_error).length,enabled:e.filter(e=>e.enabled).length,disabled:e.filter(e=>!e.enabled).length,attention:e.filter(e=>e.enabled&&!!e.last_error).length}}async function h(e){let t=S(e).getByRole(`table`),n=S(t).getAllByRole(`columnheader`),r=n[n.length-1],i=S(t).getAllByRole(`row`).slice(1),a=r.getBoundingClientRect();for(let e of i){let t=S(e).getAllByRole(`cell`),n=t[0],i=t[t.length-1],o=S(i).getAllByRole(`button`).slice(-1)[0],s=getComputedStyle(i),c=getComputedStyle(r),l=a.right-Number.parseFloat(c.paddingRight||`0`),u=i.getBoundingClientRect().right-Number.parseFloat(s.paddingRight||`0`),d=o.getBoundingClientRect();y(Math.abs(l-u)).toBeLessThanOrEqual(2),y(Math.abs(u-d.right)).toBeLessThanOrEqual(2),y(S(n).queryByText(/\.example\.com/)).toBeNull();let f=e.getBoundingClientRect(),p=(f.top+f.bottom)/2;for(let e of t){let t=e.firstElementChild;if(t){let e=t.getBoundingClientRect();y(Math.abs((e.top+e.bottom)/2-p)).toBeLessThanOrEqual(2)}}}}function g(e){let t=e.match(/rgba?\((\d+),\s*(\d+),\s*(\d+)/);return t?[Number(t[1]),Number(t[2]),Number(t[3])]:[0,0,0]}function _(e,t){let n=([e,t,n])=>{let r=[e,t,n].map(e=>{let t=e/255;return t<=.03928?t/12.92:((t+.055)/1.055)**2.4});return .2126*r[0]+.7152*r[1]+.0722*r[2]},r=n(g(e)),i=n(g(t)),[a,o]=r>=i?[r,i]:[i,r];return(a+.05)/(o+.05)}var v,y,b,x,S,C,w,T,E,D,O,k,A,j,M,N,P,F,I,L,R,z,B,V,H;function U(){return(U=e((()=>{n(),i(),l(),o(),d(),f(),v=a(),t(),{expect:y,fn:b,userEvent:x,within:S}=__STORYBOOK_MODULE_TEST__,C=[{...c[0],core_running:!0},{...c[1],public_domain:``,public_ipv6:``,core_running:!0},{...c[2],core_running:!1},{...c[3],public_domain:``,last_seen_at:null}],w=[{...c[0],id:11,name:`edge-ip-only-01`,public_domain:``,public_ipv4:`192.0.2.11`,public_ipv6:`2001:db8::11`,agent_addr:`10.250.0.11:9223`,core_running:!0},{...c[1],id:12,name:`relay-v4-only-02`,public_domain:``,public_ipv4:`198.51.100.12`,public_ipv6:``,agent_addr:`10.250.0.12:9223`,core_running:!0},{...c[3],id:13,name:`agent-no-public-ip-03`,public_domain:``,public_ipv4:``,public_ipv6:``,agent_addr:`10.250.0.13:9223`}],T=[{...c[0],id:31,name:`eu-central-frankfurt-primary-edge-gateway-node-alpha-01`,public_domain:`very-long-edge-gateway-subdomain.eu-central.example.com`,public_ipv4:`192.0.2.31`,public_ipv6:`2001:0db8:85a3:0000:0000:8a2e:0370:7334`,agent_addr:`10.250.0.31:9223`,core_running:!0},{...c[2],id:32,name:`us-east-ashburn-egress-relay-with-extended-diagnostic-name-02`,public_domain:`us-east-ashburn-egress-relay.internal-cluster.example.com`,public_ipv4:`203.0.113.32`,public_ipv6:`2001:0db8:0001:0002:0003:0004:0005:0006`,agent_addr:`10.250.0.32:9223`,core_running:!1,last_error:`agent heartbeat delayed: dial tcp [2001:0db8:0001:0002:0003:0004:0005:0006]:9223: context deadline exceeded`}],E=[{...c[0],id:41,name:`pending-xray-41`,core_running:!1,last_seen_at:null,config_mode:`raw`,client_transport:`ws`,transit_transport:`xhttp`,public_domain:`pending-41.example.com`},{...c[1],id:42,name:`disabled-haproxy-42`,enabled:!1,core_running:!1,config_mode:`raw`,public_domain:``}],D=[{...c[0],id:51,name:`sb-edge-eu-01`,core_type:`singbox`,core_running:!0,public_domain:`sb-edge-eu-01.example.com`,public_ipv4:`198.51.100.51`,public_ipv6:`2001:db8::51`,agent_addr:`10.250.0.51:9223`,core_config:{transit_transport:`vision`,transit_port:8444},client_inbounds:[{tag:`hy2-8443`,label:`Hy2`,enabled:!0,is_default:!0,protocol:`hysteria2`,transport:`hysteria2`,security_mode:`tls`,listen_port:8443,published_port:8443,listen_scope:`public`,network:`udp`,behind_sni_mux:!1,sni_routable:!1,supports_l4_passthrough:!1,wire_tag_prefix:`hy2-8443`,sni:`sb-edge-eu-01.example.com`},{tag:`tuic-9443`,label:`TUIC`,enabled:!0,is_default:!1,protocol:`tuic`,transport:`tuic`,security_mode:`tls`,listen_port:9443,published_port:9443,listen_scope:`public`,network:`udp`,behind_sni_mux:!1,sni_routable:!1,supports_l4_passthrough:!1,wire_tag_prefix:`tuic-9443`,sni:`sb-edge-eu-01.example.com`},{tag:`anytls-10443`,label:`AnyTLS`,enabled:!0,is_default:!1,protocol:`anytls`,transport:`anytls`,security_mode:`tls`,listen_port:10443,published_port:10443,listen_scope:`public`,network:`tcp`,behind_sni_mux:!1,sni_routable:!0,supports_l4_passthrough:!0,wire_tag_prefix:`anytls-10443`,sni:`sb-edge-eu-01.example.com`},{tag:`vless-443`,label:`VLESS`,enabled:!0,is_default:!1,protocol:`vless`,transport:`vision`,security_mode:`reality`,listen_port:443,published_port:443,listen_scope:`public`,network:`tcp`,behind_sni_mux:!1,sni_routable:!0,supports_l4_passthrough:!0,wire_tag_prefix:`vless-443`,sni:`sb-edge-eu-01.example.com`}]},...C.slice(0,2)],O=r.meta({title:`Nodes/NodesTable`,component:p,args:{nodes:C,loading:!1,error:null,onRetry:b(),counts:m(C),filter:`all`,onFilterChange:b(),coreFilter:`all`,onCoreFilterChange:b(),search:``,onSearchChange:b(),isFiltered:!1,onClearFilters:b(),onAddNode:b(),pendingActionNodeId:null,onSync:b(),onRestart:b(),onToggleEnabled:b(),onDelete:b()}}),k=O.story({play:async({canvasElement:e})=>{let t=S(e).getByRole(`table`),n=S(t).getByText(`core-de-02`).closest(`tr`),r=S(n).getAllByRole(`cell`)[0];y(S(r).queryByText(`core-de-02.example.com`)).toBeNull(),y(S(n).getByTestId(`node-endpoint-domain-1`)).toHaveTextContent(`core-de-02.example.com`);let i=S(t).getByText(`edge-eu-01`).closest(`tr`);y(S(i).queryByTestId(`node-endpoint-domain-2`)).toBeNull(),await h(e)}}),A=O.story({args:{nodes:w,counts:m(w)},play:async({canvasElement:e})=>{let t=S(e).getByRole(`table`),n=S(t).getByText(`edge-ip-only-01`).closest(`tr`),r=S(n).getAllByRole(`cell`)[0];y(S(r).queryByText(`192.0.2.11`)).toBeNull(),y(S(r).queryByText(/10\.250\.0\.11:9223/)).toBeNull(),y(S(n).queryByTestId(`node-endpoint-domain-11`)).toBeNull(),await h(e)}}),j=O.story({args:{nodes:T,counts:m(T)}}),M=O.story({args:{nodes:E,counts:m(E)}}),N=O.story({render:e=>(0,v.jsx)(`div`,{className:`mx-auto w-[840px] max-w-full`,children:(0,v.jsx)(p,{...e})}),play:async({canvasElement:e})=>{await h(e)}}),P=O.story({args:{nodes:D,counts:m(D)},render:e=>(0,v.jsx)(`div`,{className:`mx-auto w-[1142px] max-w-full`,children:(0,v.jsx)(p,{...e})}),play:async({canvasElement:e})=>{await h(e);let t=S(e).getByRole(`table`),n=S(t).getByText(`sb-edge-eu-01`).closest(`tr`),r=S(n).getByTestId(`node-transport-extra-overflow`),i=S(n).getByTestId(`node-actions-51`).closest(`td`),a=t.parentElement;y(a.scrollWidth).toBeLessThanOrEqual(a.clientWidth+1),y(r.getBoundingClientRect().right).toBeLessThanOrEqual(i.getBoundingClientRect().left)}}),F=O.story({args:{nodes:[],loading:!0,counts:m([])}}),I=O.story({args:{nodes:[],error:`Failed to reach control plane API (502 Bad Gateway)`,counts:m([])}}),L=O.story({args:{nodes:[],isFiltered:!1,counts:m([])}}),R=O.story({args:{nodes:[],isFiltered:!0,search:`nonexistent-node`,counts:m(C)}}),z=O.story({args:{renderIpBadges:e=>e.id===3?(0,v.jsx)(`div`,{className:`flex flex-wrap items-center gap-1`,children:(0,v.jsx)(s,{variant:`drifted`,label:`IP Drift`,size:`sm`})}):null,getExtraErrors:e=>e.id===3?[{id:`ip-probe`,title:`IP probe failed (IPV4)`,message:`IPV4 203.0.113.77:8443 — tcp dial timeout`,actionLink:{label:`IP tab`,to:`/nodes/3`,search:{tab:`ip`}}}]:[]},play:async({canvasElement:e})=>{let t=S(e).getByRole(`table`);await y(S(t).getByText(`IP Drift`)).toBeVisible(),await h(e);let n=S(t).getByTestId(`node-error-trigger-3`);await y(n).toHaveTextContent(`2 errors`),await x.click(n);let r=await S(document.body).findByTestId(`node-error-popover-3`);await y(r).toHaveTextContent(`IP probe failed (IPV4)`),await y(r).toHaveTextContent(`IPV4 203.0.113.77:8443 — tcp dial timeout`)}}),B=O.story({globals:{locale:`ru`},play:async({canvasElement:e})=>{await h(e)}}),V=O.story({globals:{theme:`dark`},args:{renderMirrorBadge:e=>e.id===2?(0,v.jsx)(u,{summary:{total:1,active:1,degraded:0,error:0,expiringSoon:0,urls:[`https://mirror-1.example.com`]}}):e.id===4?(0,v.jsx)(u,{summary:{total:2,active:1,degraded:1,error:0,expiringSoon:0,urls:[`https://mirror-2.example.com`,`https://mirror-3.example.com`]}}):null},play:async({canvasElement:e})=>{let t=S(e).getAllByTestId(`node-mirror-indicator`);await y(t).toHaveLength(2);for(let e of t){await y(e).toBeVisible();let t=getComputedStyle(e);await y(Number.parseFloat(t.opacity)).toBeGreaterThan(.9),await y(_(t.color,t.backgroundColor)).toBeGreaterThanOrEqual(4.5)}}}),H=[`DefaultCluster`,`WithoutPublicDomains`,`LongNamesAndDomains`,`PendingDisabledAndRawOverride`,`NarrowDesktopScroll`,`SingboxMultiprotocolDesktop`,`LoadingState`,`ErrorState`,`EmptyState`,`FilteredEmptyState`,`WithIpShowcaseBadges`,`RussianLocale`,`WithMirrorBadges`],k.input.parameters={...k.input.parameters,docs:{...k.input.parameters?.docs,source:{originalSource:`meta.story({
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
})`,...k.input.parameters?.docs?.source}}},A.input.parameters={...A.input.parameters,docs:{...A.input.parameters?.docs,source:{originalSource:`meta.story({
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
})`,...A.input.parameters?.docs?.source}}},j.input.parameters={...j.input.parameters,docs:{...j.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    nodes: LONG_STRINGS_NODES,
    counts: computeCounts(LONG_STRINGS_NODES),
  },
})`,...j.input.parameters?.docs?.source}}},M.input.parameters={...M.input.parameters,docs:{...M.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    nodes: PENDING_DISABLED_RAW_NODES,
    counts: computeCounts(PENDING_DISABLED_RAW_NODES),
  },
})`,...M.input.parameters?.docs?.source}}},N.input.parameters={...N.input.parameters,docs:{...N.input.parameters?.docs,source:{originalSource:`meta.story({
  render: (args) => (
    <div className="mx-auto w-[840px] max-w-full">
      <NodesTable {...args} />
    </div>
  ),
  play: async ({ canvasElement }) => {
    await assertTableAlignmentAndCleanColumns(canvasElement);
  },
})`,...N.input.parameters?.docs?.source}}},P.input.parameters={...P.input.parameters,docs:{...P.input.parameters?.docs,source:{originalSource:`meta.story({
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
})`,...P.input.parameters?.docs?.source}}},F.input.parameters={...F.input.parameters,docs:{...F.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    nodes: [],
    loading: true,
    counts: computeCounts([]),
  },
})`,...F.input.parameters?.docs?.source}}},I.input.parameters={...I.input.parameters,docs:{...I.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    nodes: [],
    error: 'Failed to reach control plane API (502 Bad Gateway)',
    counts: computeCounts([]),
  },
})`,...I.input.parameters?.docs?.source}}},L.input.parameters={...L.input.parameters,docs:{...L.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    nodes: [],
    isFiltered: false,
    counts: computeCounts([]),
  },
})`,...L.input.parameters?.docs?.source}}},R.input.parameters={...R.input.parameters,docs:{...R.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    nodes: [],
    isFiltered: true,
    search: 'nonexistent-node',
    counts: computeCounts(MIXED_CLUSTER_NODES),
  },
})`,...R.input.parameters?.docs?.source}}},z.input.parameters={...z.input.parameters,docs:{...z.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    renderIpBadges: (node) =>
      node.id === 3 ? (
        <div className="flex flex-wrap items-center gap-1">
          <StatusBadge variant="drifted" label="IP Drift" size="sm" />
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
    await expect(within(table).getByText('IP Drift')).toBeVisible();
    await assertTableAlignmentAndCleanColumns(canvasElement);

    const errorTrigger = within(table).getByTestId('node-error-trigger-3');
    await expect(errorTrigger).toHaveTextContent('2 errors');
    await userEvent.click(errorTrigger);
    const popover = await within(document.body).findByTestId('node-error-popover-3');
    await expect(popover).toHaveTextContent('IP probe failed (IPV4)');
    await expect(popover).toHaveTextContent('IPV4 203.0.113.77:8443 — tcp dial timeout');
  },
})`,...z.input.parameters?.docs?.source}}},B.input.parameters={...B.input.parameters,docs:{...B.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: {
    locale: 'ru',
  },
  play: async ({ canvasElement }) => {
    await assertTableAlignmentAndCleanColumns(canvasElement);
  },
})`,...B.input.parameters?.docs?.source}}},V.input.parameters={...V.input.parameters,docs:{...V.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: {
    theme: 'dark',
  },
  args: {
    renderMirrorBadge: (node) => {
      if (node.id === 2) {
        return (
          <NodeMirrorIndicator
            summary={{
              total: 1,
              active: 1,
              degraded: 0,
              error: 0,
              expiringSoon: 0,
              urls: ['https://mirror-1.example.com'],
            }}
          />
        );
      }
      if (node.id === 4) {
        return (
          <NodeMirrorIndicator
            summary={{
              total: 2,
              active: 1,
              degraded: 1,
              error: 0,
              expiringSoon: 0,
              urls: ['https://mirror-2.example.com', 'https://mirror-3.example.com'],
            }}
          />
        );
      }
      return null;
    },
  },
  play: async ({ canvasElement }) => {
    const badges = within(canvasElement).getAllByTestId('node-mirror-indicator');
    await expect(badges).toHaveLength(2);
    for (const badge of badges) {
      await expect(badge).toBeVisible();
      const styles = getComputedStyle(badge);
      await expect(Number.parseFloat(styles.opacity)).toBeGreaterThan(0.9);
      await expect(contrastRatio(styles.color, styles.backgroundColor)).toBeGreaterThanOrEqual(4.5);
    }
  },
})`,...V.input.parameters?.docs?.source}}}})))()}U();export{k as DefaultCluster,L as EmptyState,I as ErrorState,R as FilteredEmptyState,F as LoadingState,j as LongNamesAndDomains,N as NarrowDesktopScroll,M as PendingDisabledAndRawOverride,B as RussianLocale,P as SingboxMultiprotocolDesktop,z as WithIpShowcaseBadges,V as WithMirrorBadges,A as WithoutPublicDomains,H as __namedExportsOrder};