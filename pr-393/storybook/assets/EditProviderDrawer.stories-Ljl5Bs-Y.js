import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-CRCW6qBv.js";import{i as a,r as o,t as s}from"./handlers-BrEnJC88.js";import{i as c,n as l,r as u}from"./fixturesProviders-Br1cTcGi.js";import{a as d,d as f}from"./fixtures-DTO4psrU.js";import{n as p,r as m}from"./providers-DLcViINP.js";var h,g,_,v,y,b,x,S,C,w,T,E,D;function O(){return(O=e((()=>{n(),c(),f(),o(),i(),m(),t(),{expect:h,fn:g,screen:_,waitFor:v,within:y}=__STORYBOOK_MODULE_TEST__,b=l.find(e=>e.kind===`cloudflare`),x=u.find(e=>e.kind===`cloudflare`),S=r.meta({title:`Providers/EditProviderDrawer`,component:p,parameters:{useMsw:!0},args:{provider:b,descriptor:x,boundNodes:d.slice(0,1),onUpdated:g(),onClose:g()},beforeEach({msw:e}){a(),e.use(...s)}}),C=S.story({play:async()=>{let e=await _.findByRole(`dialog`);await h(y(e).getByLabelText(/Provider Instance Name/i)).toHaveValue(`cf-dns`),await h(y(e).getByTestId(`cloudflare-token-scopes-note`)).toBeVisible(),await h(y(e).getByTestId(`saved-secret-api_token`)).toBeVisible(),await h(y(e).getByText(`Token configured`)).toBeVisible(),await h(y(e).queryByText(/Locked kind/i)).not.toBeInTheDocument(),await h(y(e).queryByText(`Built-in`)).not.toBeInTheDocument(),await h(y(e).getByTestId(`provider-bound-nodes-trigger`)).toHaveTextContent(`1`),await h(await y(e).findByText(/3 available/i)).toBeVisible(),await h(y(e).queryByLabelText(/API Base URL/i)).not.toBeInTheDocument()}}),w=S.story({play:async({userEvent:e})=>{let t=await _.findByRole(`dialog`);await e.click(y(t).getByRole(`button`,{name:/Test Connection/i}));let n=await y(t).findByTestId(`provider-test-result`);await h(y(n).getByText(`Connection verified`)).toBeVisible()}}),T=S.story({play:async({userEvent:e})=>{let t=await _.findByRole(`dialog`);await e.click(y(t).getByRole(`button`,{name:/Replace API Token/i})),await h(y(t).getByRole(`button`,{name:`Cancel replacement`})).toBeVisible();let n=y(t).getByLabelText(/API Token/i);await h(n).toHaveAttribute(`autocomplete`,`new-password`),await e.type(n,`invalid-token`),await e.click(y(t).getByRole(`button`,{name:/Test Connection/i}));let r=await y(t).findByTestId(`provider-test-result`);await h(y(r).getByText(/Authentication failed/i)).toBeVisible()}}),E=S.story({args:{provider:{id:7,name:`cf-custom-proxy`,kind:`cloudflare`,category:`dns`,configured_keys:[`api_token`,`base_url`],public_config:{base_url:`https://proxy.example.com/client/v4`},created_at:`2026-11-12T08:00:00Z`,updated_at:`2026-12-01T12:00:00Z`},descriptor:x},play:async()=>{let e=await _.findByRole(`dialog`);await h(y(e).getByTestId(`saved-secret-api_token`)).toBeVisible(),await h(y(e).getByTestId(`cloudflare-token-scopes-note`)).toBeVisible();let t=y(e).getByLabelText(/API Base URL/i);await h(t).toHaveValue(`https://proxy.example.com/client/v4`),await h(t).toHaveAttribute(`readonly`),await v(()=>{h(getComputedStyle(e).opacity).toBe(`1`),h(e.querySelector(`[aria-busy="true"]`)).toBeNull();for(let t of e.querySelectorAll(`button:not([disabled])`))h(getComputedStyle(t).opacity).toBe(`1`)},{timeout:5e3})}}),D=[`CloudflareWithStoredSecret`,`ConnectionVerifiedInEdit`,`ConnectionFailedInEdit`,`CloudflareAdvancedExpanded`],C.input.parameters={...C.input.parameters,docs:{...C.input.parameters?.docs,source:{originalSource:`meta.story({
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
    await waitFor(
      () => {
        expect(getComputedStyle(dialog).opacity).toBe('1');
        expect(dialog.querySelector('[aria-busy="true"]')).toBeNull();
        for (const btn of dialog.querySelectorAll('button:not([disabled])')) {
          expect(getComputedStyle(btn).opacity).toBe('1');
        }
      },
      { timeout: 5_000 },
    );
  },
})`,...E.input.parameters?.docs?.source}}}})))()}O();export{E as CloudflareAdvancedExpanded,C as CloudflareWithStoredSecret,T as ConnectionFailedInEdit,w as ConnectionVerifiedInEdit,D as __namedExportsOrder};