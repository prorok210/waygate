import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-CvZDnvOQ.js";import{t as a}from"./jsx-runtime-DclU3Yl9.js";import{a as o}from"./fixturesProviders-Bfir8aXh.js";import{c as s}from"./fixtures-CIl3XDD7.js";import{i as c,n as l,r as u,t as d}from"./ProviderCatalogGrid-BwO5G68r.js";var f,p,m,h,g,_,v,y,b,x,S,C,w,T,E,D,O,k,A;function j(){return(j=e((()=>{n(),s(),i(),c(),l(),f=a(),t(),{expect:p,fn:m,screen:h,within:g}=__STORYBOOK_MODULE_TEST__,_=o.find(e=>e.kind===`hetzner`),v=o.find(e=>e.kind===`sprintbox`),y=o.find(e=>e.kind===`webdock`),b=o.find(e=>e.kind===`cloudflare`),x={kind:`example-vm`,display_name:`Example Cloud Plugin`,category:`vm`,source:`plugin`,description:`External JSON-over-stdio cloud VM provider plugin with automated IP allocation.`,capabilities:{can_allocate_ip:!0,can_rotate_ip:!0,can_reboot_server:!0,can_discover_servers:!0,can_manage_dns:!1,requires_manual_ip:!1},fields:[{key:`api_token`,label:`API Token`,type:`password`,required:!0,secret:!0}]},S=r.meta({title:`Providers/ProviderCatalogCard`,component:u,args:{descriptor:v,onCreate:m()}}),C=S.story({decorators:[e=>(0,f.jsx)(`div`,{className:`max-w-sm`,children:(0,f.jsx)(e,{})})],play:async({canvasElement:e,userEvent:t})=>{let n=g(e);await p(n.getByTestId(`provider-logo-sprintbox`)).toBeVisible(),await p(n.getByRole(`button`,{name:`Create`})).toBeVisible(),await p(n.getByText(`Server Discovery`)).toBeVisible(),await p(n.getByText(`Reboot VM`)).toBeVisible(),await p(n.getByText(`Manual IP Input`)).toBeVisible(),await p(n.queryByText(`Allocate IP`)).not.toBeInTheDocument(),await p(n.queryByText(`VM / IP`)).not.toBeInTheDocument(),await p(n.queryByText(`Built-in`)).not.toBeInTheDocument(),await p(n.queryByText(/Configured/i)).not.toBeInTheDocument(),await t.click(n.getByTestId(`capability-badge-discover_servers`)),await p(await h.findByTestId(`capability-help-discover_servers`)).toBeVisible()}}),w=S.story({args:{descriptor:y},decorators:[e=>(0,f.jsx)(`div`,{className:`max-w-sm`,children:(0,f.jsx)(e,{})})],play:async({canvasElement:e})=>{let t=g(e);await p(t.getByTestId(`provider-logo-webdock`)).toBeVisible(),await p(t.getByRole(`button`,{name:`Create`})).toBeVisible(),await p(t.getByText(`Server Discovery`)).toBeVisible(),await p(t.getByText(`Reboot VM`)).toBeVisible(),await p(t.getByText(`Manual IP Input`)).toBeVisible(),await p(t.queryByText(`Allocate IP`)).not.toBeInTheDocument()}}),T=S.story({args:{descriptor:b},decorators:[e=>(0,f.jsx)(`div`,{className:`max-w-sm`,children:(0,f.jsx)(e,{})})],play:async({canvasElement:e})=>{let t=g(e);await p(t.getByTestId(`provider-logo-cloudflare`)).toBeVisible(),await p(t.getByText(`Manage DNS`)).toBeVisible(),await p(t.getByRole(`button`,{name:`Create`})).toBeVisible(),await p(t.queryByRole(`button`,{name:/^Update$/i})).not.toBeInTheDocument()}}),E=S.story({render:()=>(0,f.jsx)(d,{descriptors:[_,v,y,b,x],search:``,onSearchChange:m(),loading:!1,error:null,onRetry:m(),onCreate:m()})}),D=S.story({globals:{locale:`ru`},render:()=>(0,f.jsx)(d,{descriptors:[_,v,y,b,x],search:``,onSearchChange:m(),loading:!1,error:null,onRetry:m(),onCreate:m()})}),O=S.story({decorators:[e=>(0,f.jsx)(`div`,{className:`w-[358px]`,children:(0,f.jsx)(e,{})})],render:()=>(0,f.jsx)(d,{descriptors:[_,v,y,b],search:``,onSearchChange:m(),loading:!1,error:null,onRetry:m(),onCreate:m()})}),k=S.story({render:()=>(0,f.jsxs)(`div`,{className:`flex flex-col gap-6`,children:[(0,f.jsx)(d,{descriptors:[],search:``,onSearchChange:m(),loading:!0,error:null,onRetry:m(),onCreate:m()}),(0,f.jsx)(d,{descriptors:[],search:`missing`,onSearchChange:m(),loading:!1,error:null,onRetry:m(),onCreate:m()}),(0,f.jsx)(d,{descriptors:[],search:``,onSearchChange:m(),loading:!1,error:`500: failed to load provider catalog`,onRetry:m(),onCreate:m()})]})}),A=[`SprintboxCard`,`WebdockCard`,`CloudflareCard`,`FullCatalogGridDesktop`,`FullCatalogGridRussian`,`CatalogMobileViewport`,`CatalogLoadingAndErrorStates`],C.input.parameters={...C.input.parameters,docs:{...C.input.parameters?.docs,source:{originalSource:`meta.story({
  decorators: [
    (Story) => (
      <div className="max-w-sm">
        <Story />
      </div>
    ),
  ],
  play: async ({ canvasElement, userEvent }) => {
    const canvas = within(canvasElement);
    await expect(canvas.getByTestId('provider-logo-sprintbox')).toBeVisible();
    await expect(canvas.getByRole('button', { name: 'Create' })).toBeVisible();
    await expect(canvas.getByText('Server Discovery')).toBeVisible();
    await expect(canvas.getByText('Reboot VM')).toBeVisible();
    await expect(canvas.getByText('Manual IP Input')).toBeVisible();
    await expect(canvas.queryByText('Allocate IP')).not.toBeInTheDocument();
    await expect(canvas.queryByText('VM / IP')).not.toBeInTheDocument();
    await expect(canvas.queryByText('Built-in')).not.toBeInTheDocument();
    await expect(canvas.queryByText(/Configured/i)).not.toBeInTheDocument();

    await userEvent.click(canvas.getByTestId('capability-badge-discover_servers'));
    await expect(await screen.findByTestId('capability-help-discover_servers')).toBeVisible();
  },
})`,...C.input.parameters?.docs?.source}}},w.input.parameters={...w.input.parameters,docs:{...w.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    descriptor: WEBDOCK_DESC,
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
    await expect(canvas.getByTestId('provider-logo-webdock')).toBeVisible();
    await expect(canvas.getByRole('button', { name: 'Create' })).toBeVisible();
    await expect(canvas.getByText('Server Discovery')).toBeVisible();
    await expect(canvas.getByText('Reboot VM')).toBeVisible();
    await expect(canvas.getByText('Manual IP Input')).toBeVisible();
    await expect(canvas.queryByText('Allocate IP')).not.toBeInTheDocument();
  },
})`,...w.input.parameters?.docs?.source}}},T.input.parameters={...T.input.parameters,docs:{...T.input.parameters?.docs,source:{originalSource:`meta.story({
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
    await expect(canvas.queryByRole('button', { name: /^Update$/i })).not.toBeInTheDocument();
  },
})`,...T.input.parameters?.docs?.source}}},E.input.parameters={...E.input.parameters,docs:{...E.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () => (
    <ProviderCatalogGrid
      descriptors={[HETZNER_DESC, SPRINTBOX_DESC, WEBDOCK_DESC, CLOUDFLARE_DESC, PLUGIN_DESC]}
      search=""
      onSearchChange={fn()}
      loading={false}
      error={null}
      onRetry={fn()}
      onCreate={fn()}
    />
  ),
})`,...E.input.parameters?.docs?.source}}},D.input.parameters={...D.input.parameters,docs:{...D.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: { locale: 'ru' },
  render: () => (
    <ProviderCatalogGrid
      descriptors={[HETZNER_DESC, SPRINTBOX_DESC, WEBDOCK_DESC, CLOUDFLARE_DESC, PLUGIN_DESC]}
      search=""
      onSearchChange={fn()}
      loading={false}
      error={null}
      onRetry={fn()}
      onCreate={fn()}
    />
  ),
})`,...D.input.parameters?.docs?.source}}},O.input.parameters={...O.input.parameters,docs:{...O.input.parameters?.docs,source:{originalSource:`meta.story({
  decorators: [
    (Story) => (
      <div className="w-[358px]">
        <Story />
      </div>
    ),
  ],
  render: () => (
    <ProviderCatalogGrid
      descriptors={[HETZNER_DESC, SPRINTBOX_DESC, WEBDOCK_DESC, CLOUDFLARE_DESC]}
      search=""
      onSearchChange={fn()}
      loading={false}
      error={null}
      onRetry={fn()}
      onCreate={fn()}
    />
  ),
})`,...O.input.parameters?.docs?.source}}},k.input.parameters={...k.input.parameters,docs:{...k.input.parameters?.docs,source:{originalSource:`meta.story({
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
})`,...k.input.parameters?.docs?.source}}}})))()}j();export{k as CatalogLoadingAndErrorStates,O as CatalogMobileViewport,T as CloudflareCard,E as FullCatalogGridDesktop,D as FullCatalogGridRussian,C as SprintboxCard,w as WebdockCard,A as __namedExportsOrder};