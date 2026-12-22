import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-DT5qyXAh.js";import{i as a,r as o,t as s}from"./handlers-DH29knHy.js";import{a as c,i as l}from"./fixturesProviders-Bfir8aXh.js";import{c as u,r as d}from"./fixtures-CIl3XDD7.js";import{a as f,i as p}from"./providers-zArHCvMV.js";var m,h,g,_,v,y,b,x,S,C,w,T,E,D,O,k,A,j,M;function N(){return(N=e((()=>{n(),u(),o(),i(),f(),t(),{expect:m,fn:h,screen:g,within:_}=__STORYBOOK_MODULE_TEST__,v=c.find(e=>e.kind===`hetzner`),y=c.find(e=>e.kind===`sprintbox`),b=c.find(e=>e.kind===`webdock`),x=c.find(e=>e.kind===`cloudflare`),S=l[1],C=r.meta({title:`Providers/ProviderConfigDialog`,component:p,parameters:{useMsw:!0},args:{mode:`create`,open:!0,descriptor:v,onOpenChange:h()},beforeEach({msw:e}){a(),e.use(...s)}}),w=C.story({play:async()=>{let e=await g.findByRole(`dialog`);await m(_(e).getByTestId(`provider-logo-hetzner`)).toBeVisible(),await m(_(e).getByText(`Optional`)).toBeVisible();let t=await _(e).findByLabelText(/API Token/i);await m(t).toHaveAttribute(`autocomplete`,`new-password`),await m(_(e).queryByLabelText(/API Base URL/i)).not.toBeInTheDocument()}}),T=C.story({args:{mode:`create`,open:!0,descriptor:y,onOpenChange:h()},play:async({userEvent:e})=>{let t=await g.findByRole(`dialog`);await m(_(t).getByTestId(`provider-logo-sprintbox`)).toBeVisible(),await m(_(t).getByLabelText(/Account Login \(AUTH-LOGIN\)/i)).toBeVisible(),await m(_(t).getByLabelText(/API Key \(AUTH-KEY\)/i)).toBeVisible(),await m(_(t).getByTestId(`sprintbox-credentials-note`)).toBeVisible();let n=await _(t).findByRole(`button`,{name:/Advanced options \(1\)/i});await m(n).toHaveAttribute(`aria-expanded`,`false`),await e.click(n),await m(_(t).getByLabelText(/API Base URL/i)).toBeVisible(),await m(_(t).queryByLabelText(/Auth Scheme/i)).not.toBeInTheDocument()}}),E=C.story({args:{mode:`create`,open:!0,descriptor:b,onOpenChange:h()},play:async({userEvent:e})=>{let t=await g.findByRole(`dialog`);await m(_(t).getByTestId(`provider-logo-webdock`)).toBeVisible(),await m(_(t).getByTestId(`webdock-credentials-note`)).toBeVisible();let n=await _(t).findByLabelText(/API Token/i);await m(n).toHaveAttribute(`autocomplete`,`new-password`),await e.type(n,`example-webdock-token`),await e.click(_(t).getByRole(`button`,{name:/Test Connection/i}));let r=await _(t).findByTestId(`provider-test-result`);await m(_(r).getByText(`Connection verified`)).toBeVisible(),await m(_(r).getByText(/Webdock API reachable/i)).toBeVisible()}}),D=C.story({args:{mode:`edit`,open:!0,provider:{id:12,name:`webdock-dk`,kind:`webdock`,category:`vm`,configured_keys:[`api_token`,`base_url`],public_config:{base_url:`https://proxy.example.com/webdock/v1`},created_at:`2026-11-10T08:00:00Z`,updated_at:`2026-12-01T12:00:00Z`},descriptor:b,onOpenChange:h(),onUpdated:h()},play:async()=>{let e=await g.findByRole(`dialog`);await m(_(e).getByTestId(`provider-logo-webdock`)).toBeVisible(),await m(_(e).getByTestId(`saved-secret-api_token`)).toBeVisible(),await m(_(e).getByTestId(`webdock-credentials-note`)).toBeVisible(),await m(_(e).getByRole(`button`,{name:`Save Changes`})).toBeDisabled();let t=await _(e).findByRole(`button`,{name:/Advanced options \(1\)/i});await m(t).toHaveAttribute(`aria-expanded`,`true`),await m(_(e).getByLabelText(/API Base URL/i)).toHaveValue(`https://proxy.example.com/webdock/v1`)}}),O=C.story({args:{mode:`create`,open:!0,descriptor:x,onOpenChange:h()},play:async({userEvent:e})=>{let t=await g.findByRole(`dialog`);await m(_(t).getByTestId(`cloudflare-token-scopes-note`)).toBeVisible(),await m(_(t).getByRole(`button`,{name:`Load zones`})).toBeDisabled(),await e.type(_(t).getByLabelText(/API Token/i),`example-cf-token`),await e.click(_(t).getByRole(`button`,{name:`Load zones`})),await m(await _(t).findByText(/3 available/i)).toBeVisible(),await e.click(_(t).getByLabelText(/Default Zone/i)),await e.click(await g.findByRole(`option`,{name:/edge\.example\.com/i})),await e.click(_(t).getByRole(`button`,{name:/Test Connection/i}));let n=await _(t).findByTestId(`provider-test-result`);await m(_(n).getByText(`Connection verified`)).toBeVisible(),await m(_(n).getByText(/Cloudflare zone zone-example-002 accessible/i)).toBeVisible(),await m(_(n).queryByText(/\d+\s*ms/i)).not.toBeInTheDocument()}}),k=C.story({args:{mode:`edit`,open:!0,provider:S,descriptor:x,boundNodes:d.slice(0,1),onOpenChange:h(),onUpdated:h()},play:async({userEvent:e})=>{let t=await g.findByRole(`dialog`);await m(_(t).getByTestId(`saved-secret-api_token`)).toBeVisible(),await m(_(t).getByTestId(`cloudflare-token-scopes-note`)).toBeVisible(),await m(_(t).getByRole(`button`,{name:`Save Changes`})).toBeDisabled(),await m(await _(t).findByText(/3 available/i)).toBeVisible(),await e.click(_(t).getByLabelText(/Default Zone/i)),await e.click(await g.findByRole(`option`,{name:/edge\.example\.com/i})),await m(_(t).getByRole(`button`,{name:`Save Changes`})).toBeEnabled(),await e.click(_(t).getByRole(`button`,{name:/Test Connection/i}));let n=await _(t).findByTestId(`provider-test-result`);await m(_(n).getByText(`Connection verified`)).toBeVisible()}}),A=C.story({args:{mode:`edit`,open:!0,provider:{id:99,name:`legacy-manual-vm`,kind:`manual`,category:`vm`,configured_keys:[],public_config:{},created_at:`2026-11-01T00:00:00Z`,updated_at:`2026-11-01T00:00:00Z`},descriptor:void 0,catalogLoading:!1,onOpenChange:h()},play:async()=>{let e=await g.findByRole(`dialog`);await m(_(e).getByTestId(`provider-bound-nodes-zero`)).toHaveTextContent(`0`),await m(_(e).getByTestId(`provider-bound-nodes-zero`).className).toContain(`waygate-pill`),await m(_(e).getByText(`Provider schema unavailable`)).toBeVisible(),await m(_(e).getByRole(`button`,{name:/Test Connection/i})).toBeDisabled()}}),j=C.story({args:{mode:`edit`,open:!0,provider:S,descriptor:void 0,catalogLoading:!1,catalogError:`500: failed to load provider catalog`,onRetryCatalog:h(),onOpenChange:h()},play:async()=>{let e=await g.findByRole(`dialog`);await m(_(e).getByText(`Failed to load provider schema`)).toBeVisible(),await m(_(e).getByRole(`button`,{name:`Retry`})).toBeVisible()}}),M=[`CreateHetzner`,`CreateSprintboxExpandedAdvanced`,`CreateWebdockWithTest`,`EditWebdockSavedSecret`,`CreateCloudflareWithZoneSelectionAndTest`,`EditCloudflareUpdateZoneOnly`,`EditLegacyDescriptorMissing`,`EditCatalogLoadError`],w.input.parameters={...w.input.parameters,docs:{...w.input.parameters?.docs,source:{originalSource:`meta.story({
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
    await expect(within(dialog).getByLabelText(/Account Login \\(AUTH-LOGIN\\)/i)).toBeVisible();
    await expect(within(dialog).getByLabelText(/API Key \\(AUTH-KEY\\)/i)).toBeVisible();
    await expect(within(dialog).getByTestId('sprintbox-credentials-note')).toBeVisible();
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
    descriptor: WEBDOCK_DESC,
    onOpenChange: fn(),
  },
  play: async ({ userEvent }) => {
    const dialog = await screen.findByRole('dialog');
    await expect(within(dialog).getByTestId('provider-logo-webdock')).toBeVisible();
    await expect(within(dialog).getByTestId('webdock-credentials-note')).toBeVisible();
    const tokenInput = await within(dialog).findByLabelText(/API Token/i);
    await expect(tokenInput).toHaveAttribute('autocomplete', 'new-password');
    await userEvent.type(tokenInput, 'example-webdock-token');
    await userEvent.click(within(dialog).getByRole('button', { name: /Test Connection/i }));
    const banner = await within(dialog).findByTestId('provider-test-result');
    await expect(within(banner).getByText('Connection verified')).toBeVisible();
    await expect(within(banner).getByText(/Webdock API reachable/i)).toBeVisible();
  },
})`,...E.input.parameters?.docs?.source}}},D.input.parameters={...D.input.parameters,docs:{...D.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    mode: 'edit',
    open: true,
    provider: {
      id: 12,
      name: 'webdock-dk',
      kind: 'webdock',
      category: 'vm',
      configured_keys: ['api_token', 'base_url'],
      public_config: { base_url: 'https://proxy.example.com/webdock/v1' },
      created_at: '2026-11-10T08:00:00Z',
      updated_at: '2026-12-01T12:00:00Z',
    },
    descriptor: WEBDOCK_DESC,
    onOpenChange: fn(),
    onUpdated: fn(),
  },
  play: async () => {
    const dialog = await screen.findByRole('dialog');
    await expect(within(dialog).getByTestId('provider-logo-webdock')).toBeVisible();
    await expect(within(dialog).getByTestId('saved-secret-api_token')).toBeVisible();
    await expect(within(dialog).getByTestId('webdock-credentials-note')).toBeVisible();
    await expect(within(dialog).getByRole('button', { name: 'Save Changes' })).toBeDisabled();
    const advToggle = await within(dialog).findByRole('button', { name: /Advanced options \\(1\\)/i });
    await expect(advToggle).toHaveAttribute('aria-expanded', 'true');
    await expect(within(dialog).getByLabelText(/API Base URL/i)).toHaveValue(
      'https://proxy.example.com/webdock/v1',
    );
  },
})`,...D.input.parameters?.docs?.source}}},O.input.parameters={...O.input.parameters,docs:{...O.input.parameters?.docs,source:{originalSource:`meta.story({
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
})`,...O.input.parameters?.docs?.source}}},k.input.parameters={...k.input.parameters,docs:{...k.input.parameters?.docs,source:{originalSource:`meta.story({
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
})`,...k.input.parameters?.docs?.source}}},A.input.parameters={...A.input.parameters,docs:{...A.input.parameters?.docs,source:{originalSource:`meta.story({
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
    await expect(within(dialog).getByTestId('provider-bound-nodes-zero')).toHaveTextContent('0');
    await expect(within(dialog).getByTestId('provider-bound-nodes-zero').className).toContain('waygate-pill');
    await expect(within(dialog).getByText('Provider schema unavailable')).toBeVisible();
    await expect(within(dialog).getByRole('button', { name: /Test Connection/i })).toBeDisabled();
  },
})`,...A.input.parameters?.docs?.source}}},j.input.parameters={...j.input.parameters,docs:{...j.input.parameters?.docs,source:{originalSource:`meta.story({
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
})`,...j.input.parameters?.docs?.source}}}})))()}N();export{O as CreateCloudflareWithZoneSelectionAndTest,w as CreateHetzner,T as CreateSprintboxExpandedAdvanced,E as CreateWebdockWithTest,j as EditCatalogLoadError,k as EditCloudflareUpdateZoneOnly,A as EditLegacyDescriptorMissing,D as EditWebdockSavedSecret,M as __namedExportsOrder};