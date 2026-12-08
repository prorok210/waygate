import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{D as t,E as n}from"./emotion-EJbHKSKA.js";import{Ct as r,Et as i,Ft as a,Nt as o,Pt as s,T as c,a as l,i as u,n as d,o as f,t as p,w as m}from"./preview-TDBMn0s1.js";var h,g,_,v,y,b,x,S,C,w,T,E,D,O,k,A;function j(){return(j=e((()=>{n(),a(),i(),l(),p(),c(),t(),{expect:h,fn:g,screen:_,within:v}=__STORYBOOK_MODULE_TEST__,y=s.find(e=>e.kind===`hetzner`),b=s.find(e=>e.kind===`sprintbox`),x=s.find(e=>e.kind===`cloudflare`),S=o[1],C=d.meta({title:`Providers/ProviderConfigDialog`,component:m,args:{mode:`create`,open:!0,descriptor:y,onOpenChange:g()},beforeEach({msw:e}){f(),e.use(...u)}}),w=C.story({play:async()=>{let e=await _.findByRole(`dialog`);await h(v(e).getByTestId(`provider-logo-hetzner`)).toBeVisible();let t=await v(e).findByLabelText(/API Token/i);await h(t).toHaveAttribute(`autocomplete`,`new-password`),await h(v(e).queryByLabelText(/API Base URL/i)).not.toBeInTheDocument()}}),T=C.story({args:{mode:`create`,open:!0,descriptor:b,onOpenChange:g()},play:async({userEvent:e})=>{let t=await _.findByRole(`dialog`);await h(v(t).getByTestId(`provider-logo-sprintbox`)).toBeVisible();let n=await v(t).findByRole(`button`,{name:/Advanced options/i});await h(n).toHaveAttribute(`aria-expanded`,`false`),await e.click(n),await h(v(t).getByLabelText(/Auth Scheme/i)).toBeVisible()}}),E=C.story({args:{mode:`create`,open:!0,descriptor:x,onOpenChange:g()},play:async({userEvent:e})=>{let t=await _.findByRole(`dialog`);await e.type(v(t).getByLabelText(/API Token/i),`example-cf-token`),await e.type(v(t).getByLabelText(/Default Zone ID/i),`zone-example-001`),await e.click(v(t).getByRole(`button`,{name:/Test Connection/i}));let n=await v(t).findByTestId(`provider-test-result`);await h(v(n).getByText(`Connection verified`)).toBeVisible(),await h(v(n).getByText(`example.com (zone-example-001)`)).toBeVisible()}}),D=C.story({args:{mode:`edit`,open:!0,provider:S,descriptor:x,boundNodes:r.slice(0,1),onOpenChange:g(),onUpdated:g()},play:async({userEvent:e})=>{let t=await _.findByRole(`dialog`);await h(v(t).getByTestId(`saved-secret-api_token`)).toBeVisible(),await h(v(t).getByRole(`button`,{name:`Save Changes`})).toBeDisabled();let n=v(t).getByLabelText(/Default Zone ID/i);await e.clear(n),await e.type(n,`zone-example-002`),await h(v(t).getByRole(`button`,{name:`Save Changes`})).toBeEnabled(),await e.click(v(t).getByRole(`button`,{name:/Test Connection/i}));let r=await v(t).findByTestId(`provider-test-result`);await h(v(r).getByText(`Connection verified`)).toBeVisible()}}),O=C.story({args:{mode:`edit`,open:!0,provider:{id:99,name:`legacy-manual-vm`,kind:`manual`,category:`vm`,configured_keys:[],public_config:{},created_at:`2026-11-01T00:00:00Z`,updated_at:`2026-11-01T00:00:00Z`},descriptor:void 0,catalogLoading:!1,onOpenChange:g()},play:async()=>{let e=await _.findByRole(`dialog`);await h(v(e).getByText(`Provider schema unavailable`)).toBeVisible(),await h(v(e).getByRole(`button`,{name:/Test Connection/i})).toBeDisabled()}}),k=C.story({args:{mode:`edit`,open:!0,provider:S,descriptor:void 0,catalogLoading:!1,catalogError:`500: failed to load provider catalog`,onRetryCatalog:g(),onOpenChange:g()},play:async()=>{let e=await _.findByRole(`dialog`);await h(v(e).getByText(`Failed to load provider schema`)).toBeVisible(),await h(v(e).getByRole(`button`,{name:`Retry`})).toBeVisible()}}),A=[`CreateHetzner`,`CreateSprintboxExpandedAdvanced`,`CreateCloudflareWithConnectionTest`,`EditCloudflareUpdateZoneOnly`,`EditLegacyDescriptorMissing`,`EditCatalogLoadError`],w.input.parameters={...w.input.parameters,docs:{...w.input.parameters?.docs,source:{originalSource:`meta.story({
  play: async () => {
    const dialog = await screen.findByRole('dialog');
    await expect(within(dialog).getByTestId('provider-logo-hetzner')).toBeVisible();
    const tokenInput = await within(dialog).findByLabelText(/API Token/i);
    await expect(tokenInput).toHaveAttribute('autocomplete', 'new-password');
    await expect(within(dialog).queryByLabelText(/API Base URL/i)).not.toBeInTheDocument();
  },
})`,...w.input.parameters?.docs?.source}}},T.input.parameters={...T.input.parameters,docs:{...T.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    mode: 'create',
    open: true,
    descriptor: SPRINTBOX_DESC,
    onOpenChange: fn(),
  },
  play: async ({ userEvent }) => {
    const dialog = await screen.findByRole('dialog');
    await expect(within(dialog).getByTestId('provider-logo-sprintbox')).toBeVisible();
    const toggle = await within(dialog).findByRole('button', { name: /Advanced options/i });
    await expect(toggle).toHaveAttribute('aria-expanded', 'false');
    await userEvent.click(toggle);
    await expect(within(dialog).getByLabelText(/Auth Scheme/i)).toBeVisible();
  },
})`,...T.input.parameters?.docs?.source}}},E.input.parameters={...E.input.parameters,docs:{...E.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    mode: 'create',
    open: true,
    descriptor: CF_DESC,
    onOpenChange: fn(),
  },
  play: async ({ userEvent }) => {
    const dialog = await screen.findByRole('dialog');
    await userEvent.type(within(dialog).getByLabelText(/API Token/i), 'example-cf-token');
    await userEvent.type(within(dialog).getByLabelText(/Default Zone ID/i), 'zone-example-001');
    await userEvent.click(within(dialog).getByRole('button', { name: /Test Connection/i }));
    const banner = await within(dialog).findByTestId('provider-test-result');
    await expect(within(banner).getByText('Connection verified')).toBeVisible();
    await expect(within(banner).getByText('example.com (zone-example-001)')).toBeVisible();
  },
})`,...E.input.parameters?.docs?.source}}},D.input.parameters={...D.input.parameters,docs:{...D.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    mode: 'edit',
    open: true,
    provider: CF_PROVIDER,
    descriptor: CF_DESC,
    boundNodes: MOCK_NODES.slice(0, 1),
    onOpenChange: fn(),
    onUpdated: fn(),
  },
  play: async ({ userEvent }) => {
    const dialog = await screen.findByRole('dialog');
    await expect(within(dialog).getByTestId('saved-secret-api_token')).toBeVisible();
    await expect(within(dialog).getByRole('button', { name: 'Save Changes' })).toBeDisabled();
    const zoneInput = within(dialog).getByLabelText(/Default Zone ID/i);
    await userEvent.clear(zoneInput);
    await userEvent.type(zoneInput, 'zone-example-002');
    await expect(within(dialog).getByRole('button', { name: 'Save Changes' })).toBeEnabled();
    await userEvent.click(within(dialog).getByRole('button', { name: /Test Connection/i }));
    const banner = await within(dialog).findByTestId('provider-test-result');
    await expect(within(banner).getByText('Connection verified')).toBeVisible();
  },
})`,...D.input.parameters?.docs?.source}}},O.input.parameters={...O.input.parameters,docs:{...O.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    mode: 'edit',
    open: true,
    provider: {
      id: 99,
      name: 'legacy-manual-vm',
      kind: 'manual',
      category: 'vm',
      configured_keys: [],
      public_config: {},
      created_at: '2026-11-01T00:00:00Z',
      updated_at: '2026-11-01T00:00:00Z',
    },
    descriptor: undefined,
    catalogLoading: false,
    onOpenChange: fn(),
  },
  play: async () => {
    const dialog = await screen.findByRole('dialog');
    await expect(within(dialog).getByText('Provider schema unavailable')).toBeVisible();
    await expect(within(dialog).getByRole('button', { name: /Test Connection/i })).toBeDisabled();
  },
})`,...O.input.parameters?.docs?.source}}},k.input.parameters={...k.input.parameters,docs:{...k.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    mode: 'edit',
    open: true,
    provider: CF_PROVIDER,
    descriptor: undefined,
    catalogLoading: false,
    catalogError: '500: failed to load provider catalog',
    onRetryCatalog: fn(),
    onOpenChange: fn(),
  },
  play: async () => {
    const dialog = await screen.findByRole('dialog');
    await expect(within(dialog).getByText('Failed to load provider schema')).toBeVisible();
    await expect(within(dialog).getByRole('button', { name: 'Retry' })).toBeVisible();
  },
})`,...k.input.parameters?.docs?.source}}}})))()}j();export{E as CreateCloudflareWithConnectionTest,w as CreateHetzner,T as CreateSprintboxExpandedAdvanced,k as EditCatalogLoadError,D as EditCloudflareUpdateZoneOnly,O as EditLegacyDescriptorMissing,A as __namedExportsOrder};