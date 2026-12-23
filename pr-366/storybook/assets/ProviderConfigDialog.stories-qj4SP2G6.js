import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-DqcdEqBc.js";import{i as a,r as o,t as s}from"./handlers-C9AH9lwO.js";import{i as c,n as l,r as u}from"./fixturesProviders-Br1cTcGi.js";import{a as d,d as f}from"./fixtures-sw2h_U4N.js";import{a as p,i as m}from"./providers-BqcrQdjP.js";var h,g,_,v,y,b,x,S,C,w,T,E,D;function O(){return(O=e((()=>{n(),c(),f(),o(),i(),p(),t(),{expect:h,fn:g,screen:_,within:v}=__STORYBOOK_MODULE_TEST__,y=u.find(e=>e.kind===`cloudflare`),b=l.find(e=>e.kind===`cloudflare`),x=r.meta({title:`Providers/ProviderConfigDialog`,component:m,parameters:{useMsw:!0},args:{mode:`create`,open:!0,descriptor:y,onOpenChange:g()},beforeEach({msw:e}){a(),e.use(...s)}}),S=x.story({args:{mode:`create`,open:!0,descriptor:y,onOpenChange:g()},play:async({userEvent:e})=>{let t=await _.findByRole(`dialog`);await h(v(t).getByTestId(`cloudflare-token-scopes-note`)).toBeVisible(),await h(v(t).queryByLabelText(/API Base URL/i)).not.toBeInTheDocument(),await h(v(t).getByRole(`button`,{name:`Load zones`})).toBeDisabled(),await e.type(v(t).getByLabelText(/API Token/i),`example-cf-token`),await e.click(v(t).getByRole(`button`,{name:`Load zones`})),await h(await v(t).findByText(/3 available/i)).toBeVisible(),await e.click(v(t).getByLabelText(/Default Zone/i)),await e.click(await _.findByRole(`option`,{name:/edge\.example\.com/i})),await e.click(v(t).getByRole(`button`,{name:/Test Connection/i}));let n=await v(t).findByTestId(`provider-test-result`);await h(v(n).getByText(`Connection verified`)).toBeVisible(),await h(v(n).getByText(/Cloudflare zone zone-example-002 accessible/i)).toBeVisible(),await h(v(n).queryByText(/\d+\s*ms/i)).not.toBeInTheDocument()}}),C=x.story({args:{mode:`edit`,open:!0,provider:b,descriptor:y,boundNodes:d.slice(0,1),onOpenChange:g(),onUpdated:g()},play:async({userEvent:e})=>{let t=await _.findByRole(`dialog`);await h(v(t).getByTestId(`saved-secret-api_token`)).toBeVisible(),await h(v(t).getByTestId(`cloudflare-token-scopes-note`)).toBeVisible(),await h(v(t).getByRole(`button`,{name:`Save Changes`})).toBeDisabled(),await h(await v(t).findByText(/3 available/i)).toBeVisible(),await e.click(v(t).getByLabelText(/Default Zone/i)),await e.click(await _.findByRole(`option`,{name:/edge\.example\.com/i})),await h(v(t).getByRole(`button`,{name:`Save Changes`})).toBeEnabled(),await e.click(v(t).getByRole(`button`,{name:/Test Connection/i}));let n=await v(t).findByTestId(`provider-test-result`);await h(v(n).getByText(`Connection verified`)).toBeVisible()}}),w=x.story({args:{mode:`edit`,open:!0,provider:{id:99,name:`unknown-dns`,kind:`unknown-dns`,category:`dns`,configured_keys:[],public_config:{},created_at:`2026-11-01T00:00:00Z`,updated_at:`2026-11-01T00:00:00Z`},descriptor:void 0,catalogLoading:!1,onOpenChange:g()},play:async()=>{let e=await _.findByRole(`dialog`);await h(v(e).getByTestId(`provider-bound-nodes-zero`)).toHaveTextContent(`0`),await h(v(e).getByTestId(`provider-bound-nodes-zero`).className).toContain(`waygate-pill`),await h(v(e).getByText(`Provider schema unavailable`)).toBeVisible(),await h(v(e).getByRole(`button`,{name:/Test Connection/i})).toBeDisabled()}}),T=x.story({args:{mode:`edit`,open:!0,provider:b,descriptor:void 0,catalogLoading:!1,catalogError:`500: failed to load provider catalog`,onRetryCatalog:g(),onOpenChange:g()},play:async()=>{let e=await _.findByRole(`dialog`);await h(v(e).getByText(`Failed to load provider schema`)).toBeVisible(),await h(v(e).getByRole(`button`,{name:`Retry`})).toBeVisible()}}),E=x.story({args:{mode:`edit`,open:!0,provider:b,descriptor:{...y,fields:y.fields.map(e=>e.key===`base_url`?{...e,type:`select`,placeholder:`https://api.cloudflare.com`,options:[`https://api.cloudflare.com`,`https://cf-proxy.example.com`]}:e)},boundNodes:d.slice(0,1),onOpenChange:g(),onUpdated:g()},play:async({userEvent:e})=>{let t=await _.findByRole(`dialog`);await e.click(v(t).getByRole(`button`,{name:/Advanced/i}));let n=await v(t).findByLabelText(/API Base URL/i);await e.click(n),await e.click(await _.findByRole(`option`,{name:/https:\/\/cf-proxy\.example\.com/i})),await h(await v(t).findByText(/Changing the API base URL requires re-entering this credential/i)).toBeVisible()}}),D=[`CreateCloudflareWithZoneSelectionAndTest`,`EditCloudflareUpdateZoneOnly`,`EditDescriptorMissing`,`EditCatalogLoadError`,`EditCloudflareAllowedCustomOrigins`],S.input.parameters={...S.input.parameters,docs:{...S.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    mode: 'create',
    open: true,
    descriptor: CF_DESC,
    onOpenChange: fn(),
  },
  play: async ({ userEvent }) => {
    const dialog = await screen.findByRole('dialog');
    await expect(within(dialog).getByTestId('cloudflare-token-scopes-note')).toBeVisible();
    await expect(within(dialog).queryByLabelText(/API Base URL/i)).not.toBeInTheDocument();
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
})`,...S.input.parameters?.docs?.source}}},C.input.parameters={...C.input.parameters,docs:{...C.input.parameters?.docs,source:{originalSource:`meta.story({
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
})`,...C.input.parameters?.docs?.source}}},w.input.parameters={...w.input.parameters,docs:{...w.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    mode: 'edit',
    open: true,
    provider: {
      id: 99,
      name: 'unknown-dns',
      kind: 'unknown-dns',
      category: 'dns',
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
})`,...w.input.parameters?.docs?.source}}},T.input.parameters={...T.input.parameters,docs:{...T.input.parameters?.docs,source:{originalSource:`meta.story({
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
})`,...T.input.parameters?.docs?.source}}},E.input.parameters={...E.input.parameters,docs:{...E.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    mode: 'edit',
    open: true,
    provider: CF_PROVIDER,
    descriptor: {
      ...CF_DESC,
      fields: CF_DESC.fields.map((field) =>
        field.key === 'base_url'
          ? {
              ...field,
              type: 'select' as const,
              placeholder: 'https://api.cloudflare.com',
              options: ['https://api.cloudflare.com', 'https://cf-proxy.example.com'],
            }
          : field,
      ),
    },
    boundNodes: MOCK_NODES.slice(0, 1),
    onOpenChange: fn(),
    onUpdated: fn(),
  },
  play: async ({ userEvent }) => {
    const dialog = await screen.findByRole('dialog');
    await userEvent.click(within(dialog).getByRole('button', { name: /Advanced/i }));
    const baseUrlSelect = await within(dialog).findByLabelText(/API Base URL/i);
    await userEvent.click(baseUrlSelect);
    await userEvent.click(await screen.findByRole('option', { name: /https:\\/\\/cf-proxy\\.example\\.com/i }));
    await expect(
      await within(dialog).findByText(/Changing the API base URL requires re-entering this credential/i),
    ).toBeVisible();
  },
})`,...E.input.parameters?.docs?.source}}}})))()}O();export{S as CreateCloudflareWithZoneSelectionAndTest,T as EditCatalogLoadError,E as EditCloudflareAllowedCustomOrigins,C as EditCloudflareUpdateZoneOnly,w as EditDescriptorMissing,D as __namedExportsOrder};