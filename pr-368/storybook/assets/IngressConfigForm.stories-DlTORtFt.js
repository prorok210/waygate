import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-DmTBmwLS.js";import{n as a,t as o}from"./IngressConfigForm-CJN-jLuA.js";var s,c,l,u,d,f,p;function m(){return(m=e((()=>{n(),i(),a(),t(),{expect:s}=__STORYBOOK_MODULE_TEST__,c=r.meta({title:`Gateways/IngressConfigForm`,component:o,args:{initialProtocol:`vless`}}),l=c.story({args:{initialProtocol:`vless`}}),u=c.story({args:{initialProtocol:`wireguard`}}),d=c.story({args:{initialProtocol:`trojan`,externalError:`Trojan password is required.`,onValidationError:()=>{}},play:async({canvas:e})=>{await s(await e.findByRole(`alert`)).toHaveTextContent(/Trojan password is required/i)}}),f=c.story({globals:{locale:`ru`},args:{initialProtocol:`shadowsocks`}}),p=[`VlessDefault`,`WireGuardPeer`,`ValidationError`,`RussianLocale`],l.input.parameters={...l.input.parameters,docs:{...l.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    initialProtocol: 'vless',
  },
})`,...l.input.parameters?.docs?.source}}},u.input.parameters={...u.input.parameters,docs:{...u.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    initialProtocol: 'wireguard',
  },
})`,...u.input.parameters?.docs?.source}}},d.input.parameters={...d.input.parameters,docs:{...d.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    initialProtocol: 'trojan',
    externalError: 'Trojan password is required.',
    onValidationError: () => {},
  },
  play: async ({ canvas }) => {
    await expect(await canvas.findByRole('alert')).toHaveTextContent(/Trojan password is required/i);
  },
})`,...d.input.parameters?.docs?.source}}},f.input.parameters={...f.input.parameters,docs:{...f.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: {
    locale: 'ru',
  },
  args: {
    initialProtocol: 'shadowsocks',
  },
})`,...f.input.parameters?.docs?.source}}}})))()}m();export{f as RussianLocale,d as ValidationError,l as VlessDefault,u as WireGuardPeer,p as __namedExportsOrder};