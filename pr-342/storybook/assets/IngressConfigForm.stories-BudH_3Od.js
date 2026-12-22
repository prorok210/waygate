import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-BkNuQHf7.js";import{n as a,t as o}from"./IngressConfigForm-0T6loGx3.js";var s,c,l,u,d,f,p,m;function h(){return(h=e((()=>{n(),i(),a(),t(),{expect:s,fn:c}=__STORYBOOK_MODULE_TEST__,l=r.meta({title:`Gateways/IngressConfigForm`,component:o,args:{initialProtocol:`vless`,onGenerateRawConfig:c()}}),u=l.story({args:{initialProtocol:`vless`}}),d=l.story({args:{initialProtocol:`wireguard`}}),f=l.story({args:{initialProtocol:`trojan`},play:async({canvas:e,userEvent:t})=>{await t.type(e.getByLabelText(/Host \/ IP/i),`198.51.100.40`),await t.type(e.getByLabelText(/^Port/i),`443`),await t.click(e.getByRole(`button`,{name:`Apply to Raw Config`})),await s(await e.findByRole(`alert`)).toHaveTextContent(/Trojan password is required/i)}}),p=l.story({globals:{locale:`ru`},args:{initialProtocol:`shadowsocks`}}),m=[`VlessDefault`,`WireGuardPeer`,`ValidationError`,`RussianLocale`],u.input.parameters={...u.input.parameters,docs:{...u.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    initialProtocol: 'vless',
  },
})`,...u.input.parameters?.docs?.source}}},d.input.parameters={...d.input.parameters,docs:{...d.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    initialProtocol: 'wireguard',
  },
})`,...d.input.parameters?.docs?.source}}},f.input.parameters={...f.input.parameters,docs:{...f.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    initialProtocol: 'trojan',
  },
  play: async ({ canvas, userEvent }) => {
    await userEvent.type(canvas.getByLabelText(/Host \\/ IP/i), '198.51.100.40');
    await userEvent.type(canvas.getByLabelText(/^Port/i), '443');
    await userEvent.click(canvas.getByRole('button', { name: 'Apply to Raw Config' }));
    await expect(await canvas.findByRole('alert')).toHaveTextContent(/Trojan password is required/i);
  },
})`,...f.input.parameters?.docs?.source}}},p.input.parameters={...p.input.parameters,docs:{...p.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: {
    locale: 'ru',
  },
  args: {
    initialProtocol: 'shadowsocks',
  },
})`,...p.input.parameters?.docs?.source}}}})))()}h();export{p as RussianLocale,f as ValidationError,u as VlessDefault,d as WireGuardPeer,m as __namedExportsOrder};