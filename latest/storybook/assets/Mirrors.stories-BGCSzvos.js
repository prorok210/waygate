import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{D as t,E as n}from"./emotion-EJbHKSKA.js";import{At as r,Dt as i,_ as a,a as o,b as s,c,d as l,f as u,g as d,h as f,i as p,l as m,m as h,n as g,p as _,s as v,t as y,u as b,v as x,y as S}from"./preview-FCuGEMcv.js";import{t as C}from"./jsx-runtime-DclU3Yl9.js";var w,T,E,D,O,k,A,j,M,N,P,F,I,L,R,z,B,V,H,U,W;function G(){return(G=e((()=>{n(),y(),r(),o(),c(),u(),x(),d(),h(),s(),b(),w=C(),t(),{expect:T,fn:E,waitFor:D}=__STORYBOOK_MODULE_TEST__,O={...i[3],connection_mode:`reverse`,tunnel:{connected:!0,transport:`mtls`,remote_addr:`198.51.100.84:51234`,uptime_sec:14400}},k=[{...i[0],connection_mode:`direct`},O],A=[v[0],{...v[0],id:3,domain:`prov-fi.example.com`,url:`https://prov-fi.example.com:2096`,status:`provisioning`,last_check_at:void 0,last_latency_ms:0},v[1],{...v[1],id:4,domain:`err-fi.example.com`,url:`https://err-fi.example.com:8443`,tls_mode:`acme_alpn01`,listen_port:443,auto_dns:!1,dns_proxied:!1,cert_not_after:`2026-12-12T00:00:00Z`,status:`error`,consecutive_failures:4,acme_last_error:`ALPN-01 handshake failed on :443`,last_error:`TLS handshake EOF via reverse tunnel`},{...v[0],id:5,domain:`off-fi.example.com`,url:`https://off-fi.example.com:8443`,enabled:!1,status:`disabled`}],j=g.meta({title:`Mirrors/ManagedMirrors`,component:_,args:{nodes:k},beforeEach({msw:e}){e.use(...p)}}),M=j.story({play:async({canvas:e})=>{await T(await e.findByTestId(`settings-mirrors-tab`)).toBeVisible(),await T((await e.findAllByText(`https://sub-fi.example.com`)).length).toBeGreaterThan(0)}}),N=j.story({render:()=>(0,w.jsx)(S,{mirrors:A,loading:!1,error:null,onRetry:E(),search:``,onSearchChange:E(),busyMirrorId:null,copiedId:null,onCopyUrl:E(),onCheck:E(),onToggleEnabled:E(),onEdit:E(),onDelete:E(),onAddMirror:E()}),play:async({canvas:e})=>{await T((await e.findAllByText(`https://err-fi.example.com:8443`)).length).toBeGreaterThan(0),await T((await e.findAllByText(/TLS handshake EOF/i)).length).toBeGreaterThan(0)}}),P=j.story({render:()=>(0,w.jsx)(S,{mirrors:[],loading:!1,error:null,onRetry:E(),search:``,onSearchChange:E(),busyMirrorId:null,copiedId:null,onCopyUrl:E(),onCheck:E(),onToggleEnabled:E(),onEdit:E(),onDelete:E(),onAddMirror:E()})}),F=j.story({render:()=>(0,w.jsx)(f,{open:!0,onOpenChange:E(),editingMirror:null,defaultNodeId:4,nodes:k,onSaved:E()}),play:async({userEvent:e})=>{let t=document.body,n=await D(()=>{let e=t.querySelector(`#mirror-subdomain`);return T(e).toBeTruthy(),e});T(n.value.length).toBeGreaterThan(0),await e.click(await D(()=>{let e=t.querySelector(`[data-testid="mirror-regenerate-subdomain"]`);return T(e).toBeTruthy(),e})),await D(()=>{T(t.querySelector(`[data-testid="mirror-url-preview"]`)?.textContent).toContain(`.example.com`)})}}),I=j.story({render:()=>(0,w.jsx)(l,{}),play:async({canvas:e})=>{await T(await e.findByTestId(`settings-mirror-defaults-tab`)).toBeVisible(),await T(await e.findByTestId(`bound-zone-row-example.com`)).toBeVisible()}}),L=j.story({render:()=>(0,w.jsx)(f,{open:!0,onOpenChange:E(),editingMirror:{...v[1],acme_last_error:`Cloudflare TXT propagation timed out`},defaultNodeId:4,nodes:k,onSaved:E()}),play:async()=>{await D(()=>{T(document.body.textContent).toContain(`Cloudflare TXT propagation timed out`)})}}),R=j.story({render:()=>(0,w.jsx)(a,{mirror:v[1],onOpenChange:E(),loading:!1,onConfirm:async()=>{}}),play:async()=>{await D(()=>{T(document.body.querySelector(`[data-testid="mirror-delete-cleanup-dns"]`)).toBeTruthy()})}}),z=j.story({render:()=>(0,w.jsx)(m,{node:O,onAddMirror:E(),onEditMirror:E()}),play:async({canvas:e})=>{await T(await e.findByTestId(`node-mirrors-card`)).toBeVisible()}}),B=j.story({globals:{locale:`ru`},play:async({canvas:e})=>{await T((await e.findAllByText(`Зеркала подписок`)).length).toBeGreaterThan(0)}}),V={...i[2],connection_mode:`reverse`,core_type:`xray`,exit_sni_mux:!1,behind_sni_mux:!1,tunnel:{connected:!0,transport:`mtls`,remote_addr:`203.0.113.77:51234`,uptime_sec:7200}},H={...i[1],connection_mode:`reverse`,core_type:`haproxy`,tunnel:{connected:!0,transport:`mtls`,remote_addr:`198.51.100.42:51234`,uptime_sec:7200}},U=j.story({render:()=>(0,w.jsx)(f,{open:!0,onOpenChange:E(),editingMirror:null,defaultNodeId:3,nodes:[O,H,V],onSaved:E()}),play:async({userEvent:e})=>{let t=document.body,n=await D(()=>{let e=t.querySelector(`#mirror-listen-mode`);return T(e).toBeTruthy(),e});await e.click(n);let r=await D(()=>{let e=Array.from(t.querySelectorAll(`[role="option"]`)).find(e=>e.textContent?.includes(`Agent SNI Mux`));return T(e).toBeTruthy(),e});await e.click(r),await D(()=>{T(t.querySelector(`[data-testid="mirror-preflight-cap-dropin"]`)).toBeTruthy()})}}),W=[`SettingsTabDefault`,`TableAllStatuses`,`TableEmpty`,`DrawerCreatePreflight`,`SettingsDefaultsTab`,`DrawerEditACMEWithError`,`DeleteDialogWithAutoDnsCleanup`,`NodeDetailMirrorsCard`,`SettingsTabRussian`,`DrawerStage3PreflightHints`],M.input.parameters={...M.input.parameters,docs:{...M.input.parameters?.docs,source:{originalSource:`meta.story({
  play: async ({ canvas }) => {
    await expect(await canvas.findByTestId('settings-mirrors-tab')).toBeVisible();
    await expect((await canvas.findAllByText('https://sub-fi.example.com')).length).toBeGreaterThan(0);
  },
})`,...M.input.parameters?.docs?.source}}},N.input.parameters={...N.input.parameters,docs:{...N.input.parameters?.docs,source:{originalSource:`meta.story({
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
      onEdit={fn()}
      onDelete={fn()}
      onAddMirror={fn()}
    />
  ),
  play: async ({ canvas }) => {
    await expect((await canvas.findAllByText('https://err-fi.example.com:8443')).length).toBeGreaterThan(0);
    await expect((await canvas.findAllByText(/TLS handshake EOF/i)).length).toBeGreaterThan(0);
  },
})`,...N.input.parameters?.docs?.source}}},P.input.parameters={...P.input.parameters,docs:{...P.input.parameters?.docs,source:{originalSource:`meta.story({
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
      onEdit={fn()}
      onDelete={fn()}
      onAddMirror={fn()}
    />
  ),
})`,...P.input.parameters?.docs?.source}}},F.input.parameters={...F.input.parameters,docs:{...F.input.parameters?.docs,source:{originalSource:`meta.story({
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
    const subInput = await waitFor(() => {
      const el = body.querySelector<HTMLInputElement>('#mirror-subdomain');
      expect(el).toBeTruthy();
      return el!;
    });
    expect(subInput.value.length).toBeGreaterThan(0);
    await userEvent.click(
      await waitFor(() => {
        const el = body.querySelector<HTMLButtonElement>('[data-testid="mirror-regenerate-subdomain"]');
        expect(el).toBeTruthy();
        return el!;
      }),
    );
    await waitFor(() => {
      expect(body.querySelector('[data-testid="mirror-url-preview"]')?.textContent).toContain('.example.com');
    });
  },
})`,...F.input.parameters?.docs?.source}}},I.input.parameters={...I.input.parameters,docs:{...I.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () => <MirrorDefaultsSettingsTab />,
  play: async ({ canvas }) => {
    await expect(await canvas.findByTestId('settings-mirror-defaults-tab')).toBeVisible();
    await expect(await canvas.findByTestId('bound-zone-row-example.com')).toBeVisible();
  },
})`,...I.input.parameters?.docs?.source}}},L.input.parameters={...L.input.parameters,docs:{...L.input.parameters?.docs,source:{originalSource:`meta.story({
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
})`,...L.input.parameters?.docs?.source}}},R.input.parameters={...R.input.parameters,docs:{...R.input.parameters?.docs,source:{originalSource:`meta.story({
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
})`,...R.input.parameters?.docs?.source}}},z.input.parameters={...z.input.parameters,docs:{...z.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () => <NodeMirrorsCard node={REVERSE_NODE} onAddMirror={fn()} onEditMirror={fn()} />,
  play: async ({ canvas }) => {
    await expect(await canvas.findByTestId('node-mirrors-card')).toBeVisible();
  },
})`,...z.input.parameters?.docs?.source}}},B.input.parameters={...B.input.parameters,docs:{...B.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: {
    locale: 'ru',
  },
  play: async ({ canvas }) => {
    await expect((await canvas.findAllByText('Зеркала подписок')).length).toBeGreaterThan(0);
  },
})`,...B.input.parameters?.docs?.source}}},U.input.parameters={...U.input.parameters,docs:{...U.input.parameters?.docs,source:{originalSource:`meta.story({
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
    await waitFor(() => {
      expect(body.querySelector('[data-testid="mirror-preflight-cap-dropin"]')).toBeTruthy();
    });
  },
})`,...U.input.parameters?.docs?.source}}}})))()}G();export{R as DeleteDialogWithAutoDnsCleanup,F as DrawerCreatePreflight,L as DrawerEditACMEWithError,U as DrawerStage3PreflightHints,z as NodeDetailMirrorsCard,I as SettingsDefaultsTab,M as SettingsTabDefault,B as SettingsTabRussian,N as TableAllStatuses,P as TableEmpty,W as __namedExportsOrder};