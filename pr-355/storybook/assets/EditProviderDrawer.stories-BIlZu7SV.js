import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-Ckdmi7xq.js";import{i as a,r as o,t as s}from"./handlers-B5yk-1w1.js";import{i as c,n as l,r as u}from"./fixturesProviders-Br1cTcGi.js";import{c as d,r as f}from"./fixtures-BzAWiTYN.js";import{n as p,r as m}from"./providers-DJk8aA7_.js";var h,g,_,v,y,b,x,S,C,w,T,E;function D(){return(D=e((()=>{n(),c(),d(),o(),i(),m(),t(),{expect:h,fn:g,screen:_,within:v}=__STORYBOOK_MODULE_TEST__,y=l.find(e=>e.kind===`cloudflare`),b=u.find(e=>e.kind===`cloudflare`),x=r.meta({title:`Providers/EditProviderDrawer`,component:p,parameters:{useMsw:!0},args:{provider:y,descriptor:b,boundNodes:f.slice(0,1),onUpdated:g(),onClose:g()},beforeEach({msw:e}){a(),e.use(...s)}}),S=x.story({play:async()=>{let e=await _.findByRole(`dialog`);await h(v(e).getByLabelText(/Provider Instance Name/i)).toHaveValue(`cf-dns`),await h(v(e).getByTestId(`cloudflare-token-scopes-note`)).toBeVisible(),await h(v(e).getByTestId(`saved-secret-api_token`)).toBeVisible(),await h(v(e).getByText(`Token configured`)).toBeVisible(),await h(v(e).queryByText(/Locked kind/i)).not.toBeInTheDocument(),await h(v(e).queryByText(`Built-in`)).not.toBeInTheDocument(),await h(v(e).getByTestId(`provider-bound-nodes-trigger`)).toHaveTextContent(`1`),await h(await v(e).findByText(/3 available/i)).toBeVisible(),await h(v(e).queryByLabelText(/API Base URL/i)).not.toBeInTheDocument()}}),C=x.story({play:async({userEvent:e})=>{let t=await _.findByRole(`dialog`);await e.click(v(t).getByRole(`button`,{name:/Test Connection/i}));let n=await v(t).findByTestId(`provider-test-result`);await h(v(n).getByText(`Connection verified`)).toBeVisible()}}),w=x.story({play:async({userEvent:e})=>{let t=await _.findByRole(`dialog`);await e.click(v(t).getByRole(`button`,{name:/Replace API Token/i})),await h(v(t).getByRole(`button`,{name:`Cancel replacement`})).toBeVisible();let n=v(t).getByLabelText(/API Token/i);await h(n).toHaveAttribute(`autocomplete`,`new-password`),await e.type(n,`invalid-token`),await e.click(v(t).getByRole(`button`,{name:/Test Connection/i}));let r=await v(t).findByTestId(`provider-test-result`);await h(v(r).getByText(/Authentication failed/i)).toBeVisible()}}),T=x.story({args:{provider:{id:7,name:`cf-custom-proxy`,kind:`cloudflare`,category:`dns`,configured_keys:[`api_token`,`base_url`],public_config:{base_url:`https://proxy.example.com/client/v4`},created_at:`2026-11-12T08:00:00Z`,updated_at:`2026-12-01T12:00:00Z`},descriptor:b},play:async()=>{let e=await _.findByRole(`dialog`);await h(v(e).getByTestId(`saved-secret-api_token`)).toBeVisible(),await h(v(e).getByTestId(`cloudflare-token-scopes-note`)).toBeVisible();let t=v(e).getByLabelText(/API Base URL/i);await h(t).toHaveValue(`https://proxy.example.com/client/v4`),await h(t).toHaveAttribute(`readonly`)}}),E=[`CloudflareWithStoredSecret`,`ConnectionVerifiedInEdit`,`ConnectionFailedInEdit`,`CloudflareAdvancedExpanded`],S.input.parameters={...S.input.parameters,docs:{...S.input.parameters?.docs,source:{originalSource:`meta.story({
  play: async () => {
    const dialog = await screen.findByRole('dialog');
    await expect(within(dialog).getByLabelText(/Provider Instance Name/i)).toHaveValue('cf-dns');
    await expect(within(dialog).getByTestId('cloudflare-token-scopes-note')).toBeVisible();
    await expect(within(dialog).getByTestId('saved-secret-api_token')).toBeVisible();
    await expect(within(dialog).getByText('Token configured')).toBeVisible();
    await expect(within(dialog).queryByText(/Locked kind/i)).not.toBeInTheDocument();
    await expect(within(dialog).queryByText('Built-in')).not.toBeInTheDocument();
    await expect(within(dialog).getByTestId('provider-bound-nodes-trigger')).toHaveTextContent('1');
    await expect(await within(dialog).findByText(/3 available/i)).toBeVisible();
    await expect(within(dialog).queryByLabelText(/API Base URL/i)).not.toBeInTheDocument();
  },
})`,...S.input.parameters?.docs?.source}}},C.input.parameters={...C.input.parameters,docs:{...C.input.parameters?.docs,source:{originalSource:`meta.story({
  play: async ({ userEvent }) => {
    const dialog = await screen.findByRole('dialog');
    await userEvent.click(within(dialog).getByRole('button', { name: /Test Connection/i }));
    const banner = await within(dialog).findByTestId('provider-test-result');
    await expect(within(banner).getByText('Connection verified')).toBeVisible();
  },
})`,...C.input.parameters?.docs?.source}}},w.input.parameters={...w.input.parameters,docs:{...w.input.parameters?.docs,source:{originalSource:`meta.story({
  play: async ({ userEvent }) => {
    const dialog = await screen.findByRole('dialog');
    await userEvent.click(within(dialog).getByRole('button', { name: /Replace API Token/i }));
    await expect(within(dialog).getByRole('button', { name: 'Cancel replacement' })).toBeVisible();
    const secretInput = within(dialog).getByLabelText(/API Token/i);
    await expect(secretInput).toHaveAttribute('autocomplete', 'new-password');
    await userEvent.type(secretInput, 'invalid-token');
    await userEvent.click(within(dialog).getByRole('button', { name: /Test Connection/i }));
    const banner = await within(dialog).findByTestId('provider-test-result');
    await expect(within(banner).getByText(/Authentication failed/i)).toBeVisible();
  },
})`,...w.input.parameters?.docs?.source}}},T.input.parameters={...T.input.parameters,docs:{...T.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    provider: {
      id: 7,
      name: 'cf-custom-proxy',
      kind: 'cloudflare',
      category: 'dns',
      configured_keys: ['api_token', 'base_url'],
      public_config: {
        base_url: 'https://proxy.example.com/client/v4',
      },
      created_at: '2026-11-12T08:00:00Z',
      updated_at: '2026-12-01T12:00:00Z',
    },
    descriptor: CF_DESCRIPTOR,
  },
  play: async () => {
    const dialog = await screen.findByRole('dialog');
    await expect(within(dialog).getByTestId('saved-secret-api_token')).toBeVisible();
    await expect(within(dialog).getByTestId('cloudflare-token-scopes-note')).toBeVisible();
    const baseUrlInput = within(dialog).getByLabelText(/API Base URL/i);
    await expect(baseUrlInput).toHaveValue('https://proxy.example.com/client/v4');
    await expect(baseUrlInput).toHaveAttribute('readonly');
  },
})`,...T.input.parameters?.docs?.source}}}})))()}D();export{T as CloudflareAdvancedExpanded,S as CloudflareWithStoredSecret,w as ConnectionFailedInEdit,C as ConnectionVerifiedInEdit,E as __namedExportsOrder};