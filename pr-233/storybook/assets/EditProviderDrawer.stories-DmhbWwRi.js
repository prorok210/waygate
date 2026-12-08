import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{D as t,E as n}from"./emotion-EJbHKSKA.js";import{Ft as r,It as i,Lt as a,Ot as o,T as s,Tt as c,a as l,i as u,n as d,o as f,t as p,w as m}from"./preview-DfApt3td.js";var h,g,_,v,y,b,x,S,C,w,T,E,D;function O(){return(O=e((()=>{n(),a(),o(),l(),p(),s(),t(),{expect:h,fn:g,screen:_,within:v}=__STORYBOOK_MODULE_TEST__,y=r[1],b=i.find(e=>e.kind===`cloudflare`),x=i.find(e=>e.kind===`sprintbox`),S=d.meta({title:`Providers/EditProviderDrawer`,component:m,args:{provider:y,descriptor:b,boundNodes:c.slice(0,1),onUpdated:g(),onClose:g()},beforeEach({msw:e}){f(),e.use(...u)}}),C=S.story({play:async()=>{let e=await _.findByRole(`dialog`);await h(v(e).getByLabelText(/Provider Instance Name/i)).toHaveValue(`cf-dns`),await h(v(e).getByTestId(`cloudflare-token-scopes-note`)).toBeVisible(),await h(v(e).getByTestId(`saved-secret-api_token`)).toBeVisible(),await h(v(e).getByText(`Token saved`)).toBeVisible(),await h(await v(e).findByText(/3 available/i)).toBeVisible()}}),w=S.story({play:async({userEvent:e})=>{let t=await _.findByRole(`dialog`);await e.click(v(t).getByRole(`button`,{name:/Test Connection/i}));let n=await v(t).findByTestId(`provider-test-result`);await h(v(n).getByText(`Connection verified`)).toBeVisible()}}),T=S.story({play:async({userEvent:e})=>{let t=await _.findByRole(`dialog`);await e.click(v(t).getByRole(`button`,{name:/Replace API Token/i})),await h(v(t).getByRole(`button`,{name:`Cancel replacement`})).toBeVisible();let n=v(t).getByLabelText(/API Token/i);await h(n).toHaveAttribute(`autocomplete`,`new-password`),await e.type(n,`invalid-token`),await e.click(v(t).getByRole(`button`,{name:/Test Connection/i}));let r=await v(t).findByTestId(`provider-test-result`);await h(v(r).getByText(/Authentication failed/i)).toBeVisible()}}),E=S.story({args:{provider:{id:7,name:`sb-custom-eu`,kind:`sprintbox`,category:`vm`,configured_keys:[`api_token`,`auth_scheme`,`base_url`],public_config:{auth_scheme:`Token`,base_url:`https://cp.example.com/api/v1`},created_at:`2026-11-12T08:00:00Z`,updated_at:`2026-12-01T12:00:00Z`},descriptor:x},play:async()=>{let e=await _.findByRole(`dialog`);await h(v(e).getByLabelText(/API Base URL/i)).toHaveValue(`https://cp.example.com/api/v1`)}}),D=[`CloudflareWithStoredSecret`,`ConnectionVerifiedInEdit`,`ConnectionFailedInEdit`,`SprintboxAdvancedExpanded`],C.input.parameters={...C.input.parameters,docs:{...C.input.parameters?.docs,source:{originalSource:`meta.story({
  play: async () => {
    const dialog = await screen.findByRole('dialog');
    await expect(within(dialog).getByLabelText(/Provider Instance Name/i)).toHaveValue('cf-dns');
    await expect(within(dialog).getByTestId('cloudflare-token-scopes-note')).toBeVisible();
    await expect(within(dialog).getByTestId('saved-secret-api_token')).toBeVisible();
    await expect(within(dialog).getByText('Token saved')).toBeVisible();
    await expect(await within(dialog).findByText(/3 available/i)).toBeVisible();
  },
})`,...C.input.parameters?.docs?.source}}},w.input.parameters={...w.input.parameters,docs:{...w.input.parameters?.docs,source:{originalSource:`meta.story({
  play: async ({ userEvent }) => {
    const dialog = await screen.findByRole('dialog');
    await userEvent.click(within(dialog).getByRole('button', { name: /Test Connection/i }));
    const banner = await within(dialog).findByTestId('provider-test-result');
    await expect(within(banner).getByText('Connection verified')).toBeVisible();
  },
})`,...w.input.parameters?.docs?.source}}},T.input.parameters={...T.input.parameters,docs:{...T.input.parameters?.docs,source:{originalSource:`meta.story({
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
})`,...T.input.parameters?.docs?.source}}},E.input.parameters={...E.input.parameters,docs:{...E.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    provider: {
      id: 7,
      name: 'sb-custom-eu',
      kind: 'sprintbox',
      category: 'vm',
      configured_keys: ['api_token', 'auth_scheme', 'base_url'],
      public_config: {
        auth_scheme: 'Token',
        base_url: 'https://cp.example.com/api/v1',
      },
      created_at: '2026-11-12T08:00:00Z',
      updated_at: '2026-12-01T12:00:00Z',
    },
    descriptor: SB_DESCRIPTOR,
  },
  play: async () => {
    const dialog = await screen.findByRole('dialog');
    await expect(within(dialog).getByLabelText(/API Base URL/i)).toHaveValue('https://cp.example.com/api/v1');
  },
})`,...E.input.parameters?.docs?.source}}}})))()}O();export{C as CloudflareWithStoredSecret,T as ConnectionFailedInEdit,w as ConnectionVerifiedInEdit,E as SprintboxAdvancedExpanded,D as __namedExportsOrder};