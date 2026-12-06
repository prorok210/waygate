import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{D as t,E as n}from"./emotion-EJbHKSKA.js";import{a as r,i,n as a,o,t as s}from"./preview-DBmm1bds.js";import{n as c,t as l}from"./AddProviderDrawer-BJzfONdW.js";var u,d,f,p,m,h,g,_,v;function y(){return(y=e((()=>{n(),r(),s(),c(),t(),{expect:u,fn:d,screen:f,within:p}=__STORYBOOK_MODULE_TEST__,m=a.meta({title:`Providers/AddProviderDrawer`,component:l,args:{open:!0,onOpenChange:d()},beforeEach({msw:e}){o(),e.use(...i)}}),h=m.story({play:async()=>{let e=await f.findByRole(`dialog`);await u(await p(e).findByLabelText(/API Token/i)).toBeVisible(),await u(p(e).queryByLabelText(/API Base URL/i)).not.toBeInTheDocument()}}),g=m.story({play:async({userEvent:e})=>{let t=await f.findByRole(`dialog`);await p(t).findByLabelText(/API Token/i),await e.click(p(t).getByLabelText(/Provider Type/i)),await e.click(await f.findByRole(`option`,{name:/Sprintbox \(sprintbox\)/i}));let n=await p(t).findByRole(`button`,{name:/Advanced options/i});await u(n).toHaveAttribute(`aria-expanded`,`false`),await e.click(n),await u(p(t).getByLabelText(/Auth Scheme/i)).toBeVisible()}}),_=m.story({play:async({userEvent:e})=>{let t=await f.findByRole(`dialog`);await p(t).findByLabelText(/API Token/i),await e.click(p(t).getByLabelText(/Category/i)),await e.click(await f.findByRole(`option`,{name:/DNS Providers/i}));let n=await p(t).findByLabelText(/Default Zone ID/i);await e.type(p(t).getByLabelText(/API Token/i),`example-cf-token`),await e.type(n,`zone-example-001`),await e.click(p(t).getByRole(`button`,{name:/Test Connection/i}));let r=await p(t).findByTestId(`provider-test-result`);await u(p(r).getByText(`Connection verified`)).toBeVisible(),await u(p(r).getByText(`example.com (zone-example-001)`)).toBeVisible()}}),v=[`DefaultHetzner`,`SprintboxExpandedAdvanced`,`CloudflareDnsWithConnectionTest`],h.input.parameters={...h.input.parameters,docs:{...h.input.parameters?.docs,source:{originalSource:`meta.story({
  play: async () => {
    const dialog = await screen.findByRole('dialog');
    await expect(await within(dialog).findByLabelText(/API Token/i)).toBeVisible();
    await expect(within(dialog).queryByLabelText(/API Base URL/i)).not.toBeInTheDocument();
  },
})`,...h.input.parameters?.docs?.source}}},g.input.parameters={...g.input.parameters,docs:{...g.input.parameters?.docs,source:{originalSource:`meta.story({
  play: async ({ userEvent }) => {
    const dialog = await screen.findByRole('dialog');
    await within(dialog).findByLabelText(/API Token/i);
    await userEvent.click(within(dialog).getByLabelText(/Provider Type/i));
    await userEvent.click(await screen.findByRole('option', { name: /Sprintbox \\(sprintbox\\)/i }));
    const toggle = await within(dialog).findByRole('button', { name: /Advanced options/i });
    await expect(toggle).toHaveAttribute('aria-expanded', 'false');
    await userEvent.click(toggle);
    await expect(within(dialog).getByLabelText(/Auth Scheme/i)).toBeVisible();
  },
})`,...g.input.parameters?.docs?.source}}},_.input.parameters={..._.input.parameters,docs:{..._.input.parameters?.docs,source:{originalSource:`meta.story({
  play: async ({ userEvent }) => {
    const dialog = await screen.findByRole('dialog');
    await within(dialog).findByLabelText(/API Token/i);
    await userEvent.click(within(dialog).getByLabelText(/Category/i));
    await userEvent.click(await screen.findByRole('option', { name: /DNS Providers/i }));
    const zoneInput = await within(dialog).findByLabelText(/Default Zone ID/i);
    await userEvent.type(within(dialog).getByLabelText(/API Token/i), 'example-cf-token');
    await userEvent.type(zoneInput, 'zone-example-001');
    await userEvent.click(within(dialog).getByRole('button', { name: /Test Connection/i }));
    const banner = await within(dialog).findByTestId('provider-test-result');
    await expect(within(banner).getByText('Connection verified')).toBeVisible();
    await expect(within(banner).getByText('example.com (zone-example-001)')).toBeVisible();
  },
})`,..._.input.parameters?.docs?.source}}}})))()}y();export{_ as CloudflareDnsWithConnectionTest,h as DefaultHetzner,g as SprintboxExpandedAdvanced,v as __namedExportsOrder};