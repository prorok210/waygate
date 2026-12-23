import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-DFvVe1Lq.js";import{n as a,t as o}from"./http-response-BkOidJ8Q.js";import{n as s,t as c}from"./http-T9733LiY.js";import{n as l,t as u}from"./delay-By76GLbV.js";import{r as d,t as f}from"./handlers-CCd7Pqum.js";import{c as p,r as m}from"./fixtures-BzAWiTYN.js";import{a as h,n as g}from"./fixturesEntities-BWABlNUK.js";import{n as _,r as v}from"./gateways-Dy3-SgBo.js";var y,b,x,S,C,w,T,E,D,O,k,A,j,M,N,P,F,I,L,R;function z(){return(z=e((()=>{n(),a(),l(),s(),h(),p(),d(),i(),v(),t(),{expect:y,fn:b,screen:x,within:S}=__STORYBOOK_MODULE_TEST__,C=`vless://11111111-2222-4333-8444-555555555555@198.51.100.40:443?type=xhttp&security=tls&sni=up.example.com&fp=firefox#eu-xhttp-01`,w=r.meta({title:`Gateways/GatewayFormDrawer`,component:_,parameters:{useMsw:!0},args:{open:!0,onOpenChange:b(),editingGateway:null,enabledNodes:m.filter(e=>e.enabled),nodesReady:!0,probeNodeLabel:`core-de-02`},beforeEach({msw:e}){e.use(...f)}}),T=w.story({play:async()=>{let e=await x.findByRole(`dialog`);await y(S(e).getByRole(`radio`,{name:`From URI`})).toHaveAttribute(`aria-checked`,`true`),await y(S(e).getByLabelText(/Raw Proxy URI or WireGuard INI/i)).toBeVisible()}}),E=w.story({play:async({userEvent:e})=>{let t=await x.findByRole(`dialog`);await e.type(S(t).getByLabelText(/Raw Proxy URI or WireGuard INI/i),C),await e.click(S(t).getByRole(`button`,{name:`Probe`}));let n=await x.findByTestId(`gateway-probe-result`);await y(n).toHaveTextContent(`Probe Succeeded`),await y(n).toHaveTextContent(`24 ms`),await y(n).toHaveTextContent(`198.51.100.40`)}}),D=null,O=w.story({beforeEach({msw:e}){let t=null,n=new Promise(e=>{t=e});return D=()=>t?.(),e.use(c.post(`/api/v1/gateways/probe`,async()=>(await Promise.race([n,u(4e3)]),o.json({ok:!0,rtt_ms:21,egress_ip:`198.51.100.40`,probed_at:`2026-12-02T15:00:00Z`})))),()=>{t?.(),D=null}},play:async({userEvent:e})=>{let t=await x.findByRole(`dialog`);await e.type(S(t).getByLabelText(/Raw Proxy URI or WireGuard INI/i),C),await e.click(S(t).getByRole(`button`,{name:`Probe`}));try{await y(await S(t).findByRole(`button`,{name:/Probing/i})).toBeDisabled()}finally{D?.()}await y(await x.findByTestId(`gateway-probe-result`)).toHaveTextContent(`21 ms`)}}),k=w.story({play:async({userEvent:e})=>{let t=await x.findByRole(`dialog`);await e.type(S(t).getByLabelText(/Raw Proxy URI or WireGuard INI/i),`socks5://fail.example.com:1080#failing-gw`),await e.click(S(t).getByRole(`button`,{name:`Probe`}));let n=await x.findByTestId(`gateway-probe-error`);await y(n).toHaveTextContent(`Probe Failed`),await y(n).toHaveTextContent(/tls handshake timeout/i)}}),A=w.story({play:async({userEvent:e})=>{let t=await x.findByRole(`dialog`);await e.type(S(t).getByLabelText(/Raw Proxy URI or WireGuard INI/i),`socks5://127.0.0.1:1080#loopback`),await e.click(S(t).getByRole(`button`,{name:`Probe`}));let n=await x.findByTestId(`gateway-probe-error`);await y(n).toHaveTextContent(/forbidden/i)}}),j=w.story({beforeEach({msw:e}){e.use(c.post(`/api/v1/gateways`,()=>o.json({error:`gateway name already exists`,code:`conflict`},{status:409})))},play:async({userEvent:e})=>{let t=await x.findByRole(`dialog`);await e.type(S(t).getByLabelText(/Display Name/i),`dup-gateway`),await e.type(S(t).getByLabelText(/Raw Proxy URI or WireGuard INI/i),C),await e.click(S(t).getByRole(`button`,{name:`Create Gateway`})),await y(await S(t).findByText(/gateway name already exists/i)).toBeVisible()}}),M=w.story({play:async({userEvent:e})=>{let t=await x.findByRole(`dialog`);await e.type(S(t).getByLabelText(/Raw Proxy URI or WireGuard INI/i),C),await e.click(S(t).getByRole(`radio`,{name:`Manual Config`})),await y(S(t).getByRole(`radio`,{name:`Manual Config`})).toHaveAttribute(`aria-checked`,`true`),await y(S(t).getByLabelText(/Host \/ IP/i)).toHaveValue(`198.51.100.40`)}}),N=w.story({args:{editingGateway:g[0]},play:async({userEvent:e})=>{let t=await x.findByRole(`dialog`);await y(S(t).getByText(`203.0.113.55:443`)).toBeVisible(),await e.click(S(t).getByRole(`button`,{name:`Probe`}));let n=await x.findByTestId(`gateway-probe-result`);await y(n).toHaveTextContent(`Probe Succeeded`)}}),P=w.story({args:{editingGateway:{...g[0],id:99,name:`gw-v6-edge-01`,summary:{...g[0].summary,host:`2001:db8::55`,port:443}}},play:async()=>{let e=await x.findByRole(`dialog`);await y(S(e).getByText(`[2001:db8::55]:443`)).toBeVisible()}}),F=w.story({parameters:{viewport:{options:{mobile390:{name:`Mobile 390×844`,styles:{width:`390px`,height:`844px`},type:`mobile`}}}},globals:{viewport:{value:`mobile390`,isRotated:!1}}}),I=w.story({args:{editingGateway:{...g[0],name:`very-long-external-upstream-gateway-identifier-eu-central-frankfurt-primary-01`,summary:{...g[0].summary,sni:`very-long-upstream-origin-subdomain.eu-central.example.com`}}},play:async({userEvent:e})=>{let t=await x.findByRole(`dialog`);await e.type(S(t).getByLabelText(/Replacement Raw Proxy URI or WireGuard INI/i),`vless://11111111-2222-4333-8444-555555555555@198.51.100.40:443?type=xhttp&security=reality&sni=very-long-upstream-origin-subdomain.eu-central.example.com&fp=chrome&pbk=AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA&sid=0123456789abcdef&path=%2Fvery%2Flong%2Fxhttp%2Fendpoint#very-long-external-upstream-gateway-identifier`)}}),L=w.story({globals:{locale:`ru`},play:async({userEvent:e})=>{let t=await x.findByRole(`dialog`);await e.type(S(t).getByLabelText(/Прокси URI или WireGuard INI/i),C),await e.click(S(t).getByRole(`button`,{name:`Проверить`}));let n=await x.findByTestId(`gateway-probe-result`);await y(n).toHaveTextContent(`24 мс`)}}),R=[`CreateDefaultUriMode`,`CreateProbeSucceeded`,`CreateProbingLoading`,`CreateProbeFailed`,`CreateProbeValidationError`,`CreateSaveApiError`,`CreateManualConfigMode`,`EditGatewayWithProbe`,`EditIPv6Gateway`,`MobileViewport`,`LongNameAndUriOverflow`,`RussianLocale`],T.input.parameters={...T.input.parameters,docs:{...T.input.parameters?.docs,source:{originalSource:`meta.story({
  play: async () => {
    const dialog = await screen.findByRole('dialog');
    await expect(within(dialog).getByRole('radio', { name: 'From URI' })).toHaveAttribute(
      'aria-checked',
      'true',
    );
    await expect(within(dialog).getByLabelText(/Raw Proxy URI or WireGuard INI/i)).toBeVisible();
  },
})`,...T.input.parameters?.docs?.source}}},E.input.parameters={...E.input.parameters,docs:{...E.input.parameters?.docs,source:{originalSource:`meta.story({
  play: async ({ userEvent }) => {
    const dialog = await screen.findByRole('dialog');
    await userEvent.type(within(dialog).getByLabelText(/Raw Proxy URI or WireGuard INI/i), SAMPLE_VLESS_URI);
    await userEvent.click(within(dialog).getByRole('button', { name: 'Probe' }));
    const result = await screen.findByTestId('gateway-probe-result');
    await expect(result).toHaveTextContent('Probe Succeeded');
    await expect(result).toHaveTextContent('24 ms');
    await expect(result).toHaveTextContent('198.51.100.40');
  },
})`,...E.input.parameters?.docs?.source}}},O.input.parameters={...O.input.parameters,docs:{...O.input.parameters?.docs,source:{originalSource:`meta.story({
  beforeEach({ msw }) {
    let gateResolve: (() => void) | null = null;
    const gate = new Promise<void>((resolve) => {
      gateResolve = resolve;
    });
    releaseProbingLoading = () => gateResolve?.();

    msw.use(
      http.post('/api/v1/gateways/probe', async () => {
        await Promise.race([gate, delay(4000)]);
        return HttpResponse.json({
          ok: true,
          rtt_ms: 21,
          egress_ip: '198.51.100.40',
          probed_at: '2026-12-02T15:00:00Z',
        });
      }),
    );

    return () => {
      gateResolve?.();
      releaseProbingLoading = null;
    };
  },
  play: async ({ userEvent }) => {
    const dialog = await screen.findByRole('dialog');
    await userEvent.type(within(dialog).getByLabelText(/Raw Proxy URI or WireGuard INI/i), SAMPLE_VLESS_URI);
    await userEvent.click(within(dialog).getByRole('button', { name: 'Probe' }));
    try {
      await expect(await within(dialog).findByRole('button', { name: /Probing/i })).toBeDisabled();
    } finally {
      releaseProbingLoading?.();
    }
    await expect(await screen.findByTestId('gateway-probe-result')).toHaveTextContent('21 ms');
  },
})`,...O.input.parameters?.docs?.source}}},k.input.parameters={...k.input.parameters,docs:{...k.input.parameters?.docs,source:{originalSource:`meta.story({
  play: async ({ userEvent }) => {
    const dialog = await screen.findByRole('dialog');
    await userEvent.type(
      within(dialog).getByLabelText(/Raw Proxy URI or WireGuard INI/i),
      'socks5://fail.example.com:1080#failing-gw',
    );
    await userEvent.click(within(dialog).getByRole('button', { name: 'Probe' }));
    const errBox = await screen.findByTestId('gateway-probe-error');
    await expect(errBox).toHaveTextContent('Probe Failed');
    await expect(errBox).toHaveTextContent(/tls handshake timeout/i);
  },
})`,...k.input.parameters?.docs?.source}}},A.input.parameters={...A.input.parameters,docs:{...A.input.parameters?.docs,source:{originalSource:`meta.story({
  play: async ({ userEvent }) => {
    const dialog = await screen.findByRole('dialog');
    await userEvent.type(
      within(dialog).getByLabelText(/Raw Proxy URI or WireGuard INI/i),
      'socks5://127.0.0.1:1080#loopback',
    );
    await userEvent.click(within(dialog).getByRole('button', { name: 'Probe' }));
    const errBox = await screen.findByTestId('gateway-probe-error');
    await expect(errBox).toHaveTextContent(/forbidden/i);
  },
})`,...A.input.parameters?.docs?.source}}},j.input.parameters={...j.input.parameters,docs:{...j.input.parameters?.docs,source:{originalSource:`meta.story({
  beforeEach({ msw }) {
    msw.use(
      http.post('/api/v1/gateways', () =>
        HttpResponse.json({ error: 'gateway name already exists', code: 'conflict' }, { status: 409 }),
      ),
    );
  },
  play: async ({ userEvent }) => {
    const dialog = await screen.findByRole('dialog');
    await userEvent.type(within(dialog).getByLabelText(/Display Name/i), 'dup-gateway');
    await userEvent.type(within(dialog).getByLabelText(/Raw Proxy URI or WireGuard INI/i), SAMPLE_VLESS_URI);
    await userEvent.click(within(dialog).getByRole('button', { name: 'Create Gateway' }));
    await expect(await within(dialog).findByText(/gateway name already exists/i)).toBeVisible();
  },
})`,...j.input.parameters?.docs?.source}}},M.input.parameters={...M.input.parameters,docs:{...M.input.parameters?.docs,source:{originalSource:`meta.story({
  play: async ({ userEvent }) => {
    const dialog = await screen.findByRole('dialog');
    await userEvent.type(within(dialog).getByLabelText(/Raw Proxy URI or WireGuard INI/i), SAMPLE_VLESS_URI);
    await userEvent.click(within(dialog).getByRole('radio', { name: 'Manual Config' }));
    await expect(within(dialog).getByRole('radio', { name: 'Manual Config' })).toHaveAttribute(
      'aria-checked',
      'true',
    );
    await expect(within(dialog).getByLabelText(/Host \\/ IP/i)).toHaveValue('198.51.100.40');
  },
})`,...M.input.parameters?.docs?.source}}},N.input.parameters={...N.input.parameters,docs:{...N.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    editingGateway: MOCK_GATEWAYS[0]!,
  },
  play: async ({ userEvent }) => {
    const dialog = await screen.findByRole('dialog');
    await expect(within(dialog).getByText('203.0.113.55:443')).toBeVisible();
    await userEvent.click(within(dialog).getByRole('button', { name: 'Probe' }));
    const result = await screen.findByTestId('gateway-probe-result');
    await expect(result).toHaveTextContent('Probe Succeeded');
  },
})`,...N.input.parameters?.docs?.source}}},P.input.parameters={...P.input.parameters,docs:{...P.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    editingGateway: {
      ...MOCK_GATEWAYS[0]!,
      id: 99,
      name: 'gw-v6-edge-01',
      summary: {
        ...MOCK_GATEWAYS[0]!.summary,
        host: '2001:db8::55',
        port: 443,
      },
    },
  },
  play: async () => {
    const dialog = await screen.findByRole('dialog');
    await expect(within(dialog).getByText('[2001:db8::55]:443')).toBeVisible();
  },
})`,...P.input.parameters?.docs?.source}}},F.input.parameters={...F.input.parameters,docs:{...F.input.parameters?.docs,source:{originalSource:`meta.story({
  parameters: {
    viewport: {
      options: {
        mobile390: {
          name: 'Mobile 390×844',
          styles: { width: '390px', height: '844px' },
          type: 'mobile',
        },
      },
    },
  },
  globals: {
    viewport: { value: 'mobile390', isRotated: false },
  },
})`,...F.input.parameters?.docs?.source}}},I.input.parameters={...I.input.parameters,docs:{...I.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    editingGateway: {
      ...MOCK_GATEWAYS[0]!,
      name: 'very-long-external-upstream-gateway-identifier-eu-central-frankfurt-primary-01',
      summary: {
        ...MOCK_GATEWAYS[0]!.summary,
        sni: 'very-long-upstream-origin-subdomain.eu-central.example.com',
      },
    },
  },
  play: async ({ userEvent }) => {
    const dialog = await screen.findByRole('dialog');
    await userEvent.type(
      within(dialog).getByLabelText(/Replacement Raw Proxy URI or WireGuard INI/i),
      'vless://11111111-2222-4333-8444-555555555555@198.51.100.40:443?type=xhttp&security=reality&sni=very-long-upstream-origin-subdomain.eu-central.example.com&fp=chrome&pbk=AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA&sid=0123456789abcdef&path=%2Fvery%2Flong%2Fxhttp%2Fendpoint#very-long-external-upstream-gateway-identifier',
    );
  },
})`,...I.input.parameters?.docs?.source}}},L.input.parameters={...L.input.parameters,docs:{...L.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: {
    locale: 'ru',
  },
  play: async ({ userEvent }) => {
    const dialog = await screen.findByRole('dialog');
    await userEvent.type(within(dialog).getByLabelText(/Прокси URI или WireGuard INI/i), SAMPLE_VLESS_URI);
    await userEvent.click(within(dialog).getByRole('button', { name: 'Проверить' }));
    const result = await screen.findByTestId('gateway-probe-result');
    await expect(result).toHaveTextContent('24 мс');
  },
})`,...L.input.parameters?.docs?.source}}}})))()}z();export{T as CreateDefaultUriMode,M as CreateManualConfigMode,k as CreateProbeFailed,E as CreateProbeSucceeded,A as CreateProbeValidationError,O as CreateProbingLoading,j as CreateSaveApiError,N as EditGatewayWithProbe,P as EditIPv6Gateway,I as LongNameAndUriOverflow,F as MobileViewport,L as RussianLocale,R as __namedExportsOrder};