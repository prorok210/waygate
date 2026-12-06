import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{D as t,E as n}from"./emotion-EJbHKSKA.js";import{D as r,E as i,T as a,a as o,c as s,d as c,dt as l,f as u,i as d,l as f,m as p,mt as m,n as h,p as g,s as _,t as v,u as y,w as b}from"./preview-DCKfncKC.js";import{t as x}from"./jsx-runtime-DclU3Yl9.js";var S,C,w,T,E,D,O,k,A,j,M,N,P,F,I,L;function R(){return(R=e((()=>{n(),v(),m(),o(),s(),a(),p(),u(),r(),y(),S=x(),t(),{expect:C,fn:w}=__STORYBOOK_MODULE_TEST__,T={...l[3],connection_mode:`reverse`,tunnel:{connected:!0,transport:`mtls`,remote_addr:`198.51.100.84:51234`,uptime_sec:14400}},E=[{...l[0],connection_mode:`direct`},T],D=[_[0],{..._[0],id:3,domain:`prov-fi.example.com`,url:`https://prov-fi.example.com:2096`,status:`provisioning`,last_check_at:void 0,last_latency_ms:0},_[1],{..._[1],id:4,domain:`err-fi.example.com`,url:`https://err-fi.example.com:8443`,tls_mode:`acme_alpn01`,listen_port:443,auto_dns:!1,dns_proxied:!1,cert_not_after:`2026-12-12T00:00:00Z`,status:`error`,consecutive_failures:4,acme_last_error:`ALPN-01 handshake failed on :443`,last_error:`TLS handshake EOF via reverse tunnel`},{..._[0],id:5,domain:`off-fi.example.com`,url:`https://off-fi.example.com:8443`,enabled:!1,status:`disabled`}],O=h.meta({title:`Mirrors/ManagedMirrors`,component:c,args:{nodes:E},beforeEach({msw:e}){e.use(...d)}}),k=O.story({play:async({canvas:e})=>{await C(await e.findByTestId(`settings-mirrors-tab`)).toBeVisible(),await C((await e.findAllByText(`https://sub-fi.example.com:2096`)).length).toBeGreaterThan(0)}}),A=O.story({render:()=>(0,S.jsx)(i,{mirrors:D,loading:!1,error:null,onRetry:w(),search:``,onSearchChange:w(),busyMirrorId:null,copiedId:null,onCopyUrl:w(),onCheck:w(),onRenew:w(),onToggleEnabled:w(),onEdit:w(),onDelete:w(),onAddMirror:w()}),play:async({canvas:e})=>{await C((await e.findAllByText(`https://err-fi.example.com:8443`)).length).toBeGreaterThan(0),await C((await e.findAllByText(/TLS handshake EOF/i)).length).toBeGreaterThan(0),await C((await e.findAllByText(/Renew TLS/i)).length).toBeGreaterThan(0)}}),j=O.story({render:()=>(0,S.jsx)(i,{mirrors:[],loading:!1,error:null,onRetry:w(),search:``,onSearchChange:w(),busyMirrorId:null,copiedId:null,onCopyUrl:w(),onCheck:w(),onRenew:w(),onToggleEnabled:w(),onEdit:w(),onDelete:w(),onAddMirror:w()})}),M=O.story({render:()=>(0,S.jsx)(g,{open:!0,onOpenChange:w(),editingMirror:null,defaultNodeId:4,nodes:E,onSaved:w()}),play:async({userEvent:e})=>{let t=document.body,n=t.querySelector(`#mirror-domain`);n&&await e.type(n,`new-fi.example.com`);let r=t.querySelector(`[data-testid="mirror-preflight-button"]`);r&&await e.click(r)}}),N=O.story({render:()=>(0,S.jsx)(g,{open:!0,onOpenChange:w(),editingMirror:{..._[1],acme_last_error:`Cloudflare TXT propagation timed out`},defaultNodeId:4,nodes:E,onSaved:w()}),play:async()=>{await C(document.body.textContent).toContain(`Cloudflare TXT propagation timed out`)}}),P=O.story({render:()=>(0,S.jsx)(b,{mirror:_[1],onOpenChange:w(),loading:!1,onConfirm:async()=>{}}),play:async()=>{await C(document.body.querySelector(`[data-testid="mirror-delete-cleanup-dns"]`)).toBeTruthy()}}),F=O.story({render:()=>(0,S.jsx)(f,{node:T,onAddMirror:w(),onEditMirror:w()}),play:async({canvas:e})=>{await C(await e.findByTestId(`node-mirrors-card`)).toBeVisible()}}),I=O.story({globals:{locale:`ru`},play:async({canvas:e})=>{await C((await e.findAllByText(`Управляемые зеркала подписок`)).length).toBeGreaterThan(0)}}),L=[`SettingsTabDefault`,`TableAllStatuses`,`TableEmpty`,`DrawerCreatePreflight`,`DrawerEditACMEWithError`,`DeleteDialogWithAutoDnsCleanup`,`NodeDetailMirrorsCard`,`SettingsTabRussian`],k.input.parameters={...k.input.parameters,docs:{...k.input.parameters?.docs,source:{originalSource:`meta.story({
  play: async ({ canvas }) => {
    await expect(await canvas.findByTestId('settings-mirrors-tab')).toBeVisible();
    await expect((await canvas.findAllByText('https://sub-fi.example.com:2096')).length).toBeGreaterThan(0);
  },
})`,...k.input.parameters?.docs?.source}}},A.input.parameters={...A.input.parameters,docs:{...A.input.parameters?.docs,source:{originalSource:`meta.story({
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
})`,...A.input.parameters?.docs?.source}}},j.input.parameters={...j.input.parameters,docs:{...j.input.parameters?.docs,source:{originalSource:`meta.story({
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
})`,...j.input.parameters?.docs?.source}}},M.input.parameters={...M.input.parameters,docs:{...M.input.parameters?.docs,source:{originalSource:`meta.story({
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
    const domainInput = body.querySelector<HTMLInputElement>('#mirror-domain');
    if (domainInput) {
      await userEvent.type(domainInput, 'new-fi.example.com');
    }
    const preflightBtn = body.querySelector<HTMLButtonElement>('[data-testid="mirror-preflight-button"]');
    if (preflightBtn) {
      await userEvent.click(preflightBtn);
    }
  },
})`,...M.input.parameters?.docs?.source}}},N.input.parameters={...N.input.parameters,docs:{...N.input.parameters?.docs,source:{originalSource:`meta.story({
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
    await expect(document.body.textContent).toContain('Cloudflare TXT propagation timed out');
  },
})`,...N.input.parameters?.docs?.source}}},P.input.parameters={...P.input.parameters,docs:{...P.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () => (
    <MirrorDeleteDialog
      mirror={MOCK_MIRRORS[1]!}
      onOpenChange={fn()}
      loading={false}
      onConfirm={async () => {}}
    />
  ),
  play: async () => {
    await expect(document.body.querySelector('[data-testid="mirror-delete-cleanup-dns"]')).toBeTruthy();
  },
})`,...P.input.parameters?.docs?.source}}},F.input.parameters={...F.input.parameters,docs:{...F.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () => <NodeMirrorsCard node={REVERSE_NODE} onAddMirror={fn()} onEditMirror={fn()} />,
  play: async ({ canvas }) => {
    await expect(await canvas.findByTestId('node-mirrors-card')).toBeVisible();
  },
})`,...F.input.parameters?.docs?.source}}},I.input.parameters={...I.input.parameters,docs:{...I.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: {
    locale: 'ru',
  },
  play: async ({ canvas }) => {
    await expect((await canvas.findAllByText('Управляемые зеркала подписок')).length).toBeGreaterThan(0);
  },
})`,...I.input.parameters?.docs?.source}}}})))()}R();export{P as DeleteDialogWithAutoDnsCleanup,M as DrawerCreatePreflight,N as DrawerEditACMEWithError,F as NodeDetailMirrorsCard,k as SettingsTabDefault,I as SettingsTabRussian,A as TableAllStatuses,j as TableEmpty,L as __namedExportsOrder};