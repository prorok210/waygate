import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-BpTsFqQZ.js";import{n as a,t as o}from"./http-response-BkOidJ8Q.js";import{n as s,t as c}from"./http-T9733LiY.js";import{r as l,t as u}from"./handlers-B4IbYnva.js";import{n as d,o as f}from"./fixturesProviders-DLOmFyik.js";import{i as p,s as m}from"./fixturesNodeDetail-BLNNSoAQ.js";import{n as h,t as g}from"./NodeIPAndProvidersTab-DXTrAIRP.js";async function _(e){await y(()=>{let t=e.querySelectorAll(`button[disabled][aria-busy="true"]`);v(t.length).toBe(0)},{timeout:5e3})}var v,y,b,x,S,C,w,T,E,D,O,k,A,j,M,N,P;function F(){return(F=e((()=>{n(),a(),s(),i(),m(),f(),l(),h(),t(),{expect:v,waitFor:y,within:b}=__STORYBOOK_MODULE_TEST__,x=p(1),S=p(3),C=p(4),w=[{id:9101,node_id:x.node.id,node_name:x.node.name,family:`ipv4`,ip:`192.0.2.10`,port:443,ok:!0,rtt_ms:14,detail:`tls 1.3 ok (sni=edge.example.com)`,checked_at:`2026-12-02T14:58:00Z`},{id:9102,node_id:x.node.id,node_name:x.node.name,family:`ipv6`,ip:`2001:db8:a:1ffd::`,port:443,ok:!0,rtt_ms:19,detail:`tls 1.3 ok (sni=edge.example.com)`,checked_at:`2026-12-02T14:58:01Z`}],T=[w[0],{id:9103,node_id:x.node.id,node_name:x.node.name,family:`ipv6`,ip:`2001:db8:a:1ffd::1`,port:443,ok:!1,rtt_ms:0,detail:`tcp connect failed: dial tcp6 [2001:db8:a:1ffd::1]:443: connect: no route to host`,checked_at:`2026-12-02T14:58:05Z`}],E=r.meta({title:`Nodes/NodeIPAndProvidersTab`,component:g,parameters:{layout:`padded`,useMsw:!0},beforeEach({msw:e}){e.use(...u)},args:{detail:x}}),D=E.story({play:async({canvasElement:e})=>{let t=b(e);await v(await t.findByRole(`button`,{name:`Change IP`})).toBeEnabled(),await v(t.getByRole(`button`,{name:`Run IP Check`})).toBeEnabled(),await t.findByTestId(`node-cloud-status-card`),await v(t.getByTestId(`bound-provider-meta-2`)).toHaveTextContent(`Zone ID:`),await v(t.getAllByText(`[2001:db8::10]:443`).length).toBeGreaterThan(0),await _(e)}}),O=E.story({args:{detail:{...x,latest_ip_checks:w}},beforeEach({msw:e}){e.use(c.get(`/api/v1/ip/checks`,()=>o.json({items:w})),...u)},play:async({canvasElement:e})=>{let t=await b(e).findByRole(`region`,{name:`Latest IP Health Checks`}),n=b(t).queryByRole(`table`);n&&(await v(b(n).getAllByText(`tls 1.3 ok (sni=edge.example.com)`)).toHaveLength(2),await v(getComputedStyle(n).tableLayout).toBe(`fixed`)),await _(e)}}),k=E.story({args:{detail:{...x,latest_ip_checks:T}},beforeEach({msw:e}){e.use(c.get(`/api/v1/ip/checks`,()=>o.json({items:T})),...u)},play:async({canvasElement:e})=>{let t=await b(e).findByRole(`region`,{name:`Latest IP Health Checks`}),n=`tcp connect failed: dial tcp6 [2001:db8:a:1ffd::1]:443: connect: no route to host`,r=b(t).queryByRole(`table`);if(r){await v(await b(r).findByText(n)).toBeVisible(),await v(getComputedStyle(r).tableLayout).toBe(`fixed`);let e=b(r).getAllByRole(`columnheader`);await v(e).toHaveLength(6);let t=e[0].getBoundingClientRect(),i=e[1].getBoundingClientRect(),a=e[2].getBoundingClientRect(),o=e[3].getBoundingClientRect(),s=e[4].getBoundingClientRect(),c=e[5].getBoundingClientRect();await v(t.width).toBeGreaterThanOrEqual(195),await v(i.width).toBeGreaterThanOrEqual(90),await v(a.width).toBeGreaterThanOrEqual(170),await v(o.width).toBeGreaterThanOrEqual(110),await v(s.width).toBeGreaterThanOrEqual(75),await v(c.width).toBeGreaterThanOrEqual(200),await v(document.documentElement.scrollWidth).toBeLessThanOrEqual(document.documentElement.clientWidth+1)}else await v(await b(t).findByText(n)).toBeVisible();await _(e)}}),A=E.story({args:{detail:S},play:async({canvasElement:e})=>{let t=b(e);await v(await t.findByRole(`button`,{name:`Verify New IP & Complete`})).toBeVisible(),await v(t.getByRole(`button`,{name:`Change IP`})).toBeDisabled(),await _(e)}}),j=E.story({beforeEach({msw:e}){let t=d[1][2];e.use(c.get(`/api/v1/nodes/:id/provider-info`,()=>o.json({node_id:1,supported:!0,provider_id:1,provider_name:`hetzner-de`,provider_kind:`hetzner`,server_id:t.id,server:t,ipv4_drift:!0,ipv6_drift:!0,node_public_ipv4:x.node.public_ipv4,node_public_ipv6:x.node.public_ipv6})),...u)},play:async({canvasElement:e})=>{await b(e).findByText(/Node public IP differs from provider VM/i),await _(e)}}),M=E.story({args:{detail:C},play:async({canvasElement:e})=>{await _(e)}}),N=E.story({globals:{locale:`ru`},args:{detail:{...x,latest_ip_checks:T}},beforeEach({msw:e}){e.use(c.get(`/api/v1/ip/checks`,()=>o.json({items:T})),...u)},play:async({canvasElement:e})=>{await b(e).findByTestId(`node-cloud-status-card`),await _(e)}}),P=[`DefaultBoundNode`,`HealthChecksHealthyRows`,`HealthChecksLongErrorDetail`,`ActiveRotationAndFailingProbe`,`DriftedOffVM`,`UnboundManualNode`,`RussianLocale`],D.input.parameters={...D.input.parameters,docs:{...D.input.parameters?.docs,source:{originalSource:`meta.story({
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await expect(await canvas.findByRole('button', { name: 'Change IP' })).toBeEnabled();
    await expect(canvas.getByRole('button', { name: 'Run IP Check' })).toBeEnabled();
    await canvas.findByTestId('node-cloud-status-card');
    await expect(canvas.getByTestId('bound-provider-meta-2')).toHaveTextContent('Zone ID:');
    await expect(canvas.getAllByText('[2001:db8::10]:443').length).toBeGreaterThan(0);
    await waitForButtonsSettled(canvasElement);
  },
})`,...D.input.parameters?.docs?.source}}},O.input.parameters={...O.input.parameters,docs:{...O.input.parameters?.docs,source:{originalSource:`meta.story({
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
})`,...O.input.parameters?.docs?.source}}},k.input.parameters={...k.input.parameters,docs:{...k.input.parameters?.docs,source:{originalSource:`meta.story({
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
})`,...k.input.parameters?.docs?.source}}},A.input.parameters={...A.input.parameters,docs:{...A.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    detail: detail3,
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await expect(await canvas.findByRole('button', { name: 'Verify New IP & Complete' })).toBeVisible();
    await expect(canvas.getByRole('button', { name: 'Change IP' })).toBeDisabled();
    await waitForButtonsSettled(canvasElement);
  },
})`,...A.input.parameters?.docs?.source}}},j.input.parameters={...j.input.parameters,docs:{...j.input.parameters?.docs,source:{originalSource:`meta.story({
  beforeEach({ msw }) {
    const offSrv = MOCK_CLOUD_SERVERS[1]![2]!;
    msw.use(
      http.get('/api/v1/nodes/:id/provider-info', () =>
        HttpResponse.json({
          node_id: 1,
          supported: true,
          provider_id: 1,
          provider_name: 'hetzner-de',
          provider_kind: 'hetzner',
          server_id: offSrv.id,
          server: offSrv,
          ipv4_drift: true,
          ipv6_drift: true,
          node_public_ipv4: detail1.node.public_ipv4,
          node_public_ipv6: detail1.node.public_ipv6,
        }),
      ),
      ...handlers,
    );
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await canvas.findByText(/Node public IP differs from provider VM/i);
    await waitForButtonsSettled(canvasElement);
  },
})`,...j.input.parameters?.docs?.source}}},M.input.parameters={...M.input.parameters,docs:{...M.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    detail: unboundDetail,
  },
  play: async ({ canvasElement }) => {
    await waitForButtonsSettled(canvasElement);
  },
})`,...M.input.parameters?.docs?.source}}},N.input.parameters={...N.input.parameters,docs:{...N.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: { locale: 'ru' },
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
    await canvas.findByTestId('node-cloud-status-card');
    await waitForButtonsSettled(canvasElement);
  },
})`,...N.input.parameters?.docs?.source}}}})))()}F();export{A as ActiveRotationAndFailingProbe,D as DefaultBoundNode,j as DriftedOffVM,O as HealthChecksHealthyRows,k as HealthChecksLongErrorDetail,N as RussianLocale,M as UnboundManualNode,P as __namedExportsOrder};