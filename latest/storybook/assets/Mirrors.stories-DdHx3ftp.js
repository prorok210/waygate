import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{D as t,E as n}from"./emotion-EJbHKSKA.js";import{I as r,L as i,Ot as a,R as o,Tt as s,a as c,c as l,d as u,f as d,i as f,l as p,m,n as h,p as g,s as _,t as v,u as y,z as b}from"./preview-D5jUAFjg.js";import{t as x}from"./jsx-runtime-DclU3Yl9.js";var S,C,w,T,E,D,O,k,A,j,M,N,P,F,I,L,R,z,B,V;function H(){return(H=e((()=>{n(),v(),a(),c(),l(),i(),m(),d(),b(),y(),S=x(),t(),{expect:C,fn:w,waitFor:T}=__STORYBOOK_MODULE_TEST__,E={...s[3],connection_mode:`reverse`,tunnel:{connected:!0,transport:`mtls`,remote_addr:`198.51.100.84:51234`,uptime_sec:14400}},D=[{...s[0],connection_mode:`direct`},E],O=[_[0],{..._[0],id:3,domain:`prov-fi.example.com`,url:`https://prov-fi.example.com:2096`,status:`provisioning`,last_check_at:void 0,last_latency_ms:0},_[1],{..._[1],id:4,domain:`err-fi.example.com`,url:`https://err-fi.example.com:8443`,tls_mode:`acme_alpn01`,listen_port:443,auto_dns:!1,dns_proxied:!1,cert_not_after:`2026-12-12T00:00:00Z`,status:`error`,consecutive_failures:4,acme_last_error:`ALPN-01 handshake failed on :443`,last_error:`TLS handshake EOF via reverse tunnel`},{..._[0],id:5,domain:`off-fi.example.com`,url:`https://off-fi.example.com:8443`,enabled:!1,status:`disabled`}],k=h.meta({title:`Mirrors/ManagedMirrors`,component:u,args:{nodes:D},beforeEach({msw:e}){e.use(...f)}}),A=k.story({play:async({canvas:e})=>{await C(await e.findByTestId(`settings-mirrors-tab`)).toBeVisible(),await C((await e.findAllByText(`https://sub-fi.example.com:2096`)).length).toBeGreaterThan(0)}}),j=k.story({render:()=>(0,S.jsx)(o,{mirrors:O,loading:!1,error:null,onRetry:w(),search:``,onSearchChange:w(),busyMirrorId:null,copiedId:null,onCopyUrl:w(),onCheck:w(),onRenew:w(),onToggleEnabled:w(),onEdit:w(),onDelete:w(),onAddMirror:w()}),play:async({canvas:e})=>{await C((await e.findAllByText(`https://err-fi.example.com:8443`)).length).toBeGreaterThan(0),await C((await e.findAllByText(/TLS handshake EOF/i)).length).toBeGreaterThan(0),await C((await e.findAllByText(/Renew TLS/i)).length).toBeGreaterThan(0)}}),M=k.story({render:()=>(0,S.jsx)(o,{mirrors:[],loading:!1,error:null,onRetry:w(),search:``,onSearchChange:w(),busyMirrorId:null,copiedId:null,onCopyUrl:w(),onCheck:w(),onRenew:w(),onToggleEnabled:w(),onEdit:w(),onDelete:w(),onAddMirror:w()})}),N=k.story({render:()=>(0,S.jsx)(g,{open:!0,onOpenChange:w(),editingMirror:null,defaultNodeId:4,nodes:D,onSaved:w()}),play:async({userEvent:e})=>{let t=document.body,n=await T(()=>{let e=t.querySelector(`#mirror-domain`);return C(e).toBeTruthy(),e});await e.type(n,`new-fi.example.com`);let r=await T(()=>{let e=t.querySelector(`[data-testid="mirror-preflight-button"]`);return C(e).toBeTruthy(),e});await e.click(r),await T(()=>{C(t.querySelector(`[data-testid="mirror-preflight-result"]`)).toBeTruthy()})}}),P=k.story({render:()=>(0,S.jsx)(g,{open:!0,onOpenChange:w(),editingMirror:{..._[1],acme_last_error:`Cloudflare TXT propagation timed out`},defaultNodeId:4,nodes:D,onSaved:w()}),play:async()=>{await T(()=>{C(document.body.textContent).toContain(`Cloudflare TXT propagation timed out`)})}}),F=k.story({render:()=>(0,S.jsx)(r,{mirror:_[1],onOpenChange:w(),loading:!1,onConfirm:async()=>{}}),play:async()=>{await T(()=>{C(document.body.querySelector(`[data-testid="mirror-delete-cleanup-dns"]`)).toBeTruthy()})}}),I=k.story({render:()=>(0,S.jsx)(p,{node:E,onAddMirror:w(),onEditMirror:w()}),play:async({canvas:e})=>{await C(await e.findByTestId(`node-mirrors-card`)).toBeVisible()}}),L=k.story({globals:{locale:`ru`},play:async({canvas:e})=>{await C((await e.findAllByText(`Управляемые зеркала подписок`)).length).toBeGreaterThan(0)}}),R={...s[2],connection_mode:`reverse`,core_type:`xray`,exit_sni_mux:!1,behind_sni_mux:!1,tunnel:{connected:!0,transport:`mtls`,remote_addr:`203.0.113.77:51234`,uptime_sec:7200}},z={...s[1],connection_mode:`reverse`,core_type:`haproxy`,tunnel:{connected:!0,transport:`mtls`,remote_addr:`198.51.100.42:51234`,uptime_sec:7200}},B=k.story({render:()=>(0,S.jsx)(g,{open:!0,onOpenChange:w(),editingMirror:null,defaultNodeId:3,nodes:[E,z,R],onSaved:w()}),play:async({userEvent:e})=>{let t=document.body,n=await T(()=>{let e=t.querySelector(`#mirror-domain`);return C(e).toBeTruthy(),e});await e.type(n,`shared-443.example.com`);let r=await T(()=>{let e=t.querySelector(`#mirror-listen-mode`);return C(e).toBeTruthy(),e});await e.click(r);let i=await T(()=>{let e=Array.from(t.querySelectorAll(`[role="option"]`)).find(e=>e.textContent?.includes(`Agent SNI Mux`));return C(e).toBeTruthy(),e});await e.click(i);let a=await T(()=>{let e=t.querySelector(`[data-testid="mirror-preflight-button"]`);return C(e).toBeTruthy(),e});await e.click(a),await T(()=>{C(t.querySelector(`[data-testid="mirror-preflight-cap-dropin"]`)).toBeTruthy()})}}),V=[`SettingsTabDefault`,`TableAllStatuses`,`TableEmpty`,`DrawerCreatePreflight`,`DrawerEditACMEWithError`,`DeleteDialogWithAutoDnsCleanup`,`NodeDetailMirrorsCard`,`SettingsTabRussian`,`DrawerStage3PreflightHints`],A.input.parameters={...A.input.parameters,docs:{...A.input.parameters?.docs,source:{originalSource:`meta.story({
  play: async ({ canvas }) => {
    await expect(await canvas.findByTestId('settings-mirrors-tab')).toBeVisible();
    await expect((await canvas.findAllByText('https://sub-fi.example.com:2096')).length).toBeGreaterThan(0);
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
      onRenew={fn()}
      onToggleEnabled={fn()}
      onEdit={fn()}
      onDelete={fn()}
      onAddMirror={fn()}
    />
  ),
  play: async ({ canvas }) => {
    await expect((await canvas.findAllByText('https://err-fi.example.com:8443')).length).toBeGreaterThan(0);
    await expect((await canvas.findAllByText(/TLS handshake EOF/i)).length).toBeGreaterThan(0);
    await expect((await canvas.findAllByText(/Renew TLS/i)).length).toBeGreaterThan(0);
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
      onRenew={fn()}
      onToggleEnabled={fn()}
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
    const domainInput = await waitFor(() => {
      const el = body.querySelector<HTMLInputElement>('#mirror-domain');
      expect(el).toBeTruthy();
      return el!;
    });
    await userEvent.type(domainInput, 'new-fi.example.com');
    const preflightBtn = await waitFor(() => {
      const el = body.querySelector<HTMLButtonElement>('[data-testid="mirror-preflight-button"]');
      expect(el).toBeTruthy();
      return el!;
    });
    await userEvent.click(preflightBtn);
    await waitFor(() => {
      expect(body.querySelector('[data-testid="mirror-preflight-result"]')).toBeTruthy();
    });
  },
})`,...N.input.parameters?.docs?.source}}},P.input.parameters={...P.input.parameters,docs:{...P.input.parameters?.docs,source:{originalSource:`meta.story({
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
    await waitFor(() => {
      expect(document.body.textContent).toContain('Cloudflare TXT propagation timed out');
    });
  },
})`,...P.input.parameters?.docs?.source}}},F.input.parameters={...F.input.parameters,docs:{...F.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () => (
    <MirrorDeleteDialog
      mirror={MOCK_MIRRORS[1]!}
      onOpenChange={fn()}
      loading={false}
      onConfirm={async () => {}}
    />
  ),
  play: async () => {
    await waitFor(() => {
      expect(document.body.querySelector('[data-testid="mirror-delete-cleanup-dns"]')).toBeTruthy();
    });
  },
})`,...F.input.parameters?.docs?.source}}},I.input.parameters={...I.input.parameters,docs:{...I.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () => <NodeMirrorsCard node={REVERSE_NODE} onAddMirror={fn()} onEditMirror={fn()} />,
  play: async ({ canvas }) => {
    await expect(await canvas.findByTestId('node-mirrors-card')).toBeVisible();
  },
})`,...I.input.parameters?.docs?.source}}},L.input.parameters={...L.input.parameters,docs:{...L.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: {
    locale: 'ru',
  },
  play: async ({ canvas }) => {
    await expect((await canvas.findAllByText('Управляемые зеркала подписок')).length).toBeGreaterThan(0);
  },
})`,...L.input.parameters?.docs?.source}}},B.input.parameters={...B.input.parameters,docs:{...B.input.parameters?.docs,source:{originalSource:`meta.story({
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
    const domainInput = await waitFor(() => {
      const el = body.querySelector<HTMLInputElement>('#mirror-domain');
      expect(el).toBeTruthy();
      return el!;
    });
    await userEvent.type(domainInput, 'shared-443.example.com');
    const modeTrigger = await waitFor(() => {
      const el = body.querySelector<HTMLButtonElement>('#mirror-listen-mode');
      expect(el).toBeTruthy();
      return el!;
    });
    await userEvent.click(modeTrigger);
    const opt = await waitFor(() => {
      const found = Array.from(body.querySelectorAll<HTMLElement>('[role="option"]')).find((el) =>
        el.textContent?.includes('Agent SNI Mux'),
      );
      expect(found).toBeTruthy();
      return found!;
    });
    await userEvent.click(opt);
    const preflightBtn = await waitFor(() => {
      const el = body.querySelector<HTMLButtonElement>('[data-testid="mirror-preflight-button"]');
      expect(el).toBeTruthy();
      return el!;
    });
    await userEvent.click(preflightBtn);
    await waitFor(() => {
      expect(body.querySelector('[data-testid="mirror-preflight-cap-dropin"]')).toBeTruthy();
    });
  },
})`,...B.input.parameters?.docs?.source}}}})))()}H();export{F as DeleteDialogWithAutoDnsCleanup,N as DrawerCreatePreflight,P as DrawerEditACMEWithError,B as DrawerStage3PreflightHints,I as NodeDetailMirrorsCard,A as SettingsTabDefault,L as SettingsTabRussian,j as TableAllStatuses,M as TableEmpty,V as __namedExportsOrder};