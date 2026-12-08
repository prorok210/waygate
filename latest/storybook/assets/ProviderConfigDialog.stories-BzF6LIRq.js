import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{D as t,E as n}from"./emotion-EJbHKSKA.js";import{Ft as r,It as i,Lt as a,Ot as o,T as s,Tt as c,a as l,i as u,n as d,o as f,t as p,w as m}from"./preview-D5jUAFjg.js";var h,g,_,v,y,b,x,S,C,w,T,E,D,O,k,A;function j(){return(j=e((()=>{n(),a(),o(),l(),p(),s(),t(),{expect:h,fn:g,screen:_,within:v}=__STORYBOOK_MODULE_TEST__,y=i.find(e=>e.kind===`hetzner`),b=i.find(e=>e.kind===`sprintbox`),x=i.find(e=>e.kind===`cloudflare`),S=r[1],C=d.meta({title:`Providers/ProviderConfigDialog`,component:m,args:{mode:`create`,open:!0,descriptor:y,onOpenChange:g()},beforeEach({msw:e}){f(),e.use(...u)}}),w=C.story({play:async()=>{let e=await _.findByRole(`dialog`);await h(v(e).getByTestId(`provider-logo-hetzner`)).toBeVisible(),await h(v(e).getByText(`Optional`)).toBeVisible();let t=await v(e).findByLabelText(/API Token/i);await h(t).toHaveAttribute(`autocomplete`,`new-password`),await h(v(e).queryByLabelText(/API Base URL/i)).not.toBeInTheDocument()}}),T=C.story({args:{mode:`create`,open:!0,descriptor:b,onOpenChange:g()},play:async({userEvent:e})=>{let t=await _.findByRole(`dialog`);await h(v(t).getByTestId(`provider-logo-sprintbox`)).toBeVisible();let n=await v(t).findByRole(`button`,{name:/Advanced options \(1\)/i});await h(n).toHaveAttribute(`aria-expanded`,`false`),await e.click(n),await h(v(t).getByLabelText(/API Base URL/i)).toBeVisible(),await h(v(t).queryByLabelText(/Auth Scheme/i)).not.toBeInTheDocument()}}),E=C.story({args:{mode:`create`,open:!0,descriptor:x,onOpenChange:g()},play:async({userEvent:e})=>{let t=await _.findByRole(`dialog`);await h(v(t).getByTestId(`cloudflare-token-scopes-note`)).toBeVisible(),await h(v(t).getByRole(`button`,{name:`Load zones`})).toBeDisabled(),await e.type(v(t).getByLabelText(/API Token/i),`example-cf-token`),await e.click(v(t).getByRole(`button`,{name:`Load zones`})),await h(await v(t).findByText(/3 available/i)).toBeVisible(),await e.click(v(t).getByLabelText(/Default Zone/i)),await e.click(await _.findByRole(`option`,{name:/edge\.example\.com/i})),await e.click(v(t).getByRole(`button`,{name:/Test Connection/i}));let n=await v(t).findByTestId(`provider-test-result`);await h(v(n).getByText(`Connection verified`)).toBeVisible(),await h(v(n).getByText(/Cloudflare zone zone-example-002 accessible/i)).toBeVisible(),await h(v(n).queryByText(/\d+\s*ms/i)).not.toBeInTheDocument()}}),D=C.story({args:{mode:`edit`,open:!0,provider:S,descriptor:x,boundNodes:c.slice(0,1),onOpenChange:g(),onUpdated:g()},play:async({userEvent:e})=>{let t=await _.findByRole(`dialog`);await h(v(t).getByTestId(`saved-secret-api_token`)).toBeVisible(),await h(v(t).getByTestId(`cloudflare-token-scopes-note`)).toBeVisible(),await h(v(t).getByRole(`button`,{name:`Save Changes`})).toBeDisabled(),await h(await v(t).findByText(/3 available/i)).toBeVisible(),await e.click(v(t).getByLabelText(/Default Zone/i)),await e.click(await _.findByRole(`option`,{name:/edge\.example\.com/i})),await h(v(t).getByRole(`button`,{name:`Save Changes`})).toBeEnabled(),await e.click(v(t).getByRole(`button`,{name:/Test Connection/i}));let n=await v(t).findByTestId(`provider-test-result`);await h(v(n).getByText(`Connection verified`)).toBeVisible()}}),O=C.story({args:{mode:`edit`,open:!0,provider:{id:99,name:`legacy-manual-vm`,kind:`manual`,category:`vm`,configured_keys:[],public_config:{},created_at:`2026-11-01T00:00:00Z`,updated_at:`2026-11-01T00:00:00Z`},descriptor:void 0,catalogLoading:!1,onOpenChange:g()},play:async()=>{let e=await _.findByRole(`dialog`);await h(v(e).getByText(`Provider schema unavailable`)).toBeVisible(),await h(v(e).getByRole(`button`,{name:/Test Connection/i})).toBeDisabled()}}),k=C.story({args:{mode:`edit`,open:!0,provider:S,descriptor:void 0,catalogLoading:!1,catalogError:`500: failed to load provider catalog`,onRetryCatalog:g(),onOpenChange:g()},play:async()=>{let e=await _.findByRole(`dialog`);await h(v(e).getByText(`Failed to load provider schema`)).toBeVisible(),await h(v(e).getByRole(`button`,{name:`Retry`})).toBeVisible()}}),A=[`CreateHetzner`,`CreateSprintboxExpandedAdvanced`,`CreateCloudflareWithZoneSelectionAndTest`,`EditCloudflareUpdateZoneOnly`,`EditLegacyDescriptorMissing`,`EditCatalogLoadError`],w.input.parameters={...w.input.parameters,docs:{...w.input.parameters?.docs,source:{originalSource:`meta.story({
  play: async () => {
    const dialog = await screen.findByRole('dialog');
    await expect(within(dialog).getByTestId('provider-logo-hetzner')).toBeVisible();
    await expect(within(dialog).getByText('Optional')).toBeVisible();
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
    const toggle = await within(dialog).findByRole('button', { name: /Advanced options \\(1\\)/i });
    await expect(toggle).toHaveAttribute('aria-expanded', 'false');
    await userEvent.click(toggle);
    await expect(within(dialog).getByLabelText(/API Base URL/i)).toBeVisible();
    await expect(within(dialog).queryByLabelText(/Auth Scheme/i)).not.toBeInTheDocument();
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
    await expect(within(dialog).getByTestId('cloudflare-token-scopes-note')).toBeVisible();
    await expect(within(dialog).getByRole('button', { name: 'Load zones' })).toBeDisabled();

    await userEvent.type(within(dialog).getByLabelText(/API Token/i), 'example-cf-token');
    await userEvent.click(within(dialog).getByRole('button', { name: 'Load zones' }));
    await expect(await within(dialog).findByText(/3 available/i)).toBeVisible();

    await userEvent.click(within(dialog).getByLabelText(/Default Zone/i));
    await userEvent.click(await screen.findByRole('option', { name: /edge\\.example\\.com/i }));

    await userEvent.click(within(dialog).getByRole('button', { name: /Test Connection/i }));
    const banner = await within(dialog).findByTestId('provider-test-result');
    await expect(within(banner).getByText('Connection verified')).toBeVisible();
    await expect(within(banner).getByText(/Cloudflare zone zone-example-002 accessible/i)).toBeVisible();
    await expect(within(banner).queryByText(/\\d+\\s*ms/i)).not.toBeInTheDocument();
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
    await expect(within(dialog).getByTestId('cloudflare-token-scopes-note')).toBeVisible();
    await expect(within(dialog).getByRole('button', { name: 'Save Changes' })).toBeDisabled();
    await expect(await within(dialog).findByText(/3 available/i)).toBeVisible();

    await userEvent.click(within(dialog).getByLabelText(/Default Zone/i));
    await userEvent.click(await screen.findByRole('option', { name: /edge\\.example\\.com/i }));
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
})`,...k.input.parameters?.docs?.source}}}})))()}j();export{E as CreateCloudflareWithZoneSelectionAndTest,w as CreateHetzner,T as CreateSprintboxExpandedAdvanced,k as EditCatalogLoadError,D as EditCloudflareUpdateZoneOnly,O as EditLegacyDescriptorMissing,A as __namedExportsOrder};