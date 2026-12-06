import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{D as t,E as n}from"./emotion-EJbHKSKA.js";import{a as r,c as i,d as a,f as o,i as s,it as c,l,m as u,n as d,p as f,s as p,t as m,tt as h,u as g}from"./preview-FX-8PjqN.js";import{t as _}from"./jsx-runtime-DclU3Yl9.js";var v,y,b,x,S,C,w,T,E,D,O,k,A;function j(){return(j=e((()=>{n(),m(),c(),r(),i(),o(),g(),u(),v=_(),t(),{expect:y,fn:b}=__STORYBOOK_MODULE_TEST__,x={...h[3],connection_mode:`reverse`,tunnel:{connected:!0,transport:`mtls`,remote_addr:`198.51.100.84:51234`,uptime_sec:14400}},S=[{...h[0],connection_mode:`direct`},x],C=[p[0],{...p[0],id:3,domain:`prov-fi.example.com`,url:`https://prov-fi.example.com:2096`,status:`provisioning`,last_check_at:void 0,last_latency_ms:0},p[1],{...p[1],id:4,domain:`err-fi.example.com`,url:`https://err-fi.example.com:8443`,status:`error`,consecutive_failures:4,last_error:`TLS handshake EOF via reverse tunnel`},{...p[0],id:5,domain:`off-fi.example.com`,url:`https://off-fi.example.com:8443`,enabled:!1,status:`disabled`}],w=d.meta({title:`Mirrors/ManagedMirrors`,component:l,args:{nodes:S},beforeEach({msw:e}){e.use(...s)}}),T=w.story({play:async({canvas:e})=>{await y(await e.findByTestId(`settings-mirrors-tab`)).toBeVisible(),await y((await e.findAllByText(`https://sub-fi.example.com:2096`)).length).toBeGreaterThan(0)}}),E=w.story({render:()=>(0,v.jsx)(f,{mirrors:C,loading:!1,error:null,onRetry:b(),search:``,onSearchChange:b(),busyMirrorId:null,copiedId:null,onCopyUrl:b(),onCheck:b(),onToggleEnabled:b(),onEdit:b(),onDelete:b(),onAddMirror:b()}),play:async({canvas:e})=>{await y((await e.findAllByText(`https://err-fi.example.com:8443`)).length).toBeGreaterThan(0),await y((await e.findAllByText(/TLS handshake EOF/i)).length).toBeGreaterThan(0)}}),D=w.story({render:()=>(0,v.jsx)(f,{mirrors:[],loading:!1,error:null,onRetry:b(),search:``,onSearchChange:b(),busyMirrorId:null,copiedId:null,onCopyUrl:b(),onCheck:b(),onToggleEnabled:b(),onEdit:b(),onDelete:b(),onAddMirror:b()})}),O=w.story({render:()=>(0,v.jsx)(a,{open:!0,onOpenChange:b(),editingMirror:null,defaultNodeId:4,nodes:S,onSaved:b()}),play:async({userEvent:e})=>{let t=document.body,n=t.querySelector(`#mirror-domain`);n&&await e.type(n,`new-fi.example.com`);let r=t.querySelector(`[data-testid="mirror-preflight-button"]`);r&&await e.click(r)}}),k=w.story({globals:{locale:`ru`},play:async({canvas:e})=>{await y((await e.findAllByText(`Управляемые зеркала подписок`)).length).toBeGreaterThan(0)}}),A=[`SettingsTabDefault`,`TableAllStatuses`,`TableEmpty`,`DrawerCreatePreflight`,`SettingsTabRussian`],T.input.parameters={...T.input.parameters,docs:{...T.input.parameters?.docs,source:{originalSource:`meta.story({
  play: async ({ canvas }) => {
    await expect(await canvas.findByTestId('settings-mirrors-tab')).toBeVisible();
    await expect((await canvas.findAllByText('https://sub-fi.example.com:2096')).length).toBeGreaterThan(0);
  },
})`,...T.input.parameters?.docs?.source}}},E.input.parameters={...E.input.parameters,docs:{...E.input.parameters?.docs,source:{originalSource:`meta.story({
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
})`,...E.input.parameters?.docs?.source}}},D.input.parameters={...D.input.parameters,docs:{...D.input.parameters?.docs,source:{originalSource:`meta.story({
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
})`,...D.input.parameters?.docs?.source}}},O.input.parameters={...O.input.parameters,docs:{...O.input.parameters?.docs,source:{originalSource:`meta.story({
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
})`,...O.input.parameters?.docs?.source}}},k.input.parameters={...k.input.parameters,docs:{...k.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: {
    locale: 'ru',
  },
  play: async ({ canvas }) => {
    await expect((await canvas.findAllByText('Управляемые зеркала подписок')).length).toBeGreaterThan(0);
  },
})`,...k.input.parameters?.docs?.source}}}})))()}j();export{O as DrawerCreatePreflight,T as SettingsTabDefault,k as SettingsTabRussian,E as TableAllStatuses,D as TableEmpty,A as __namedExportsOrder};