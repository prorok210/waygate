import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{D as t,E as n}from"./emotion-EJbHKSKA.js";import{Et as r,Ft as i,Nt as a,Pt as o,b as s,n as c,t as l,v as u,x as d,y as f}from"./preview-TDBMn0s1.js";import{t as p}from"./jsx-runtime-DclU3Yl9.js";var m,h,g,_,v,y,b,x,S,C,w,T,E,D,O,k,A,j;function M(){return(M=e((()=>{n(),i(),r(),l(),d(),f(),m=p(),t(),{expect:h,fn:g,within:_}=__STORYBOOK_MODULE_TEST__,v=o.find(e=>e.kind===`hetzner`),y=o.find(e=>e.kind===`sprintbox`),b=o.find(e=>e.kind===`cloudflare`),x={kind:`example-vm`,display_name:`Example Cloud Plugin`,category:`vm`,source:`plugin`,description:`External JSON-over-stdio cloud VM provider plugin with automated IP allocation.`,capabilities:{can_allocate_ip:!0,can_rotate_ip:!0,can_reboot_server:!0,can_discover_servers:!0,can_manage_dns:!1,requires_manual_ip:!1},fields:[{key:`api_token`,label:`API Token`,type:`password`,required:!0,secret:!0}]},S=[a[1],{id:21,name:`cf-dns-eu-very-long-production-account-name-01`,kind:`cloudflare`,category:`dns`,configured_keys:[`api_token`,`zone_id`],public_config:{zone_id:`zone-example-very-long-identifier-002`},created_at:`2026-11-10T08:15:00Z`,updated_at:`2026-12-01T12:05:00Z`},{id:22,name:`cf-dns-staging`,kind:`cloudflare`,category:`dns`,configured_keys:[`api_token`],public_config:{},created_at:`2026-11-12T08:15:00Z`,updated_at:`2026-12-01T12:05:00Z`}],C=c.meta({title:`Providers/ProviderCatalogCard`,component:s,args:{descriptor:y,configuredInstances:[],onCreate:g(),onUpdate:g()}}),w=C.story({decorators:[e=>(0,m.jsx)(`div`,{className:`max-w-sm`,children:(0,m.jsx)(e,{})})],play:async({canvasElement:e})=>{let t=_(e);await h(t.getByTestId(`provider-logo-sprintbox`)).toBeVisible(),await h(t.getByRole(`button`,{name:`Create`})).toBeVisible()}}),T=C.story({args:{descriptor:b,configuredInstances:[a[1]]},decorators:[e=>(0,m.jsx)(`div`,{className:`max-w-sm`,children:(0,m.jsx)(e,{})})],play:async({canvasElement:e})=>{let t=_(e);await h(t.getByText(`Configured`)).toBeVisible(),await h(t.getByRole(`button`,{name:`Update`})).toBeVisible(),await h(t.getByRole(`button`,{name:`Create Another`})).toBeVisible()}}),E=C.story({args:{descriptor:b,configuredInstances:S},decorators:[e=>(0,m.jsx)(`div`,{className:`max-w-sm`,children:(0,m.jsx)(e,{})})],play:async({canvasElement:e})=>{let t=_(e);await h(t.getByText(`Configured: 3`)).toBeVisible(),await h(t.getByRole(`button`,{name:`Update cf-dns`})).toBeVisible()}}),D=C.story({render:()=>(0,m.jsx)(u,{descriptors:[v,y,b,x],allDescriptors:[v,y,b,x],instancesByKind:new Map([[`hetzner`,[a[0]]],[`cloudflare`,S.slice(0,2)]]),categoryFilter:`all`,onCategoryFilterChange:g(),search:``,onSearchChange:g(),loading:!1,error:null,onRetry:g(),onCreate:g(),onUpdate:g()})}),O=C.story({globals:{locale:`ru`},render:()=>(0,m.jsx)(u,{descriptors:[v,y,b,x],allDescriptors:[v,y,b,x],instancesByKind:new Map([[`hetzner`,[a[0]]],[`cloudflare`,[a[1]]]]),categoryFilter:`all`,onCategoryFilterChange:g(),search:``,onSearchChange:g(),loading:!1,error:null,onRetry:g(),onCreate:g(),onUpdate:g()})}),k=C.story({decorators:[e=>(0,m.jsx)(`div`,{className:`w-[358px]`,children:(0,m.jsx)(e,{})})],render:()=>(0,m.jsx)(u,{descriptors:[v,y,b],allDescriptors:[v,y,b],instancesByKind:new Map([[`cloudflare`,[a[1]]]]),categoryFilter:`all`,onCategoryFilterChange:g(),search:``,onSearchChange:g(),loading:!1,error:null,onRetry:g(),onCreate:g(),onUpdate:g()})}),A=C.story({render:()=>(0,m.jsxs)(`div`,{className:`flex flex-col gap-6`,children:[(0,m.jsx)(u,{descriptors:[],allDescriptors:[],instancesByKind:new Map,categoryFilter:`all`,onCategoryFilterChange:g(),search:``,onSearchChange:g(),loading:!0,error:null,onRetry:g(),onCreate:g(),onUpdate:g()}),(0,m.jsx)(u,{descriptors:[],allDescriptors:o,instancesByKind:new Map,categoryFilter:`dns`,onCategoryFilterChange:g(),search:`missing`,onSearchChange:g(),loading:!1,error:null,onRetry:g(),onCreate:g(),onUpdate:g()}),(0,m.jsx)(u,{descriptors:[],allDescriptors:[],instancesByKind:new Map,categoryFilter:`all`,onCategoryFilterChange:g(),search:``,onSearchChange:g(),loading:!1,error:`500: failed to load provider catalog`,onRetry:g(),onCreate:g(),onUpdate:g()})]})}),j=[`UnconfiguredSprintbox`,`SingleConfiguredCloudflare`,`MultipleInstancesAndOverflow`,`FullCatalogGridDesktop`,`FullCatalogGridRussian`,`CatalogMobileViewport`,`CatalogLoadingAndErrorStates`],w.input.parameters={...w.input.parameters,docs:{...w.input.parameters?.docs,source:{originalSource:`meta.story({
  decorators: [
    (Story) => (
      <div className="max-w-sm">
        <Story />
      </div>
    ),
  ],
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await expect(canvas.getByTestId('provider-logo-sprintbox')).toBeVisible();
    await expect(canvas.getByRole('button', { name: 'Create' })).toBeVisible();
  },
})`,...w.input.parameters?.docs?.source}}},T.input.parameters={...T.input.parameters,docs:{...T.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    descriptor: CLOUDFLARE_DESC,
    configuredInstances: [MOCK_PROVIDERS[1]!],
  },
  decorators: [
    (Story) => (
      <div className="max-w-sm">
        <Story />
      </div>
    ),
  ],
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await expect(canvas.getByText('Configured')).toBeVisible();
    await expect(canvas.getByRole('button', { name: 'Update' })).toBeVisible();
    await expect(canvas.getByRole('button', { name: 'Create Another' })).toBeVisible();
  },
})`,...T.input.parameters?.docs?.source}}},E.input.parameters={...E.input.parameters,docs:{...E.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    descriptor: CLOUDFLARE_DESC,
    configuredInstances: MULTI_CF_INSTANCES,
  },
  decorators: [
    (Story) => (
      <div className="max-w-sm">
        <Story />
      </div>
    ),
  ],
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await expect(canvas.getByText('Configured: 3')).toBeVisible();
    await expect(canvas.getByRole('button', { name: 'Update cf-dns' })).toBeVisible();
  },
})`,...E.input.parameters?.docs?.source}}},D.input.parameters={...D.input.parameters,docs:{...D.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () => (
    <ProviderCatalogGrid
      descriptors={[HETZNER_DESC, SPRINTBOX_DESC, CLOUDFLARE_DESC, PLUGIN_DESC]}
      allDescriptors={[HETZNER_DESC, SPRINTBOX_DESC, CLOUDFLARE_DESC, PLUGIN_DESC]}
      instancesByKind={
        new Map([
          ['hetzner', [MOCK_PROVIDERS[0]!]],
          ['cloudflare', MULTI_CF_INSTANCES.slice(0, 2)],
        ])
      }
      categoryFilter="all"
      onCategoryFilterChange={fn()}
      search=""
      onSearchChange={fn()}
      loading={false}
      error={null}
      onRetry={fn()}
      onCreate={fn()}
      onUpdate={fn()}
    />
  ),
})`,...D.input.parameters?.docs?.source}}},O.input.parameters={...O.input.parameters,docs:{...O.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: { locale: 'ru' },
  render: () => (
    <ProviderCatalogGrid
      descriptors={[HETZNER_DESC, SPRINTBOX_DESC, CLOUDFLARE_DESC, PLUGIN_DESC]}
      allDescriptors={[HETZNER_DESC, SPRINTBOX_DESC, CLOUDFLARE_DESC, PLUGIN_DESC]}
      instancesByKind={
        new Map([
          ['hetzner', [MOCK_PROVIDERS[0]!]],
          ['cloudflare', [MOCK_PROVIDERS[1]!]],
        ])
      }
      categoryFilter="all"
      onCategoryFilterChange={fn()}
      search=""
      onSearchChange={fn()}
      loading={false}
      error={null}
      onRetry={fn()}
      onCreate={fn()}
      onUpdate={fn()}
    />
  ),
})`,...O.input.parameters?.docs?.source}}},k.input.parameters={...k.input.parameters,docs:{...k.input.parameters?.docs,source:{originalSource:`meta.story({
  decorators: [
    (Story) => (
      <div className="w-[358px]">
        <Story />
      </div>
    ),
  ],
  render: () => (
    <ProviderCatalogGrid
      descriptors={[HETZNER_DESC, SPRINTBOX_DESC, CLOUDFLARE_DESC]}
      allDescriptors={[HETZNER_DESC, SPRINTBOX_DESC, CLOUDFLARE_DESC]}
      instancesByKind={new Map([['cloudflare', [MOCK_PROVIDERS[1]!]]])}
      categoryFilter="all"
      onCategoryFilterChange={fn()}
      search=""
      onSearchChange={fn()}
      loading={false}
      error={null}
      onRetry={fn()}
      onCreate={fn()}
      onUpdate={fn()}
    />
  ),
})`,...k.input.parameters?.docs?.source}}},A.input.parameters={...A.input.parameters,docs:{...A.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () => (
    <div className="flex flex-col gap-6">
      <ProviderCatalogGrid
        descriptors={[]}
        allDescriptors={[]}
        instancesByKind={new Map()}
        categoryFilter="all"
        onCategoryFilterChange={fn()}
        search=""
        onSearchChange={fn()}
        loading
        error={null}
        onRetry={fn()}
        onCreate={fn()}
        onUpdate={fn()}
      />
      <ProviderCatalogGrid
        descriptors={[]}
        allDescriptors={MOCK_PROVIDER_CATALOG}
        instancesByKind={new Map()}
        categoryFilter="dns"
        onCategoryFilterChange={fn()}
        search="missing"
        onSearchChange={fn()}
        loading={false}
        error={null}
        onRetry={fn()}
        onCreate={fn()}
        onUpdate={fn()}
      />
      <ProviderCatalogGrid
        descriptors={[]}
        allDescriptors={[]}
        instancesByKind={new Map()}
        categoryFilter="all"
        onCategoryFilterChange={fn()}
        search=""
        onSearchChange={fn()}
        loading={false}
        error="500: failed to load provider catalog"
        onRetry={fn()}
        onCreate={fn()}
        onUpdate={fn()}
      />
    </div>
  ),
})`,...A.input.parameters?.docs?.source}}}})))()}M();export{A as CatalogLoadingAndErrorStates,k as CatalogMobileViewport,D as FullCatalogGridDesktop,O as FullCatalogGridRussian,E as MultipleInstancesAndOverflow,T as SingleConfiguredCloudflare,w as UnconfiguredSprintbox,j as __namedExportsOrder};