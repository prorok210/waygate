import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-beBZs_oX.js";import{r as a,t as o}from"./handlers-B0PwNHmY.js";import{a as s,d as c}from"./fixtures-DTO4psrU.js";import{n as l,t as u}from"./EditNodeDrawer-C9_lbxfs.js";var d,f,p,m,h,g,_,v,y,b;function x(){return(x=e((()=>{n(),i(),c(),a(),l(),t(),{expect:d,fn:f,within:p}=__STORYBOOK_MODULE_TEST__,m=s[0],h=s[3],g=r.meta({title:`Nodes/EditNodeDrawer`,component:u,parameters:{layout:`fullscreen`,useMsw:!0},beforeEach({msw:e}){e.use(...o)},args:{open:!0,onOpenChange:f(),node:m}}),_=g.story({play:async()=>{let e=await p(document.body).findByRole(`dialog`),t=await p(e).findByTestId(`edit-node-providers-sync-dns-on-save`);await d(t).not.toBeChecked()}}),v=g.story({args:{node:h}}),y=g.story({globals:{locale:`ru`}}),b=[`DirectNodeWithProviders`,`ReverseTunnelNode`,`RussianLocale`],_.input.parameters={..._.input.parameters,docs:{..._.input.parameters?.docs,source:{originalSource:`meta.story({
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