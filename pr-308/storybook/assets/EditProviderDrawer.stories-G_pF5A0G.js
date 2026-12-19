import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-B29Ko3CT.js";import{i as a,r as o,t as s}from"./handlers-D9myyA4k.js";import{a as c,i as l}from"./fixturesProviders-DLOmFyik.js";import{c as u,r as d}from"./fixtures-qdgVO85N.js";import{n as f,r as p}from"./providers-D5vlswUH.js";var m,h,g,_,v,y,b,x,S,C,w,T,E;function D(){return(D=e((()=>{n(),u(),o(),i(),p(),t(),{expect:m,fn:h,screen:g,within:_}=__STORYBOOK_MODULE_TEST__,v=l[1],y=c.find(e=>e.kind===`cloudflare`),b=c.find(e=>e.kind===`sprintbox`),x=r.meta({title:`Providers/EditProviderDrawer`,component:f,parameters:{useMsw:!0},args:{provider:v,descriptor:y,boundNodes:d.slice(0,1),onUpdated:h(),onClose:h()},beforeEach({msw:e}){a(),e.use(...s)}}),S=x.story({play:async()=>{let e=await g.findByRole(`dialog`);await m(_(e).getByLabelText(/Provider Instance Name/i)).toHaveValue(`cf-dns`),await m(_(e).getByTestId(`cloudflare-token-scopes-note`)).toBeVisible(),await m(_(e).getByTestId(`saved-secret-api_token`)).toBeVisible(),await m(_(e).getByText(`Token configured`)).toBeVisible(),await m(_(e).queryByText(/Locked kind/i)).not.toBeInTheDocument(),await m(_(e).queryByText(`Built-in`)).not.toBeInTheDocument(),await m(_(e).getByTestId(`provider-bound-nodes-trigger`)).toHaveTextContent(`1`),await m(await _(e).findByText(/3 available/i)).toBeVisible()}}),C=x.story({play:async({userEvent:e})=>{let t=await g.findByRole(`dialog`);await e.click(_(t).getByRole(`button`,{name:/Test Connection/i}));let n=await _(t).findByTestId(`provider-test-result`);await m(_(n).getByText(`Connection verified`)).toBeVisible()}}),w=x.story({play:async({userEvent:e})=>{let t=await g.findByRole(`dialog`);await e.click(_(t).getByRole(`button`,{name:/Replace API Token/i})),await m(_(t).getByRole(`button`,{name:`Cancel replacement`})).toBeVisible();let n=_(t).getByLabelText(/API Token/i);await m(n).toHaveAttribute(`autocomplete`,`new-password`),await e.type(n,`invalid-token`),await e.click(_(t).getByRole(`button`,{name:/Test Connection/i}));let r=await _(t).findByTestId(`provider-test-result`);await m(_(r).getByText(/Authentication failed/i)).toBeVisible()}}),T=x.story({args:{provider:{id:7,name:`sb-custom-eu`,kind:`sprintbox`,category:`vm`,configured_keys:[`auth_key`,`auth_login`,`base_url`],public_config:{auth_login:`a123456`,base_url:`https://proxy.example.com/sprintbox`},created_at:`2026-11-12T08:00:00Z`,updated_at:`2026-12-01T12:00:00Z`},descriptor:b},play:async()=>{let e=await g.findByRole(`dialog`);await m(_(e).getByLabelText(/Account Login \(AUTH-LOGIN\)/i)).toHaveValue(`a123456`),await m(_(e).getByTestId(`saved-secret-auth_key`)).toBeVisible(),await m(_(e).getByTestId(`sprintbox-credentials-note`)).toBeVisible(),await m(_(e).getByLabelText(/API Base URL/i)).toHaveValue(`https://proxy.example.com/sprintbox`)}}),E=[`CloudflareWithStoredSecret`,`ConnectionVerifiedInEdit`,`ConnectionFailedInEdit`,`SprintboxAdvancedExpanded`],S.input.parameters={...S.input.parameters,docs:{...S.input.parameters?.docs,source:{originalSource:`meta.story({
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
      name: 'sb-custom-eu',
      kind: 'sprintbox',
      category: 'vm',
      configured_keys: ['auth_key', 'auth_login', 'base_url'],
      public_config: {
        auth_login: 'a123456',
        base_url: 'https://proxy.example.com/sprintbox',
      },
      created_at: '2026-11-12T08:00:00Z',
      updated_at: '2026-12-01T12:00:00Z',
    },
    descriptor: SB_DESCRIPTOR,
  },
  play: async () => {
    const dialog = await screen.findByRole('dialog');
    await expect(within(dialog).getByLabelText(/Account Login \\(AUTH-LOGIN\\)/i)).toHaveValue('a123456');
    await expect(within(dialog).getByTestId('saved-secret-auth_key')).toBeVisible();
    await expect(within(dialog).getByTestId('sprintbox-credentials-note')).toBeVisible();
    await expect(within(dialog).getByLabelText(/API Base URL/i)).toHaveValue(
      'https://proxy.example.com/sprintbox',
    );
  },
})`,...T.input.parameters?.docs?.source}}}})))()}D();export{S as CloudflareWithStoredSecret,w as ConnectionFailedInEdit,C as ConnectionVerifiedInEdit,T as SprintboxAdvancedExpanded,E as __namedExportsOrder};