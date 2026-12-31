import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-C8Fx_0eq.js";import{t as a}from"./jsx-runtime-DclU3Yl9.js";import{r as o,s,t as c}from"./handlers-B17JGa8X.js";import{a as l,d as u}from"./fixtures-tQGdcdEY.js";import{a as d,c as f,d as p,i as m,l as h,n as g,o as _,r as v,s as y,u as b}from"./mirrors-CODe1gJm.js";import{t as x}from"./fixturesMirrors-BjQbNXSj.js";var S,C,w,T,E,D,O,k,A,j,M,N,P,F,I,L,R,z,B,V,H;function U(){return(U=e((()=>{n(),i(),u(),o(),s(),h(),y(),d(),p(),v(),S=a(),t(),{expect:C,fn:w,waitFor:T}=__STORYBOOK_MODULE_TEST__,E={...l[3],connection_mode:`reverse`,tunnel:{connected:!0,transport:`mtls`,remote_addr:`198.51.100.84:51234`,uptime_sec:14400}},D=[{...l[0],connection_mode:`direct`},E],O=[x[0],{...x[0],id:3,domain:`prov-fi.example.com`,url:`https://prov-fi.example.com:2096`,status:`provisioning`,last_check_at:void 0,last_latency_ms:0},x[1],{...x[1],id:4,domain:`err-fi.example.com`,url:`https://err-fi.example.com:8443`,tls_mode:`acme_alpn01`,listen_port:443,auto_dns:!1,dns_proxied:!1,cert_not_after:`2026-12-12T00:00:00Z`,status:`error`,consecutive_failures:4,acme_last_error:`ALPN-01 handshake failed on :443`,last_error:`TLS handshake EOF via reverse tunnel`},{...x[0],id:5,domain:`off-fi.example.com`,url:`https://off-fi.example.com:8443`,enabled:!1,status:`disabled`}],k=r.meta({title:`Mirrors/ManagedMirrors`,component:m,parameters:{useMsw:!0},args:{nodes:D},beforeEach({msw:e}){e.use(...c)}}),A=k.story({play:async({canvas:e})=>{await C(await e.findByTestId(`settings-mirrors-tab`)).toBeVisible(),await C((await e.findAllByText(`https://sub-fi.example.com`)).length).toBeGreaterThan(0)}}),j=k.story({render:()=>(0,S.jsx)(b,{mirrors:O,loading:!1,error:null,onRetry:w(),search:``,onSearchChange:w(),busyMirrorId:null,copiedId:null,onCopyUrl:w(),onCheck:w(),onToggleEnabled:w(),onInspect:w(),onEdit:w(),onDelete:w(),onAddMirror:w()}),play:async({canvas:e})=>{await C((await e.findAllByText(`https://err-fi.example.com:8443`)).length).toBeGreaterThan(0),await C((await e.findAllByText(`Error`)).length).toBeGreaterThan(0)}}),M=k.story({render:()=>(0,S.jsx)(b,{mirrors:[],loading:!1,error:null,onRetry:w(),search:``,onSearchChange:w(),busyMirrorId:null,copiedId:null,onCopyUrl:w(),onCheck:w(),onToggleEnabled:w(),onInspect:w(),onEdit:w(),onDelete:w(),onAddMirror:w()})}),N=k.story({render:()=>(0,S.jsx)(_,{open:!0,onOpenChange:w(),editingMirror:null,defaultNodeId:4,nodes:D,onSaved:w()}),play:async({userEvent:e})=>{let t=document.body,n=await T(()=>{let e=t.querySelector(`#mirror-subdomain`);return C(e).toBeTruthy(),e},{timeout:5e3});C(n.value.length).toBeGreaterThan(0),await e.click(await T(()=>{let e=t.querySelector(`[data-testid="mirror-regenerate-subdomain"]`);return C(e).toBeTruthy(),e},{timeout:5e3})),await T(()=>{C(t.querySelector(`[data-testid="mirror-url-preview"]`)?.textContent).toContain(`.example.com`)},{timeout:5e3})}}),P=k.story({render:()=>(0,S.jsx)(m,{nodes:D,section:`defaults`}),play:async({canvas:e})=>{await C(await e.findByTestId(`settings-mirror-defaults-tab`)).toBeVisible(),await C(await e.findByTestId(`bound-zone-row-example.com`)).toBeVisible()}}),F=k.story({render:()=>(0,S.jsx)(_,{open:!0,onOpenChange:w(),editingMirror:{...x[1],acme_last_error:`Cloudflare TXT propagation timed out`},defaultNodeId:4,nodes:D,onSaved:w()}),play:async()=>{await T(()=>{C(document.body.textContent).toContain(`Cloudflare TXT propagation timed out`)},{timeout:5e3})}}),I=k.story({render:()=>(0,S.jsx)(f,{mirror:x[1],onOpenChange:w(),loading:!1,onConfirm:async()=>{}}),play:async()=>{await T(()=>{C(document.body.querySelector(`[data-testid="mirror-delete-cleanup-dns"]`)).toBeTruthy()},{timeout:5e3})}}),L=k.story({render:()=>(0,S.jsx)(g,{node:E,onAddMirror:w(),onEditMirror:w()}),play:async({canvas:e})=>{await C(await e.findByTestId(`node-mirrors-card`)).toBeVisible()}}),R=k.story({globals:{locale:`ru`},play:async({canvas:e})=>{await C((await e.findAllByText(`Зеркала подписок`)).length).toBeGreaterThan(0)}}),z={...l[2],connection_mode:`reverse`,core_type:`xray`,exit_sni_mux:!1,behind_sni_mux:!1,tunnel:{connected:!0,transport:`mtls`,remote_addr:`203.0.113.77:51234`,uptime_sec:7200}},B={...l[1],connection_mode:`reverse`,core_type:`haproxy`,tunnel:{connected:!0,transport:`mtls`,remote_addr:`198.51.100.42:51234`,uptime_sec:7200}},V=k.story({render:()=>(0,S.jsx)(_,{open:!0,onOpenChange:w(),editingMirror:null,defaultNodeId:3,nodes:[E,B,z],onSaved:w()}),play:async({userEvent:e})=>{let t=document.body,n=await T(()=>{let e=t.querySelector(`[data-testid="mirror-advanced-toggle"]`);return C(e).toBeTruthy(),e},{timeout:5e3});await e.click(n);let r=await T(()=>{let e=t.querySelector(`#mirror-listen-port`);return C(e).toBeTruthy(),e},{timeout:5e3});await e.clear(r),await e.type(r,`443`),await T(()=>{let e=t.querySelector(`[data-testid="mirror-preflight-result"]`);C(e).toBeTruthy(),C(e?.textContent).toMatch(/occupied by Xray/i)},{timeout:5e3})}}),H=[`SettingsTabDefault`,`TableAllStatuses`,`TableEmpty`,`DrawerCreatePreflight`,`SettingsDefaultsTab`,`DrawerEditACMEWithError`,`DeleteDialogWithAutoDnsCleanup`,`NodeDetailMirrorsCard`,`SettingsTabRussian`,`DrawerStage3PreflightHints`],A.input.parameters={...A.input.parameters,docs:{...A.input.parameters?.docs,source:{originalSource:`meta.story({
  play: async ({ canvas }) => {
    await expect(await canvas.findByTestId('settings-mirrors-tab')).toBeVisible();
    await expect((await canvas.findAllByText('https://sub-fi.example.com')).length).toBeGreaterThan(0);
  },
})`,...A.input.parameters?.docs?.source}}},j.input.parameters={...j.input.parameters,docs:{...j.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () => (
    <MirrorsTable
      mirrors={ALL_STATUS_MIRRORS}
      loading={false}
      error={null}
      onRetry={fn()}
      search=""
      onSearchChange={fn()}
      busyMirrorId={null}
      copiedId={null}
      onCopyUrl={fn()}
      onCheck={fn()}
      onToggleEnabled={fn()}
      onInspect={fn()}
      onEdit={fn()}
      onDelete={fn()}
      onAddMirror={fn()}
    />
  ),
  play: async ({ canvas }) => {
    await expect((await canvas.findAllByText('https://err-fi.example.com:8443')).length).toBeGreaterThan(0);
    await expect((await canvas.findAllByText('Error')).length).toBeGreaterThan(0);
  },
})`,...j.input.parameters?.docs?.source}}},M.input.parameters={...M.input.parameters,docs:{...M.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () => (
    <MirrorsTable
      mirrors={[]}
      loading={false}
      error={null}
      onRetry={fn()}
      search=""
      onSearchChange={fn()}
      busyMirrorId={null}
      copiedId={null}
      onCopyUrl={fn()}
      onCheck={fn()}
      onToggleEnabled={fn()}
      onInspect={fn()}
      onEdit={fn()}
      onDelete={fn()}
      onAddMirror={fn()}
    />
  ),
})`,...M.input.parameters?.docs?.source}}},N.input.parameters={...N.input.parameters,docs:{...N.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () => (
    <MirrorFormDrawer
      open
      onOpenChange={fn()}
      editingMirror={null}
      defaultNodeId={4}
      nodes={STORY_NODES}
      onSaved={fn()}
    />
  ),
  play: async ({ userEvent }) => {
    const body = document.body;
    const subInput = await waitFor(
      () => {
        const el = body.querySelector<HTMLInputElement>('#mirror-subdomain');
        expect(el).toBeTruthy();
        return el!;
      },
      { timeout: 5_000 },
    );
    expect(subInput.value.length).toBeGreaterThan(0);
    await userEvent.click(
      await waitFor(
        () => {
          const el = body.querySelector<HTMLButtonElement>('[data-testid="mirror-regenerate-subdomain"]');
          expect(el).toBeTruthy();
          return el!;
        },
        { timeout: 5_000 },
      ),
    );
    await waitFor(
      () => {
        expect(body.querySelector('[data-testid="mirror-url-preview"]')?.textContent).toContain(
          '.example.com',
        );
      },
      { timeout: 5_000 },
    );
  },
})`,...N.input.parameters?.docs?.source}}},P.input.parameters={...P.input.parameters,docs:{...P.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () => <MirrorsSettingsTab nodes={STORY_NODES} section="defaults" />,
  play: async ({ canvas }) => {
    await expect(await canvas.findByTestId('settings-mirror-defaults-tab')).toBeVisible();
    await expect(await canvas.findByTestId('bound-zone-row-example.com')).toBeVisible();
  },
})`,...P.input.parameters?.docs?.source}}},F.input.parameters={...F.input.parameters,docs:{...F.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () => (
    <MirrorFormDrawer
      open
      onOpenChange={fn()}
      editingMirror={{
        ...MOCK_MIRRORS[1]!,
        acme_last_error: 'Cloudflare TXT propagation timed out',
      }}
      defaultNodeId={4}
      nodes={STORY_NODES}
      onSaved={fn()}
    />
  ),
  play: async () => {
    await waitFor(
      () => {
        expect(document.body.textContent).toContain('Cloudflare TXT propagation timed out');
      },
      { timeout: 5_000 },
    );
  },
})`,...F.input.parameters?.docs?.source}}},I.input.parameters={...I.input.parameters,docs:{...I.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () => (
    <MirrorDeleteDialog
      mirror={MOCK_MIRRORS[1]!}
      onOpenChange={fn()}
      loading={false}
      onConfirm={async () => {}}
    />
  ),
  play: async () => {
    await waitFor(
      () => {
        expect(document.body.querySelector('[data-testid="mirror-delete-cleanup-dns"]')).toBeTruthy();
      },
      { timeout: 5_000 },
    );
  },
})`,...I.input.parameters?.docs?.source}}},L.input.parameters={...L.input.parameters,docs:{...L.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () => <NodeMirrorsCard node={REVERSE_NODE} onAddMirror={fn()} onEditMirror={fn()} />,
  play: async ({ canvas }) => {
    await expect(await canvas.findByTestId('node-mirrors-card')).toBeVisible();
  },
})`,...L.input.parameters?.docs?.source}}},R.input.parameters={...R.input.parameters,docs:{...R.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: {
    locale: 'ru',
  },
  play: async ({ canvas }) => {
    await expect((await canvas.findAllByText('Зеркала подписок')).length).toBeGreaterThan(0);
  },
})`,...R.input.parameters?.docs?.source}}},V.input.parameters={...V.input.parameters,docs:{...V.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () => (
    <MirrorFormDrawer
      open
      onOpenChange={fn()}
      editingMirror={null}
      defaultNodeId={3}
      nodes={[REVERSE_NODE, HAPROXY_REVERSE_NODE, XRAY_NO_MUX_REVERSE_NODE]}
      onSaved={fn()}
    />
  ),
  play: async ({ userEvent }) => {
    const body = document.body;
    const toggle = await waitFor(
      () => {
        const el = body.querySelector<HTMLButtonElement>('[data-testid="mirror-advanced-toggle"]');
        expect(el).toBeTruthy();
        return el!;
      },
      { timeout: 5_000 },
    );
    await userEvent.click(toggle);
    const portInput = await waitFor(
      () => {
        const el = body.querySelector<HTMLInputElement>('#mirror-listen-port');
        expect(el).toBeTruthy();
        return el!;
      },
      { timeout: 5_000 },
    );
    await userEvent.clear(portInput);
    await userEvent.type(portInput, '443');
    await waitFor(
      () => {
        const panel = body.querySelector('[data-testid="mirror-preflight-result"]');
        expect(panel).toBeTruthy();
        expect(panel?.textContent).toMatch(/occupied by Xray/i);
      },
      { timeout: 5_000 },
    );
  },
})`,...V.input.parameters?.docs?.source}}}})))()}U();export{I as DeleteDialogWithAutoDnsCleanup,N as DrawerCreatePreflight,F as DrawerEditACMEWithError,V as DrawerStage3PreflightHints,L as NodeDetailMirrorsCard,P as SettingsDefaultsTab,A as SettingsTabDefault,R as SettingsTabRussian,j as TableAllStatuses,M as TableEmpty,H as __namedExportsOrder};