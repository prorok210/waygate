import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-B29Ko3CT.js";import{t as a}from"./jsx-runtime-DclU3Yl9.js";import{ar as o,f as s,ir as c,nr as l,or as u,rr as d,sr as f,tr as p}from"./i18n-DcltAn-X.js";import{n as m,t as h}from"./IngressProtocolBadge-HIbHX9PH.js";var g,_,v,y,b,x,S,C;function w(){return(w=e((()=>{n(),s(),i(),m(),g=a(),t(),{expect:_}=__STORYBOOK_MODULE_TEST__,v=[`vless`,`shadowsocks`,`vmess`,`trojan`,`wireguard`,`socks`,`http`],y=r.meta({title:`Gateways/IngressProtocolBadge`,component:h,args:{protocol:`vless`}}),b=y.story({render:()=>(0,g.jsxs)(`div`,{className:`flex flex-col gap-5 rounded-lg border border-line-hairline bg-surface p-5`,children:[(0,g.jsx)(`div`,{className:`flex flex-wrap items-center gap-2`,children:v.map(e=>(0,g.jsx)(h,{protocol:e},e))}),(0,g.jsxs)(`div`,{className:`flex flex-col gap-2 border-t border-line-divider pt-4`,children:[(0,g.jsx)(`span`,{className:`type-header text-fg-muted`,children:`14px & 16px Monochrome SVG Scaling`}),(0,g.jsxs)(`div`,{className:`flex flex-wrap items-center gap-4 text-fg`,children:[(0,g.jsxs)(`span`,{className:`inline-flex items-center gap-1.5 type-mono-sm`,children:[(0,g.jsx)(o,{size:14}),(0,g.jsx)(o,{size:16}),(0,g.jsx)(`span`,{children:`VLESS`})]}),(0,g.jsxs)(`span`,{className:`inline-flex items-center gap-1.5 type-mono-sm`,children:[(0,g.jsx)(l,{size:14}),(0,g.jsx)(l,{size:16}),(0,g.jsx)(`span`,{children:`SS`})]}),(0,g.jsxs)(`span`,{className:`inline-flex items-center gap-1.5 type-mono-sm`,children:[(0,g.jsx)(u,{size:14}),(0,g.jsx)(u,{size:16}),(0,g.jsx)(`span`,{children:`VMess`})]}),(0,g.jsxs)(`span`,{className:`inline-flex items-center gap-1.5 type-mono-sm`,children:[(0,g.jsx)(c,{size:14}),(0,g.jsx)(c,{size:16}),(0,g.jsx)(`span`,{children:`Trojan`})]}),(0,g.jsxs)(`span`,{className:`inline-flex items-center gap-1.5 type-mono-sm`,children:[(0,g.jsx)(f,{size:14}),(0,g.jsx)(f,{size:16}),(0,g.jsx)(`span`,{children:`WireGuard`})]}),(0,g.jsxs)(`span`,{className:`inline-flex items-center gap-1.5 type-mono-sm`,children:[(0,g.jsx)(d,{size:14}),(0,g.jsx)(d,{size:16}),(0,g.jsx)(`span`,{children:`SOCKS5`})]}),(0,g.jsxs)(`span`,{className:`inline-flex items-center gap-1.5 type-mono-sm`,children:[(0,g.jsx)(p,{size:14}),(0,g.jsx)(p,{size:16}),(0,g.jsx)(`span`,{children:`HTTP`})]})]})]})]}),play:async({canvasElement:e})=>{let t=Array.from(e.querySelectorAll(`.waygate-pill`));await _(t.length).toBe(v.length);for(let e of t)await _(getComputedStyle(e).lineHeight).toBe(`12px`)}}),x=y.story({render:()=>(0,g.jsx)(`div`,{className:`flex w-64 flex-wrap gap-1.5 rounded-md border border-line-hairline bg-surface p-3`,children:v.map(e=>(0,g.jsx)(h,{protocol:e},e))})}),S=y.story({globals:{locale:`ru`},render:()=>(0,g.jsx)(`div`,{className:`flex flex-wrap items-center gap-2 rounded-lg border border-line-hairline bg-surface p-4`,children:v.map(e=>(0,g.jsx)(h,{protocol:e},e))})}),C=[`AllProtocols`,`NarrowContainer`,`RussianLocale`],b.input.parameters={...b.input.parameters,docs:{...b.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () => (
    <div className="flex flex-col gap-5 rounded-lg border border-line-hairline bg-surface p-5">
      <div className="flex flex-wrap items-center gap-2">
        {ALL_PROTOCOLS.map((protocol) => (
          <IngressProtocolBadge key={protocol} protocol={protocol} />
        ))}
      </div>

      <div className="flex flex-col gap-2 border-t border-line-divider pt-4">
        <span className="type-header text-fg-muted">14px &amp; 16px Monochrome SVG Scaling</span>
        <div className="flex flex-wrap items-center gap-4 text-fg">
          <span className="inline-flex items-center gap-1.5 type-mono-sm">
            <ProtocolVlessIcon size={14} />
            <ProtocolVlessIcon size={16} />
            <span>VLESS</span>
          </span>
          <span className="inline-flex items-center gap-1.5 type-mono-sm">
            <ProtocolShadowsocksIcon size={14} />
            <ProtocolShadowsocksIcon size={16} />
            <span>SS</span>
          </span>
          <span className="inline-flex items-center gap-1.5 type-mono-sm">
            <ProtocolVmessIcon size={14} />
            <ProtocolVmessIcon size={16} />
            <span>VMess</span>
          </span>
          <span className="inline-flex items-center gap-1.5 type-mono-sm">
            <ProtocolTrojanIcon size={14} />
            <ProtocolTrojanIcon size={16} />
            <span>Trojan</span>
          </span>
          <span className="inline-flex items-center gap-1.5 type-mono-sm">
            <ProtocolWireguardIcon size={14} />
            <ProtocolWireguardIcon size={16} />
            <span>WireGuard</span>
          </span>
          <span className="inline-flex items-center gap-1.5 type-mono-sm">
            <ProtocolSocksIcon size={14} />
            <ProtocolSocksIcon size={16} />
            <span>SOCKS5</span>
          </span>
          <span className="inline-flex items-center gap-1.5 type-mono-sm">
            <ProtocolHttpIcon size={14} />
            <ProtocolHttpIcon size={16} />
            <span>HTTP</span>
          </span>
        </div>
      </div>
    </div>
  ),
  play: async ({ canvasElement }) => {
    const badges = Array.from(canvasElement.querySelectorAll('.waygate-pill'));
    await expect(badges.length).toBe(ALL_PROTOCOLS.length);
    for (const badge of badges) {
      await expect(getComputedStyle(badge).lineHeight).toBe('12px');
    }
  },
})`,...b.input.parameters?.docs?.source}}},x.input.parameters={...x.input.parameters,docs:{...x.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () => (
    <div className="flex w-64 flex-wrap gap-1.5 rounded-md border border-line-hairline bg-surface p-3">
      {ALL_PROTOCOLS.map((protocol) => (
        <IngressProtocolBadge key={protocol} protocol={protocol} />
      ))}
    </div>
  ),
})`,...x.input.parameters?.docs?.source}}},S.input.parameters={...S.input.parameters,docs:{...S.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: {
    locale: 'ru',
  },
  render: () => (
    <div className="flex flex-wrap items-center gap-2 rounded-lg border border-line-hairline bg-surface p-4">
      {ALL_PROTOCOLS.map((protocol) => (
        <IngressProtocolBadge key={protocol} protocol={protocol} />
      ))}
    </div>
  ),
})`,...S.input.parameters?.docs?.source}}}})))()}w();export{b as AllProtocols,x as NarrowContainer,S as RussianLocale,C as __namedExportsOrder};