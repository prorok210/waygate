import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{D as t,E as n}from"./emotion-EJbHKSKA.js";import{At as r,Dt as i,Ft as a,G as o,Ht as s,K as c,Mt as l,Vt as u,a as d,i as f,n as p,t as m}from"./preview-D2wwZ2FX.js";import{K as h,i as g,r as _}from"./is-common-asset-request-Bln-NyXz.js";import{n as v}from"./is-object-CrD0jvc0.js";function y(e){return v(e)&&typeof Reflect.get(e,`ref`)==`function`&&typeof Reflect.get(e,`unref`)==`function`}function b(){return(b=e((()=>{})))()}function x(){return h()?T:Math.floor(Math.random()*300+w)}async function S(e){let t;if(typeof e==`string`)switch(e){case`infinite`:t=C;break;case`real`:t=x();break;default:throw Error(`Failed to delay a response: unknown delay mode "${e}". Please make sure you provide one of the supported modes ("real", "infinite") or a number.`)}else if(e===void 0)t=x();else{if(e>C)throw Error(`Failed to delay a response: provided delay duration (${e}) exceeds the maximum allowed duration for "setTimeout" (${C}). This will cause the response to be returned immediately. Please use a number within the allowed range to delay the response by exact duration, or consider the "infinite" delay mode to delay the response indefinitely.`);t=e}return new Promise(e=>{let n=setTimeout(e,t);t===C&&h()&&y(n)&&n.unref()})}var C,w,T;function E(){return(E=e((()=>{b(),C=0x7fffffff,w=100,T=5})))()}var D,O,k,A,j,M,N,P,F,I,L,R,z,B,V,H,U,W,G;function K(){return(K=e((()=>{n(),g(),E(),s(),a(),r(),d(),m(),c(),t(),{expect:D,fn:O,screen:k,within:A}=__STORYBOOK_MODULE_TEST__,j=`vless://11111111-2222-4333-8444-555555555555@198.51.100.40:443?type=xhttp&security=tls&sni=up.example.com&fp=firefox#eu-xhttp-01`,M=p.meta({title:`Gateways/GatewayFormDrawer`,component:o,args:{open:!0,onOpenChange:O(),editingGateway:null,enabledNodes:i.filter(e=>e.enabled),nodesReady:!0,probeNodeLabel:`core-de-02`},beforeEach({msw:e}){e.use(...f)}}),N=M.story({play:async()=>{let e=await k.findByRole(`dialog`);await D(A(e).getByRole(`radio`,{name:`From URI`})).toHaveAttribute(`aria-checked`,`true`),await D(A(e).getByLabelText(/Raw Proxy URI or WireGuard INI/i)).toBeVisible()}}),P=M.story({play:async({userEvent:e})=>{let t=await k.findByRole(`dialog`);await e.type(A(t).getByLabelText(/Raw Proxy URI or WireGuard INI/i),j),await e.click(A(t).getByRole(`button`,{name:`Probe`}));let n=await k.findByTestId(`gateway-probe-result`);await D(n).toHaveTextContent(`Probe Succeeded`),await D(n).toHaveTextContent(`24 ms`),await D(n).toHaveTextContent(`198.51.100.40`)}}),F=null,I=M.story({beforeEach({msw:e}){let t=null,n=new Promise(e=>{t=e});return F=()=>t?.(),e.use(u.post(`/api/v1/gateways/probe`,async()=>(await Promise.race([n,S(4e3)]),_.json({ok:!0,rtt_ms:21,egress_ip:`198.51.100.40`,probed_at:`2026-12-02T15:00:00Z`})))),()=>{t?.(),F=null}},play:async({userEvent:e})=>{let t=await k.findByRole(`dialog`);await e.type(A(t).getByLabelText(/Raw Proxy URI or WireGuard INI/i),j),await e.click(A(t).getByRole(`button`,{name:`Probe`}));try{await D(await A(t).findByRole(`button`,{name:/Probing/i})).toBeDisabled()}finally{F?.()}await D(await k.findByTestId(`gateway-probe-result`)).toHaveTextContent(`21 ms`)}}),L=M.story({play:async({userEvent:e})=>{let t=await k.findByRole(`dialog`);await e.type(A(t).getByLabelText(/Raw Proxy URI or WireGuard INI/i),`socks5://fail.example.com:1080#failing-gw`),await e.click(A(t).getByRole(`button`,{name:`Probe`}));let n=await k.findByTestId(`gateway-probe-error`);await D(n).toHaveTextContent(`Probe Failed`),await D(n).toHaveTextContent(/tls handshake timeout/i)}}),R=M.story({play:async({userEvent:e})=>{let t=await k.findByRole(`dialog`);await e.type(A(t).getByLabelText(/Raw Proxy URI or WireGuard INI/i),`socks5://127.0.0.1:1080#loopback`),await e.click(A(t).getByRole(`button`,{name:`Probe`}));let n=await k.findByTestId(`gateway-probe-error`);await D(n).toHaveTextContent(/forbidden/i)}}),z=M.story({beforeEach({msw:e}){e.use(u.post(`/api/v1/gateways`,()=>_.json({error:`gateway name already exists`,code:`conflict`},{status:409})))},play:async({userEvent:e})=>{let t=await k.findByRole(`dialog`);await e.type(A(t).getByLabelText(/Display Name/i),`dup-gateway`),await e.type(A(t).getByLabelText(/Raw Proxy URI or WireGuard INI/i),j),await e.click(A(t).getByRole(`button`,{name:`Create Gateway`})),await D(await A(t).findByText(/gateway name already exists/i)).toBeVisible()}}),B=M.story({play:async({userEvent:e})=>{let t=await k.findByRole(`dialog`);await e.type(A(t).getByLabelText(/Raw Proxy URI or WireGuard INI/i),j),await e.click(A(t).getByRole(`radio`,{name:`Manual Config`})),await D(A(t).getByRole(`radio`,{name:`Manual Config`})).toHaveAttribute(`aria-checked`,`true`),await D(A(t).getByLabelText(/Host \/ IP/i)).toHaveValue(`198.51.100.40`)}}),V=M.story({args:{editingGateway:l[0]},play:async({userEvent:e})=>{let t=await k.findByRole(`dialog`);await D(A(t).getByText(`203.0.113.55:443`)).toBeVisible(),await e.click(A(t).getByRole(`button`,{name:`Probe`}));let n=await k.findByTestId(`gateway-probe-result`);await D(n).toHaveTextContent(`Probe Succeeded`)}}),H=M.story({parameters:{viewport:{options:{mobile390:{name:`Mobile 390×844`,styles:{width:`390px`,height:`844px`},type:`mobile`}}}},globals:{viewport:{value:`mobile390`,isRotated:!1}}}),U=M.story({args:{editingGateway:{...l[0],name:`very-long-external-upstream-gateway-identifier-eu-central-frankfurt-primary-01`,summary:{...l[0].summary,sni:`very-long-upstream-origin-subdomain.eu-central.example.com`}}},play:async({userEvent:e})=>{let t=await k.findByRole(`dialog`);await e.type(A(t).getByLabelText(/Replacement Raw Proxy URI or WireGuard INI/i),`vless://11111111-2222-4333-8444-555555555555@198.51.100.40:443?type=xhttp&security=reality&sni=very-long-upstream-origin-subdomain.eu-central.example.com&fp=chrome&pbk=AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA&sid=0123456789abcdef&path=%2Fvery%2Flong%2Fxhttp%2Fendpoint#very-long-external-upstream-gateway-identifier`)}}),W=M.story({globals:{locale:`ru`},play:async({userEvent:e})=>{let t=await k.findByRole(`dialog`);await e.type(A(t).getByLabelText(/Прокси URI или WireGuard INI/i),j),await e.click(A(t).getByRole(`button`,{name:`Проверить`}));let n=await k.findByTestId(`gateway-probe-result`);await D(n).toHaveTextContent(`24 мс`)}}),G=[`CreateDefaultUriMode`,`CreateProbeSucceeded`,`CreateProbingLoading`,`CreateProbeFailed`,`CreateProbeValidationError`,`CreateSaveApiError`,`CreateManualConfigMode`,`EditGatewayWithProbe`,`MobileViewport`,`LongNameAndUriOverflow`,`RussianLocale`],N.input.parameters={...N.input.parameters,docs:{...N.input.parameters?.docs,source:{originalSource:`meta.story({
  play: async () => {
    const dialog = await screen.findByRole('dialog');
    await expect(within(dialog).getByRole('radio', { name: 'From URI' })).toHaveAttribute(
      'aria-checked',
      'true',
    );
    await expect(within(dialog).getByLabelText(/Raw Proxy URI or WireGuard INI/i)).toBeVisible();
  },
})`,...N.input.parameters?.docs?.source}}},P.input.parameters={...P.input.parameters,docs:{...P.input.parameters?.docs,source:{originalSource:`meta.story({
  play: async ({ userEvent }) => {
    const dialog = await screen.findByRole('dialog');
    await userEvent.type(within(dialog).getByLabelText(/Raw Proxy URI or WireGuard INI/i), SAMPLE_VLESS_URI);
    await userEvent.click(within(dialog).getByRole('button', { name: 'Probe' }));
    const result = await screen.findByTestId('gateway-probe-result');
    await expect(result).toHaveTextContent('Probe Succeeded');
    await expect(result).toHaveTextContent('24 ms');
    await expect(result).toHaveTextContent('198.51.100.40');
  },
})`,...P.input.parameters?.docs?.source}}},I.input.parameters={...I.input.parameters,docs:{...I.input.parameters?.docs,source:{originalSource:`meta.story({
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
})`,...I.input.parameters?.docs?.source}}},L.input.parameters={...L.input.parameters,docs:{...L.input.parameters?.docs,source:{originalSource:`meta.story({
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
})`,...L.input.parameters?.docs?.source}}},R.input.parameters={...R.input.parameters,docs:{...R.input.parameters?.docs,source:{originalSource:`meta.story({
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
})`,...R.input.parameters?.docs?.source}}},z.input.parameters={...z.input.parameters,docs:{...z.input.parameters?.docs,source:{originalSource:`meta.story({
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
})`,...z.input.parameters?.docs?.source}}},B.input.parameters={...B.input.parameters,docs:{...B.input.parameters?.docs,source:{originalSource:`meta.story({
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
})`,...B.input.parameters?.docs?.source}}},V.input.parameters={...V.input.parameters,docs:{...V.input.parameters?.docs,source:{originalSource:`meta.story({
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
})`,...V.input.parameters?.docs?.source}}},H.input.parameters={...H.input.parameters,docs:{...H.input.parameters?.docs,source:{originalSource:`meta.story({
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
})`,...H.input.parameters?.docs?.source}}},U.input.parameters={...U.input.parameters,docs:{...U.input.parameters?.docs,source:{originalSource:`meta.story({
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
})`,...U.input.parameters?.docs?.source}}},W.input.parameters={...W.input.parameters,docs:{...W.input.parameters?.docs,source:{originalSource:`meta.story({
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
})`,...W.input.parameters?.docs?.source}}}})))()}K();export{N as CreateDefaultUriMode,B as CreateManualConfigMode,L as CreateProbeFailed,P as CreateProbeSucceeded,R as CreateProbeValidationError,I as CreateProbingLoading,z as CreateSaveApiError,V as EditGatewayWithProbe,U as LongNameAndUriOverflow,H as MobileViewport,W as RussianLocale,G as __namedExportsOrder};