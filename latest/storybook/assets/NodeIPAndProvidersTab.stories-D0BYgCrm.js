import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-BZExU-2b.js";import{n as a,t as o}from"./http-response-BkOidJ8Q.js";import{n as s,t as c}from"./http-T9733LiY.js";import{r as l,t as u}from"./handlers-Darzjgl6.js";import{a as d,r as f}from"./fixturesNodeDetail-CRaLYHRR.js";import{n as p,t as m}from"./NodeIPAndProvidersTab-B-VJm6Ep.js";async function h(e){await y(()=>{let t=e.querySelectorAll(`button[disabled][aria-busy="true"]`);g(t.length).toBe(0)},{timeout:5e3})}var g,_,v,y,b,x,S,C,w,T,E,D,O,k,A,j,M,N,P,F;function I(){return(I=e((()=>{n(),a(),s(),i(),d(),l(),p(),t(),{expect:g,fn:_,userEvent:v,waitFor:y,within:b}=__STORYBOOK_MODULE_TEST__,x=f(1),S=f(3),C=f(4),w=[{id:9101,node_id:x.node.id,node_name:x.node.name,family:`ipv4`,ip:`192.0.2.10`,port:443,ok:!0,rtt_ms:14,detail:`tls 1.3 ok (sni=edge.example.com)`,checked_at:`2026-12-02T14:58:00Z`},{id:9102,node_id:x.node.id,node_name:x.node.name,family:`ipv6`,ip:`2001:db8:a:1ffd::`,port:443,ok:!0,rtt_ms:19,detail:`tls 1.3 ok (sni=edge.example.com)`,checked_at:`2026-12-02T14:58:01Z`}],T=[w[0],{id:9103,node_id:x.node.id,node_name:x.node.name,family:`ipv6`,ip:`2001:db8:a:1ffd::1`,port:443,ok:!1,rtt_ms:0,detail:`tcp connect failed: dial tcp6 [2001:db8:a:1ffd::1]:443: connect: no route to host`,checked_at:`2026-12-02T14:58:05Z`}],E=r.meta({title:`Nodes/NodeIPAndProvidersTab`,component:m,parameters:{layout:`padded`,useMsw:!0},beforeEach({msw:e}){e.use(...u)},args:{detail:x,onEditNode:_()}}),D=E.story({play:async({canvasElement:e})=>{let t=b(e);await g(await t.findByRole(`button`,{name:`Run IP Check`})).toBeEnabled(),await g(t.queryByRole(`button`,{name:`Edit IP`})).toBeNull(),await g(t.queryByText(`Host IP in sync`)).toBeNull(),await g(t.getByTestId(`node-ip-card-ipv4`)).toBeVisible(),await g(t.getByTestId(`bound-provider-meta-2`)).toHaveTextContent(`Zone ID:`),await g(t.getAllByText(`[2001:db8::10]:443`).length).toBeGreaterThan(0),await h(e)}}),O=E.story({args:{detail:S},play:async({canvasElement:e})=>{let t=b(e),n=await t.findByTestId(`host-ip-drift-banner`);await g(n).toBeVisible(),await g(n).toHaveTextContent(`203.0.113.77 → 203.0.113.88`),await g(t.getByTestId(`apply-detected-ip-btn`)).toBeEnabled(),await h(e)}}),k=E.story({args:{detail:{...x,node:{...x.node,public_ipv4:`192.0.2.10`,public_ipv6:`2001:db8::10`,detected_ipv4:`198.51.100.77`,detected_ipv6:`2001:db8::99`,detected_ip_source:`tunnel_peer`,detected_ip_at:`2026-12-02T14:58:00Z`,ipv4_drift:!0,ipv6_drift:!0}}},play:async({canvasElement:e})=>{let t=b(e),n=await t.findByTestId(`host-ip-drift-banner`);await g(n).toHaveTextContent(`IPv4: 192.0.2.10 → 198.51.100.77`),await g(n).toHaveTextContent(`IPv6: 2001:db8::10 → 2001:db8::99`),await g(t.getByText(/Tunnel peer/i)).toBeVisible(),await g(t.getByRole(`switch`,{name:`Sync DNS after applying`})).toBeChecked(),await h(e)}}),A=E.story({args:{detail:{...x,latest_ip_checks:w}},beforeEach({msw:e}){e.use(c.get(`/api/v1/ip/checks`,()=>o.json({items:w})),...u)},play:async({canvasElement:e})=>{let t=await b(e).findByRole(`region`,{name:`Latest IP Health Checks`}),n=b(t).queryByRole(`table`);n&&(await g(b(n).getAllByText(`tls 1.3 ok (sni=edge.example.com)`)).toHaveLength(2),await g(getComputedStyle(n).tableLayout).toBe(`fixed`)),await h(e)}}),j=E.story({args:{detail:{...x,latest_ip_checks:T}},beforeEach({msw:e}){e.use(c.get(`/api/v1/ip/checks`,()=>o.json({items:T})),...u)},play:async({canvasElement:e})=>{let t=await b(e).findByRole(`region`,{name:`Latest IP Health Checks`}),n=`tcp connect failed: dial tcp6 [2001:db8:a:1ffd::1]:443: connect: no route to host`,r=b(t).queryByRole(`table`);if(r){await g(await b(r).findByText(n)).toBeVisible(),await g(getComputedStyle(r).tableLayout).toBe(`fixed`);let e=b(r).getAllByRole(`columnheader`);await g(e).toHaveLength(6);let t=e[0].getBoundingClientRect(),i=e[1].getBoundingClientRect(),a=e[2].getBoundingClientRect(),o=e[3].getBoundingClientRect(),s=e[4].getBoundingClientRect(),c=e[5].getBoundingClientRect();await g(t.width).toBeGreaterThanOrEqual(195),await g(i.width).toBeGreaterThanOrEqual(90),await g(a.width).toBeGreaterThanOrEqual(170),await g(o.width).toBeGreaterThanOrEqual(110),await g(s.width).toBeGreaterThanOrEqual(75),await g(c.width).toBeGreaterThanOrEqual(200),await g(document.documentElement.scrollWidth).toBeLessThanOrEqual(document.documentElement.clientWidth+1)}else await g(await b(t).findByText(n)).toBeVisible();await h(e)}}),M=E.story({args:{detail:{...C,node:{...C.node,detected_ipv4:``,detected_ipv6:``,detected_ip_source:void 0,detected_ip_at:null,ipv4_drift:!1,ipv6_drift:!1}}},play:async({canvasElement:e})=>{let t=b(e);await g(await t.findByText(`Not detected yet`)).toBeVisible(),await g(t.getByText(`No DNS provider bound to this node yet.`)).toBeVisible(),await h(e)}}),N=E.story({globals:{locale:`ru`},args:{detail:{...S,latest_ip_checks:T}},beforeEach({msw:e}){e.use(c.get(`/api/v1/ip/checks`,()=>o.json({items:T})),...u)},play:async({canvasElement:e})=>{let t=b(e);await g(await t.findByText(`Расхождение IP хоста`)).toBeVisible(),await h(e)}}),P=E.story({play:async({canvasElement:e})=>{let t=b(e),n=await t.findByTestId(`node-sync-dns-btn`);await g(n).toBeEnabled(),await v.click(n);let r=await b(document.body).findByTestId(`node-sync-dns-confirm-btn`);await v.click(r);let i=await t.findByTestId(`node-dns-sync-result`);await g(i).toHaveTextContent(`Updated`),await h(e)}}),F=[`DefaultBoundNode`,`HostIpDriftedBanner`,`DualStackDriftTunnelPeer`,`HealthChecksHealthyRows`,`HealthChecksLongErrorDetail`,`UnboundManualNode`,`RussianLocale`,`SyncDnsInteractiveFlow`],D.input.parameters={...D.input.parameters,docs:{...D.input.parameters?.docs,source:{originalSource:`meta.story({
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await expect(await canvas.findByRole('button', { name: 'Run IP Check' })).toBeEnabled();
    await expect(canvas.queryByRole('button', { name: 'Edit IP' })).toBeNull();
    await expect(canvas.queryByText('Host IP in sync')).toBeNull();
    await expect(canvas.getByTestId('node-ip-card-ipv4')).toBeVisible();
    await expect(canvas.getByTestId('bound-provider-meta-2')).toHaveTextContent('Zone ID:');
    await expect(canvas.getAllByText('[2001:db8::10]:443').length).toBeGreaterThan(0);
    await waitForButtonsSettled(canvasElement);
  },
})`,...D.input.parameters?.docs?.source}}},O.input.parameters={...O.input.parameters,docs:{...O.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    detail: detail3,
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    const driftBanner = await canvas.findByTestId('host-ip-drift-banner');
    await expect(driftBanner).toBeVisible();
    await expect(driftBanner).toHaveTextContent('203.0.113.77 → 203.0.113.88');
    await expect(canvas.getByTestId('apply-detected-ip-btn')).toBeEnabled();
    await waitForButtonsSettled(canvasElement);
  },
})`,...O.input.parameters?.docs?.source}}},k.input.parameters={...k.input.parameters,docs:{...k.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    detail: {
      ...detail1,
      node: {
        ...detail1.node,
        public_ipv4: '192.0.2.10',
        public_ipv6: '2001:db8::10',
        detected_ipv4: '198.51.100.77',
        detected_ipv6: '2001:db8::99',
        detected_ip_source: 'tunnel_peer',
        detected_ip_at: '2026-12-02T14:58:00Z',
        ipv4_drift: true,
        ipv6_drift: true,
      },
    },
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    const driftBanner = await canvas.findByTestId('host-ip-drift-banner');
    await expect(driftBanner).toHaveTextContent('IPv4: 192.0.2.10 → 198.51.100.77');
    await expect(driftBanner).toHaveTextContent('IPv6: 2001:db8::10 → 2001:db8::99');
    await expect(canvas.getByText(/Tunnel peer/i)).toBeVisible();
    await expect(canvas.getByRole('switch', { name: 'Sync DNS after applying' })).toBeChecked();
    await waitForButtonsSettled(canvasElement);
  },
})`,...k.input.parameters?.docs?.source}}},A.input.parameters={...A.input.parameters,docs:{...A.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    detail: { ...detail1, latest_ip_checks: HEALTHY_CHECKS },
  },
  beforeEach({ msw }) {
    msw.use(
      http.get('/api/v1/ip/checks', () => HttpResponse.json({ items: HEALTHY_CHECKS })),
      ...handlers,
    );
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    const region = await canvas.findByRole('region', { name: 'Latest IP Health Checks' });
    const table = within(region).queryByRole('table');
    if (table) {
      await expect(within(table).getAllByText('tls 1.3 ok (sni=edge.example.com)')).toHaveLength(2);
      await expect(getComputedStyle(table).tableLayout).toBe('fixed');
    }
    await waitForButtonsSettled(canvasElement);
  },
})`,...A.input.parameters?.docs?.source}}},j.input.parameters={...j.input.parameters,docs:{...j.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    detail: { ...detail1, latest_ip_checks: MIXED_LONG_ERROR_CHECKS },
  },
  beforeEach({ msw }) {
    msw.use(
      http.get('/api/v1/ip/checks', () => HttpResponse.json({ items: MIXED_LONG_ERROR_CHECKS })),
      ...handlers,
    );
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    const region = await canvas.findByRole('region', { name: 'Latest IP Health Checks' });
    const errorMsg = 'tcp connect failed: dial tcp6 [2001:db8:a:1ffd::1]:443: connect: no route to host';
    const table = within(region).queryByRole('table');
    if (table) {
      await expect(await within(table).findByText(errorMsg)).toBeVisible();
      await expect(getComputedStyle(table).tableLayout).toBe('fixed');

      const headers = within(table).getAllByRole('columnheader');
      await expect(headers).toHaveLength(6);
      const checkedAtRect = headers[0]!.getBoundingClientRect();
      const familyRect = headers[1]!.getBoundingClientRect();
      const endpointRect = headers[2]!.getBoundingClientRect();
      const resultRect = headers[3]!.getBoundingClientRect();
      const rttRect = headers[4]!.getBoundingClientRect();
      const detailRect = headers[5]!.getBoundingClientRect();
      await expect(checkedAtRect.width).toBeGreaterThanOrEqual(195);
      await expect(familyRect.width).toBeGreaterThanOrEqual(90);
      await expect(endpointRect.width).toBeGreaterThanOrEqual(170);
      await expect(resultRect.width).toBeGreaterThanOrEqual(110);
      await expect(rttRect.width).toBeGreaterThanOrEqual(75);
      await expect(detailRect.width).toBeGreaterThanOrEqual(200);
      await expect(document.documentElement.scrollWidth).toBeLessThanOrEqual(
        document.documentElement.clientWidth + 1,
      );
    } else {
      await expect(await within(region).findByText(errorMsg)).toBeVisible();
    }
    await waitForButtonsSettled(canvasElement);
  },
})`,...j.input.parameters?.docs?.source}}},M.input.parameters={...M.input.parameters,docs:{...M.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    detail: {
      ...unboundDetail,
      node: {
        ...unboundDetail.node,
        detected_ipv4: '',
        detected_ipv6: '',
        detected_ip_source: undefined,
        detected_ip_at: null,
        ipv4_drift: false,
        ipv6_drift: false,
      },
    },
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await expect(await canvas.findByText('Not detected yet')).toBeVisible();
    await expect(canvas.getByText('No DNS provider bound to this node yet.')).toBeVisible();
    await waitForButtonsSettled(canvasElement);
  },
})`,...M.input.parameters?.docs?.source}}},N.input.parameters={...N.input.parameters,docs:{...N.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: { locale: 'ru' },
  args: {
    detail: { ...detail3, latest_ip_checks: MIXED_LONG_ERROR_CHECKS },
  },
  beforeEach({ msw }) {
    msw.use(
      http.get('/api/v1/ip/checks', () => HttpResponse.json({ items: MIXED_LONG_ERROR_CHECKS })),
      ...handlers,
    );
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await expect(await canvas.findByText('Расхождение IP хоста')).toBeVisible();
    await waitForButtonsSettled(canvasElement);
  },
})`,...N.input.parameters?.docs?.source}}},P.input.parameters={...P.input.parameters,docs:{...P.input.parameters?.docs,source:{originalSource:`meta.story({
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    const syncBtn = await canvas.findByTestId('node-sync-dns-btn');
    await expect(syncBtn).toBeEnabled();
    await userEvent.click(syncBtn);
    const confirmBtn = await within(document.body).findByTestId('node-sync-dns-confirm-btn');
    await userEvent.click(confirmBtn);
    const banner = await canvas.findByTestId('node-dns-sync-result');
    await expect(banner).toHaveTextContent('Updated');
    await waitForButtonsSettled(canvasElement);
  },
})`,...P.input.parameters?.docs?.source}}}})))()}I();export{D as DefaultBoundNode,k as DualStackDriftTunnelPeer,A as HealthChecksHealthyRows,j as HealthChecksLongErrorDetail,O as HostIpDriftedBanner,N as RussianLocale,P as SyncDnsInteractiveFlow,M as UnboundManualNode,F as __namedExportsOrder};