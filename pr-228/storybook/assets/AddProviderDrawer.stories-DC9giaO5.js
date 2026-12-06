import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{D as t,E as n}from"./emotion-EJbHKSKA.js";import{a as r,i,n as a,t as o}from"./preview-DpZzzdwj.js";import{n as s,t as c}from"./AddProviderDrawer-1hAqtqxg.js";var l,u,d,f,p,m,h,g,_;function v(){return(v=e((()=>{n(),r(),o(),s(),t(),{expect:l,fn:u,screen:d,within:f}=__STORYBOOK_MODULE_TEST__,p=a.meta({title:`Providers/AddProviderDrawer`,component:c,args:{open:!0,onOpenChange:u()},beforeEach({msw:e}){e.use(...i)}}),m=p.story({play:async()=>{let e=await d.findByRole(`dialog`);await l(await f(e).findByLabelText(/API Token/i)).toBeVisible(),await l(f(e).queryByLabelText(/API Base URL/i)).not.toBeInTheDocument()}}),h=p.story({play:async({userEvent:e})=>{let t=await d.findByRole(`dialog`);await f(t).findByLabelText(/API Token/i),await e.click(f(t).getByLabelText(/Provider Type/i)),await e.click(await d.findByRole(`option`,{name:/Sprintbox \(sprintbox\)/i}));let n=await f(t).findByRole(`button`,{name:/Advanced options/i});await l(n).toHaveAttribute(`aria-expanded`,`false`),await e.click(n),await l(f(t).getByLabelText(/Auth Scheme/i)).toBeVisible()}}),g=p.story({play:async({userEvent:e})=>{let t=await d.findByRole(`dialog`);await f(t).findByLabelText(/API Token/i),await e.click(f(t).getByLabelText(/Category/i)),await e.click(await d.findByRole(`option`,{name:/DNS Providers/i})),await l(await f(t).findByLabelText(/Default Zone ID/i)).toBeVisible()}}),_=[`DefaultHetzner`,`SprintboxExpandedAdvanced`,`CloudflareDns`],m.input.parameters={...m.input.parameters,docs:{...m.input.parameters?.docs,source:{originalSource:`meta.story({
  play: async () => {
    const dialog = await screen.findByRole('dialog');
    await expect(await within(dialog).findByLabelText(/API Token/i)).toBeVisible();
    await expect(within(dialog).queryByLabelText(/API Base URL/i)).not.toBeInTheDocument();
  },
})`,...m.input.parameters?.docs?.source}}},h.input.parameters={...h.input.parameters,docs:{...h.input.parameters?.docs,source:{originalSource:`meta.story({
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
})`,...h.input.parameters?.docs?.source}}},g.input.parameters={...g.input.parameters,docs:{...g.input.parameters?.docs,source:{originalSource:`meta.story({
  play: async ({ userEvent }) => {
    const dialog = await screen.findByRole('dialog');
    await within(dialog).findByLabelText(/API Token/i);
    await userEvent.click(within(dialog).getByLabelText(/Category/i));
    await userEvent.click(await screen.findByRole('option', { name: /DNS Providers/i }));
    await expect(await within(dialog).findByLabelText(/Default Zone ID/i)).toBeVisible();
  },
})`,...g.input.parameters?.docs?.source}}}})))()}v();export{g as CloudflareDns,m as DefaultHetzner,h as SprintboxExpandedAdvanced,_ as __namedExportsOrder};