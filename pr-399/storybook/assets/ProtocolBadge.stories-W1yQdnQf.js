import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-C8Fx_0eq.js";import{t as a}from"./jsx-runtime-DclU3Yl9.js";import{A as o,k as s}from"./ui-BSvTms5n.js";var c,l,u,d,f,p,m,h;function g(){return(g=e((()=>{n(),i(),o(),c=a(),t(),{expect:l}=__STORYBOOK_MODULE_TEST__,u=r.meta({title:`UI/ProtocolBadge`,component:s,args:{protocol:`xhttp`}}),d=[`vless`,`xhttp`,`vision`,`hysteria2`,`anytls`,`tuic`,`vmess`,`trojan`,`shadowsocks`,`socks`,`ws`,`grpc`,`httpupgrade`,`tcp`,`udp`],f=u.story({render:()=>(0,c.jsx)(`div`,{className:`flex flex-wrap items-center gap-2`,children:d.map(e=>(0,c.jsx)(s,{protocol:e,size:`xs`},e))}),play:async({canvasElement:e})=>{let t=Array.from(e.querySelectorAll(`.waygate-pill`));await l(t.length).toBe(d.length)}}),p=u.story({render:()=>(0,c.jsxs)(`div`,{className:`flex flex-wrap items-center gap-2`,children:[(0,c.jsx)(s,{protocol:`vless`,suffix:`reality`,showIcon:!0,size:`sm`}),(0,c.jsx)(s,{protocol:`hysteria2`,suffix:`udp`,showIcon:!0,size:`sm`}),(0,c.jsx)(s,{protocol:`anytls`,showIcon:!0,size:`sm`}),(0,c.jsx)(s,{protocol:`socks`,suffix:`5`,showIcon:!0,size:`sm`}),(0,c.jsx)(s,{protocol:`trojan`,showIcon:!0,size:`sm`}),(0,c.jsx)(s,{protocol:`shadowsocks`,showIcon:!0,size:`sm`}),(0,c.jsx)(s,{protocol:`custom-proto`,size:`xs`})]})}),m=u.story({render:()=>(0,c.jsxs)(`div`,{className:`flex max-w-[140px] items-center gap-1`,children:[(0,c.jsx)(s,{protocol:`hysteria2`,size:`xs`,truncate:!0}),(0,c.jsx)(s,{protocol:`httpupgrade`,size:`xs`,truncate:!0})]})}),h=[`AllProtocols`,`WithIconsAndSuffixes`,`TruncatedInNarrowCell`],f.input.parameters={...f.input.parameters,docs:{...f.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () => (
    <div className="flex flex-wrap items-center gap-2">
      {SHOWCASE_PROTOCOLS.map((protocol) => (
        <ProtocolBadge key={protocol} protocol={protocol} size="xs" />
      ))}
    </div>
  ),
  play: async ({ canvasElement }) => {
    const badges = Array.from(canvasElement.querySelectorAll('.waygate-pill'));
    await expect(badges.length).toBe(SHOWCASE_PROTOCOLS.length);
  },
})`,...f.input.parameters?.docs?.source}}},p.input.parameters={...p.input.parameters,docs:{...p.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () => (
    <div className="flex flex-wrap items-center gap-2">
      <ProtocolBadge protocol="vless" suffix="reality" showIcon size="sm" />
      <ProtocolBadge protocol="hysteria2" suffix="udp" showIcon size="sm" />
      <ProtocolBadge protocol="anytls" showIcon size="sm" />
      <ProtocolBadge protocol="socks" suffix="5" showIcon size="sm" />
      <ProtocolBadge protocol="trojan" showIcon size="sm" />
      <ProtocolBadge protocol="shadowsocks" showIcon size="sm" />
      <ProtocolBadge protocol="custom-proto" size="xs" />
    </div>
  ),
})`,...p.input.parameters?.docs?.source}}},m.input.parameters={...m.input.parameters,docs:{...m.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () => (
    <div className="flex max-w-[140px] items-center gap-1">
      <ProtocolBadge protocol="hysteria2" size="xs" truncate />
      <ProtocolBadge protocol="httpupgrade" size="xs" truncate />
    </div>
  ),
})`,...m.input.parameters?.docs?.source}}}})))()}g();export{f as AllProtocols,m as TruncatedInNarrowCell,p as WithIconsAndSuffixes,h as __namedExportsOrder};