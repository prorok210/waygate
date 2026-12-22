import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-BkNuQHf7.js";import{t as a}from"./jsx-runtime-DclU3Yl9.js";import{i as o,r as s}from"./fixturesProviders-Br1cTcGi.js";import{c}from"./fixtures-D6Ap_CZX.js";import{i as l,n as u,r as d,t as f}from"./ProviderCatalogGrid-kHLYafb1.js";var p,m,h,g,_,v,y,b,x,S,C,w,T;function E(){return(E=e((()=>{n(),o(),c(),i(),l(),u(),p=a(),t(),{expect:m,fn:h,screen:g,within:_}=__STORYBOOK_MODULE_TEST__,v=s.find(e=>e.kind===`cloudflare`),y=r.meta({title:`Providers/ProviderCatalogCard`,component:d,args:{descriptor:v,onCreate:h()}}),b=y.story({decorators:[e=>(0,p.jsx)(`div`,{className:`max-w-sm`,children:(0,p.jsx)(e,{})})],play:async({canvasElement:e,userEvent:t})=>{let n=_(e);await m(n.getByTestId(`provider-logo-cloudflare`)).toBeVisible(),await m(n.getByText(`Manage DNS`)).toBeVisible(),await m(n.getByText(`DNS TXT (ACME)`)).toBeVisible(),await m(n.getByRole(`button`,{name:`Create`})).toBeVisible(),await t.click(n.getByTestId(`capability-badge-manage_dns`)),await m(await g.findByTestId(`capability-help-manage_dns`)).toBeVisible()}}),x=y.story({render:()=>(0,p.jsx)(f,{descriptors:[v],search:``,onSearchChange:h(),loading:!1,error:null,onRetry:h(),onCreate:h()})}),S=y.story({globals:{locale:`ru`},render:()=>(0,p.jsx)(f,{descriptors:[v],search:``,onSearchChange:h(),loading:!1,error:null,onRetry:h(),onCreate:h()})}),C=y.story({decorators:[e=>(0,p.jsx)(`div`,{className:`w-[358px]`,children:(0,p.jsx)(e,{})})],render:()=>(0,p.jsx)(f,{descriptors:[v],search:``,onSearchChange:h(),loading:!1,error:null,onRetry:h(),onCreate:h()})}),w=y.story({render:()=>(0,p.jsxs)(`div`,{className:`flex flex-col gap-6`,children:[(0,p.jsx)(f,{descriptors:[],search:``,onSearchChange:h(),loading:!0,error:null,onRetry:h(),onCreate:h()}),(0,p.jsx)(f,{descriptors:[],search:`missing`,onSearchChange:h(),loading:!1,error:null,onRetry:h(),onCreate:h()}),(0,p.jsx)(f,{descriptors:[],search:``,onSearchChange:h(),loading:!1,error:`500: failed to load provider catalog`,onRetry:h(),onCreate:h()})]})}),T=[`CloudflareCard`,`FullCatalogGridDesktop`,`FullCatalogGridRussian`,`CatalogMobileViewport`,`CatalogLoadingAndErrorStates`],b.input.parameters={...b.input.parameters,docs:{...b.input.parameters?.docs,source:{originalSource:`meta.story({
  decorators: [
    (Story) => (
      <div className="max-w-sm">
        <Story />
      </div>
    ),
  ],
  play: async ({ canvasElement, userEvent }) => {
    const canvas = within(canvasElement);
    await expect(canvas.getByTestId('provider-logo-cloudflare')).toBeVisible();
    await expect(canvas.getByText('Manage DNS')).toBeVisible();
    await expect(canvas.getByText('DNS TXT (ACME)')).toBeVisible();
    await expect(canvas.getByRole('button', { name: 'Create' })).toBeVisible();

    await userEvent.click(canvas.getByTestId('capability-badge-manage_dns'));
    await expect(await screen.findByTestId('capability-help-manage_dns')).toBeVisible();
  },
})`,...b.input.parameters?.docs?.source}}},x.input.parameters={...x.input.parameters,docs:{...x.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () => (
    <ProviderCatalogGrid
      descriptors={[CLOUDFLARE_DESC]}
      search=""
      onSearchChange={fn()}
      loading={false}
      error={null}
      onRetry={fn()}
      onCreate={fn()}
    />
  ),
})`,...x.input.parameters?.docs?.source}}},S.input.parameters={...S.input.parameters,docs:{...S.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: { locale: 'ru' },
  render: () => (
    <ProviderCatalogGrid
      descriptors={[CLOUDFLARE_DESC]}
      search=""
      onSearchChange={fn()}
      loading={false}
      error={null}
      onRetry={fn()}
      onCreate={fn()}
    />
  ),
})`,...S.input.parameters?.docs?.source}}},C.input.parameters={...C.input.parameters,docs:{...C.input.parameters?.docs,source:{originalSource:`meta.story({
  decorators: [
    (Story) => (
      <div className="w-[358px]">
        <Story />
      </div>
    ),
  ],
  render: () => (
    <ProviderCatalogGrid
      descriptors={[CLOUDFLARE_DESC]}
      search=""
      onSearchChange={fn()}
      loading={false}
      error={null}
      onRetry={fn()}
      onCreate={fn()}
    />
  ),
})`,...C.input.parameters?.docs?.source}}},w.input.parameters={...w.input.parameters,docs:{...w.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () => (
    <div className="flex flex-col gap-6">
      <ProviderCatalogGrid
        descriptors={[]}
        search=""
        onSearchChange={fn()}
        loading
        error={null}
        onRetry={fn()}
        onCreate={fn()}
      />
      <ProviderCatalogGrid
        descriptors={[]}
        search="missing"
        onSearchChange={fn()}
        loading={false}
        error={null}
        onRetry={fn()}
        onCreate={fn()}
      />
      <ProviderCatalogGrid
        descriptors={[]}
        search=""
        onSearchChange={fn()}
        loading={false}
        error="500: failed to load provider catalog"
        onRetry={fn()}
        onCreate={fn()}
      />
    </div>
  ),
})`,...w.input.parameters?.docs?.source}}}})))()}E();export{w as CatalogLoadingAndErrorStates,C as CatalogMobileViewport,b as CloudflareCard,x as FullCatalogGridDesktop,S as FullCatalogGridRussian,T as __namedExportsOrder};