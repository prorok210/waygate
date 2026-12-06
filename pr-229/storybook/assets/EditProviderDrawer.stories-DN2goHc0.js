import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{D as t,E as n}from"./emotion-EJbHKSKA.js";import{a as r,dt as i,ft as a,i as o,it as s,n as c,o as l,pt as u,t as d,tt as f}from"./preview-FX-8PjqN.js";import{n as p,t as m}from"./EditProviderDrawer-zST5AqpV.js";var h,g,_,v,y,b,x,S,C,w,T,E,D;function O(){return(O=e((()=>{n(),u(),s(),r(),d(),p(),t(),{expect:h,fn:g,screen:_,within:v}=__STORYBOOK_MODULE_TEST__,y=i[1],b=a.find(e=>e.kind===`cloudflare`),x=a.find(e=>e.kind===`sprintbox`),S=c.meta({title:`Providers/EditProviderDrawer`,component:m,args:{provider:y,descriptor:b,boundNodes:f.slice(0,1),onUpdated:g(),onClose:g()},beforeEach({msw:e}){l(),e.use(...o)}}),C=S.story({play:async()=>{let e=await _.findByRole(`dialog`);await h(v(e).getByLabelText(/Provider Instance Name/i)).toHaveValue(`cf-dns`),await h(v(e).getByLabelText(/Default Zone ID/i)).toHaveValue(`zone-example-001`),await h(v(e).getByText(`Leave empty to keep the current secret`)).toBeVisible()}}),w=S.story({play:async({userEvent:e})=>{let t=await _.findByRole(`dialog`);await e.click(v(t).getByRole(`button`,{name:/Test Connection/i}));let n=await v(t).findByTestId(`provider-test-result`);await h(v(n).getByText(`Connection verified`)).toBeVisible()}}),T=S.story({play:async({userEvent:e})=>{let t=await _.findByRole(`dialog`);await e.type(v(t).getByLabelText(/API Token/i),`invalid-token`),await e.click(v(t).getByRole(`button`,{name:/Test Connection/i}));let n=await v(t).findByTestId(`provider-test-result`);await h(v(n).getByText(/Authentication failed/i)).toBeVisible()}}),E=S.story({args:{provider:{id:7,name:`sb-custom-eu`,kind:`sprintbox`,category:`vm`,configured_keys:[`api_token`,`auth_scheme`,`base_url`],public_config:{auth_scheme:`Token`,base_url:`https://cp.example.com/api/v1`},created_at:`2026-11-12T08:00:00Z`,updated_at:`2026-12-01T12:00:00Z`},descriptor:x},play:async()=>{let e=await _.findByRole(`dialog`);await h(v(e).getByLabelText(/API Base URL/i)).toHaveValue(`https://cp.example.com/api/v1`)}}),D=[`CloudflareWithStoredSecret`,`ConnectionVerifiedInEdit`,`ConnectionFailedInEdit`,`SprintboxAdvancedExpanded`],C.input.parameters={...C.input.parameters,docs:{...C.input.parameters?.docs,source:{originalSource:`meta.story({
  play: async () => {
    const dialog = await screen.findByRole('dialog');
    await expect(within(dialog).getByLabelText(/Provider Instance Name/i)).toHaveValue('cf-dns');
    await expect(within(dialog).getByLabelText(/Default Zone ID/i)).toHaveValue('zone-example-001');
    await expect(within(dialog).getByText('Leave empty to keep the current secret')).toBeVisible();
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
    await userEvent.type(within(dialog).getByLabelText(/API Token/i), 'invalid-token');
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