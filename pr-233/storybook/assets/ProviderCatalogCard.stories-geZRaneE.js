import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{D as t,E as n}from"./emotion-EJbHKSKA.js";import{It as r,Lt as i,Ot as a,b as o,n as s,t as c,v as l,x as u,y as d}from"./preview-DfApt3td.js";import{t as f}from"./jsx-runtime-DclU3Yl9.js";var p,m,h,g,_,v,y,b,x,S,C,w,T,E,D,O;function k(){return(k=e((()=>{n(),i(),a(),c(),u(),d(),p=f(),t(),{expect:m,fn:h,within:g}=__STORYBOOK_MODULE_TEST__,_=r.find(e=>e.kind===`hetzner`),v=r.find(e=>e.kind===`sprintbox`),y=r.find(e=>e.kind===`cloudflare`),b={kind:`example-vm`,display_name:`Example Cloud Plugin`,category:`vm`,source:`plugin`,description:`External JSON-over-stdio cloud VM provider plugin with automated IP allocation.`,capabilities:{can_allocate_ip:!0,can_rotate_ip:!0,can_reboot_server:!0,can_discover_servers:!0,can_manage_dns:!1,requires_manual_ip:!1},fields:[{key:`api_token`,label:`API Token`,type:`password`,required:!0,secret:!0}]},x=s.meta({title:`Providers/ProviderCatalogCard`,component:o,args:{descriptor:v,onCreate:h()}}),S=x.story({decorators:[e=>(0,p.jsx)(`div`,{className:`max-w-sm`,children:(0,p.jsx)(e,{})})],play:async({canvasElement:e})=>{let t=g(e);await m(t.getByTestId(`provider-logo-sprintbox`)).toBeVisible(),await m(t.getByRole(`button`,{name:`Create`})).toBeVisible(),await m(t.queryByText(`VM / IP`)).not.toBeInTheDocument(),await m(t.queryByText(/Configured/i)).not.toBeInTheDocument()}}),C=x.story({args:{descriptor:y},decorators:[e=>(0,p.jsx)(`div`,{className:`max-w-sm`,children:(0,p.jsx)(e,{})})],play:async({canvasElement:e})=>{let t=g(e);await m(t.getByTestId(`provider-logo-cloudflare`)).toBeVisible(),await m(t.getByText(`Manage DNS`)).toBeVisible(),await m(t.getByRole(`button`,{name:`Create`})).toBeVisible(),await m(t.queryByRole(`button`,{name:/Update/i})).not.toBeInTheDocument()}}),w=x.story({render:()=>(0,p.jsx)(l,{descriptors:[_,v,y,b],allDescriptors:[_,v,y,b],categoryFilter:`all`,onCategoryFilterChange:h(),search:``,onSearchChange:h(),loading:!1,error:null,onRetry:h(),onCreate:h()})}),T=x.story({globals:{locale:`ru`},render:()=>(0,p.jsx)(l,{descriptors:[_,v,y,b],allDescriptors:[_,v,y,b],categoryFilter:`all`,onCategoryFilterChange:h(),search:``,onSearchChange:h(),loading:!1,error:null,onRetry:h(),onCreate:h()})}),E=x.story({decorators:[e=>(0,p.jsx)(`div`,{className:`w-[358px]`,children:(0,p.jsx)(e,{})})],render:()=>(0,p.jsx)(l,{descriptors:[_,v,y],allDescriptors:[_,v,y],categoryFilter:`all`,onCategoryFilterChange:h(),search:``,onSearchChange:h(),loading:!1,error:null,onRetry:h(),onCreate:h()})}),D=x.story({render:()=>(0,p.jsxs)(`div`,{className:`flex flex-col gap-6`,children:[(0,p.jsx)(l,{descriptors:[],allDescriptors:[],categoryFilter:`all`,onCategoryFilterChange:h(),search:``,onSearchChange:h(),loading:!0,error:null,onRetry:h(),onCreate:h()}),(0,p.jsx)(l,{descriptors:[],allDescriptors:r,categoryFilter:`dns`,onCategoryFilterChange:h(),search:`missing`,onSearchChange:h(),loading:!1,error:null,onRetry:h(),onCreate:h()}),(0,p.jsx)(l,{descriptors:[],allDescriptors:[],categoryFilter:`all`,onCategoryFilterChange:h(),search:``,onSearchChange:h(),loading:!1,error:`500: failed to load provider catalog`,onRetry:h(),onCreate:h()})]})}),O=[`SprintboxCard`,`CloudflareCard`,`FullCatalogGridDesktop`,`FullCatalogGridRussian`,`CatalogMobileViewport`,`CatalogLoadingAndErrorStates`],S.input.parameters={...S.input.parameters,docs:{...S.input.parameters?.docs,source:{originalSource:`meta.story({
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
    await expect(canvas.queryByText('VM / IP')).not.toBeInTheDocument();
    await expect(canvas.queryByText(/Configured/i)).not.toBeInTheDocument();
  },
})`,...S.input.parameters?.docs?.source}}},C.input.parameters={...C.input.parameters,docs:{...C.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    descriptor: CLOUDFLARE_DESC,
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
    await expect(canvas.getByTestId('provider-logo-cloudflare')).toBeVisible();
    await expect(canvas.getByText('Manage DNS')).toBeVisible();
    await expect(canvas.getByRole('button', { name: 'Create' })).toBeVisible();
    await expect(canvas.queryByRole('button', { name: /Update/i })).not.toBeInTheDocument();
  },
})`,...C.input.parameters?.docs?.source}}},w.input.parameters={...w.input.parameters,docs:{...w.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () => (
    <ProviderCatalogGrid
      descriptors={[HETZNER_DESC, SPRINTBOX_DESC, CLOUDFLARE_DESC, PLUGIN_DESC]}
      allDescriptors={[HETZNER_DESC, SPRINTBOX_DESC, CLOUDFLARE_DESC, PLUGIN_DESC]}
      categoryFilter="all"
      onCategoryFilterChange={fn()}
      search=""
      onSearchChange={fn()}
      loading={false}
      error={null}
      onRetry={fn()}
      onCreate={fn()}
    />
  ),
})`,...w.input.parameters?.docs?.source}}},T.input.parameters={...T.input.parameters,docs:{...T.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: { locale: 'ru' },
  render: () => (
    <ProviderCatalogGrid
      descriptors={[HETZNER_DESC, SPRINTBOX_DESC, CLOUDFLARE_DESC, PLUGIN_DESC]}
      allDescriptors={[HETZNER_DESC, SPRINTBOX_DESC, CLOUDFLARE_DESC, PLUGIN_DESC]}
      categoryFilter="all"
      onCategoryFilterChange={fn()}
      search=""
      onSearchChange={fn()}
      loading={false}
      error={null}
      onRetry={fn()}
      onCreate={fn()}
    />
  ),
})`,...T.input.parameters?.docs?.source}}},E.input.parameters={...E.input.parameters,docs:{...E.input.parameters?.docs,source:{originalSource:`meta.story({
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
      categoryFilter="all"
      onCategoryFilterChange={fn()}
      search=""
      onSearchChange={fn()}
      loading={false}
      error={null}
      onRetry={fn()}
      onCreate={fn()}
    />
  ),
})`,...E.input.parameters?.docs?.source}}},D.input.parameters={...D.input.parameters,docs:{...D.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () => (
    <div className="flex flex-col gap-6">
      <ProviderCatalogGrid
        descriptors={[]}
        allDescriptors={[]}
        categoryFilter="all"
        onCategoryFilterChange={fn()}
        search=""
        onSearchChange={fn()}
        loading
        error={null}
        onRetry={fn()}
        onCreate={fn()}
      />
      <ProviderCatalogGrid
        descriptors={[]}
        allDescriptors={MOCK_PROVIDER_CATALOG}
        categoryFilter="dns"
        onCategoryFilterChange={fn()}
        search="missing"
        onSearchChange={fn()}
        loading={false}
        error={null}
        onRetry={fn()}
        onCreate={fn()}
      />
      <ProviderCatalogGrid
        descriptors={[]}
        allDescriptors={[]}
        categoryFilter="all"
        onCategoryFilterChange={fn()}
        search=""
        onSearchChange={fn()}
        loading={false}
        error="500: failed to load provider catalog"
        onRetry={fn()}
        onCreate={fn()}
      />
    </div>
  ),
})`,...D.input.parameters?.docs?.source}}}})))()}k();export{D as CatalogLoadingAndErrorStates,E as CatalogMobileViewport,C as CloudflareCard,w as FullCatalogGridDesktop,T as FullCatalogGridRussian,S as SprintboxCard,O as __namedExportsOrder};