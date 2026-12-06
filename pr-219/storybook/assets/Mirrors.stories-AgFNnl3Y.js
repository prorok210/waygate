import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{D as t,E as n}from"./emotion-EJbHKSKA.js";import{$ as r,a as i,c as a,d as o,f as s,h as c,i as l,l as u,m as d,n as f,nt as p,o as m,p as h,s as g,t as _,u as v}from"./preview-C0fXNQKK.js";import{t as y}from"./jsx-runtime-DclU3Yl9.js";var b,x,S,C,w,T,E,D,O,k,A,j,M,N,P,F;function I(){return(I=e((()=>{n(),_(),p(),i(),g(),h(),u(),c(),o(),b=y(),t(),{expect:x,fn:S}=__STORYBOOK_MODULE_TEST__,C={...r[3],connection_mode:`reverse`,tunnel:{connected:!0,transport:`mtls`,remote_addr:`198.51.100.84:51234`,uptime_sec:14400}},w={...r[0],connection_mode:`direct`},T=[w,C],E=[m[0],{...m[0],id:3,domain:`prov-fi.example.com`,url:`https://prov-fi.example.com:2096`,status:`provisioning`,last_check_at:void 0,last_latency_ms:0},m[1],{...m[1],id:4,domain:`err-fi.example.com`,url:`https://err-fi.example.com:8443`,status:`error`,consecutive_failures:4,last_error:`TLS handshake EOF via reverse tunnel`},{...m[0],id:5,domain:`off-fi.example.com`,url:`https://off-fi.example.com:8443`,enabled:!1,status:`disabled`}],D=f.meta({title:`Mirrors/ManagedMirrors`,component:a,args:{nodes:T},beforeEach({msw:e}){e.use(...l)}}),O=D.story({play:async({canvas:e})=>{await x(await e.findByTestId(`settings-mirrors-tab`)).toBeVisible(),await x((await e.findAllByText(`https://sub-fi.example.com:2096`)).length).toBeGreaterThan(0)}}),k=D.story({render:()=>(0,b.jsx)(d,{mirrors:E,loading:!1,error:null,onRetry:S(),search:``,onSearchChange:S(),busyMirrorId:null,copiedId:null,onCopyUrl:S(),onCheck:S(),onToggleEnabled:S(),onEdit:S(),onDelete:S(),onAddMirror:S()}),play:async({canvas:e})=>{await x((await e.findAllByText(`https://err-fi.example.com:8443`)).length).toBeGreaterThan(0),await x((await e.findAllByText(/TLS handshake EOF/i)).length).toBeGreaterThan(0)}}),A=D.story({render:()=>(0,b.jsx)(d,{mirrors:[],loading:!1,error:null,onRetry:S(),search:``,onSearchChange:S(),busyMirrorId:null,copiedId:null,onCopyUrl:S(),onCheck:S(),onToggleEnabled:S(),onEdit:S(),onDelete:S(),onAddMirror:S()})}),j=D.story({render:()=>(0,b.jsx)(s,{open:!0,onOpenChange:S(),editingMirror:null,defaultNodeId:4,nodes:T,onSaved:S()}),play:async({userEvent:e})=>{let t=document.body,n=t.querySelector(`#mirror-domain`);n&&await e.type(n,`new-fi.example.com`);let r=t.querySelector(`[data-testid="mirror-preflight-button"]`);r&&await e.click(r)}}),M=D.story({render:()=>(0,b.jsx)(v,{node:C,mirrors:m,loading:!1,error:null,onRetry:S()})}),N=D.story({render:()=>(0,b.jsx)(v,{node:w,mirrors:[],loading:!1,error:null,onRetry:S()})}),P=D.story({globals:{locale:`ru`},play:async({canvas:e})=>{await x((await e.findAllByText(`Управляемые зеркала подписок`)).length).toBeGreaterThan(0)}}),F=[`SettingsTabDefault`,`TableAllStatuses`,`TableEmpty`,`DrawerCreatePreflight`,`NodeCardReverse`,`NodeCardDirect`,`SettingsTabRussian`],O.input.parameters={...O.input.parameters,docs:{...O.input.parameters?.docs,source:{originalSource:`meta.story({
  play: async ({ canvas }) => {
    await expect(await canvas.findByTestId('settings-mirrors-tab')).toBeVisible();
    await expect((await canvas.findAllByText('https://sub-fi.example.com:2096')).length).toBeGreaterThan(0);
  },
})`,...O.input.parameters?.docs?.source}}},k.input.parameters={...k.input.parameters,docs:{...k.input.parameters?.docs,source:{originalSource:`meta.story({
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
})`,...k.input.parameters?.docs?.source}}},A.input.parameters={...A.input.parameters,docs:{...A.input.parameters?.docs,source:{originalSource:`meta.story({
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
})`,...A.input.parameters?.docs?.source}}},j.input.parameters={...j.input.parameters,docs:{...j.input.parameters?.docs,source:{originalSource:`meta.story({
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
})`,...j.input.parameters?.docs?.source}}},M.input.parameters={...M.input.parameters,docs:{...M.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () => (
    <NodeMirrorsCard node={REVERSE_NODE} mirrors={MOCK_MIRRORS} loading={false} error={null} onRetry={fn()} />
  ),
})`,...M.input.parameters?.docs?.source}}},N.input.parameters={...N.input.parameters,docs:{...N.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () => (
    <NodeMirrorsCard node={DIRECT_NODE} mirrors={[]} loading={false} error={null} onRetry={fn()} />
  ),
})`,...N.input.parameters?.docs?.source}}},P.input.parameters={...P.input.parameters,docs:{...P.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: {
    locale: 'ru',
  },
  play: async ({ canvas }) => {
    await expect((await canvas.findAllByText('Управляемые зеркала подписок')).length).toBeGreaterThan(0);
  },
})`,...P.input.parameters?.docs?.source}}}})))()}I();export{j as DrawerCreatePreflight,N as NodeCardDirect,M as NodeCardReverse,O as SettingsTabDefault,P as SettingsTabRussian,k as TableAllStatuses,A as TableEmpty,F as __namedExportsOrder};