import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-DT5qyXAh.js";import{r as a,t as o}from"./handlers-DH29knHy.js";import{c as s,r as c}from"./fixtures-CIl3XDD7.js";import{n as l,t as u}from"./EditNodeDrawer-D60bm6HH.js";var d,f,p,m,h,g,_,v,y,b;function x(){return(x=e((()=>{n(),i(),s(),a(),l(),t(),{expect:d,fn:f,within:p}=__STORYBOOK_MODULE_TEST__,m=c[0],h=c[3],g=r.meta({title:`Nodes/EditNodeDrawer`,component:u,parameters:{layout:`fullscreen`,useMsw:!0},beforeEach({msw:e}){e.use(...o)},args:{open:!0,onOpenChange:f(),node:m}}),_=g.story({play:async()=>{let e=await p(document.body).findByRole(`dialog`),t=await p(e).findByTestId(`edit-node-providers-sync-dns-on-save`);await d(t).not.toBeChecked()}}),v=g.story({args:{node:h}}),y=g.story({globals:{locale:`ru`}}),b=[`DirectNodeWithProviders`,`ReverseTunnelNode`,`RussianLocale`],_.input.parameters={..._.input.parameters,docs:{..._.input.parameters?.docs,source:{originalSource:`meta.story({
  play: async () => {
    const dialog = await within(document.body).findByRole('dialog');
    const checkbox = await within(dialog).findByTestId('edit-node-providers-sync-dns-on-save');
    await expect(checkbox).not.toBeChecked();
  },
})`,..._.input.parameters?.docs?.source}}},v.input.parameters={...v.input.parameters,docs:{...v.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    node: reverseNode,
  },
})`,...v.input.parameters?.docs?.source}}},y.input.parameters={...y.input.parameters,docs:{...y.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: {
    locale: 'ru',
  },
})`,...y.input.parameters?.docs?.source}}}})))()}x();export{_ as DirectNodeWithProviders,v as ReverseTunnelNode,y as RussianLocale,b as __namedExportsOrder};