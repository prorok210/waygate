import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{m as t,n,p as r,t as i}from"./preview-Cw74-0eq.js";import{t as a}from"./jsx-runtime-DclU3Yl9.js";import{_n as o,bn as s,c,gn as l,hn as u,mn as d,vn as f,yn as p}from"./i18n-B8mwG6dH.js";var m,h,g,_,v,y,b;function x(){return(x=e((()=>{c(),i(),t(),m=a(),h=[`vless`,`shadowsocks`,`vmess`,`trojan`,`wireguard`,`socks`,`http`],g=n.meta({title:`Gateways/IngressProtocolBadge`,component:r,args:{protocol:`vless`}}),_=g.story({render:()=>(0,m.jsxs)(`div`,{className:`flex flex-col gap-5 rounded-lg border border-line-hairline bg-surface p-5`,children:[(0,m.jsx)(`div`,{className:`flex flex-wrap items-center gap-2`,children:h.map(e=>(0,m.jsx)(r,{protocol:e},e))}),(0,m.jsxs)(`div`,{className:`flex flex-col gap-2 border-t border-line-divider pt-4`,children:[(0,m.jsx)(`span`,{className:`type-header text-fg-muted`,children:`14px & 16px Monochrome SVG Scaling`}),(0,m.jsxs)(`div`,{className:`flex flex-wrap items-center gap-4 text-fg`,children:[(0,m.jsxs)(`span`,{className:`inline-flex items-center gap-1.5 type-mono-sm`,children:[(0,m.jsx)(f,{size:14}),(0,m.jsx)(f,{size:16}),(0,m.jsx)(`span`,{children:`VLESS`})]}),(0,m.jsxs)(`span`,{className:`inline-flex items-center gap-1.5 type-mono-sm`,children:[(0,m.jsx)(u,{size:14}),(0,m.jsx)(u,{size:16}),(0,m.jsx)(`span`,{children:`SS`})]}),(0,m.jsxs)(`span`,{className:`inline-flex items-center gap-1.5 type-mono-sm`,children:[(0,m.jsx)(p,{size:14}),(0,m.jsx)(p,{size:16}),(0,m.jsx)(`span`,{children:`VMess`})]}),(0,m.jsxs)(`span`,{className:`inline-flex items-center gap-1.5 type-mono-sm`,children:[(0,m.jsx)(o,{size:14}),(0,m.jsx)(o,{size:16}),(0,m.jsx)(`span`,{children:`Trojan`})]}),(0,m.jsxs)(`span`,{className:`inline-flex items-center gap-1.5 type-mono-sm`,children:[(0,m.jsx)(s,{size:14}),(0,m.jsx)(s,{size:16}),(0,m.jsx)(`span`,{children:`WireGuard`})]}),(0,m.jsxs)(`span`,{className:`inline-flex items-center gap-1.5 type-mono-sm`,children:[(0,m.jsx)(l,{size:14}),(0,m.jsx)(l,{size:16}),(0,m.jsx)(`span`,{children:`SOCKS5`})]}),(0,m.jsxs)(`span`,{className:`inline-flex items-center gap-1.5 type-mono-sm`,children:[(0,m.jsx)(d,{size:14}),(0,m.jsx)(d,{size:16}),(0,m.jsx)(`span`,{children:`HTTP`})]})]})]})]})}),v=g.story({render:()=>(0,m.jsx)(`div`,{className:`flex w-64 flex-wrap gap-1.5 rounded-md border border-line-hairline bg-surface p-3`,children:h.map(e=>(0,m.jsx)(r,{protocol:e},e))})}),y=g.story({globals:{locale:`ru`},render:()=>(0,m.jsx)(`div`,{className:`flex flex-wrap items-center gap-2 rounded-lg border border-line-hairline bg-surface p-4`,children:h.map(e=>(0,m.jsx)(r,{protocol:e},e))})}),b=[`AllProtocols`,`NarrowContainer`,`RussianLocale`],_.input.parameters={..._.input.parameters,docs:{..._.input.parameters?.docs,source:{originalSource:`meta.story({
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
})`,..._.input.parameters?.docs?.source}}},v.input.parameters={...v.input.parameters,docs:{...v.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () => (
    <div className="flex w-64 flex-wrap gap-1.5 rounded-md border border-line-hairline bg-surface p-3">
      {ALL_PROTOCOLS.map((protocol) => (
        <IngressProtocolBadge key={protocol} protocol={protocol} />
      ))}
    </div>
  ),
})`,...v.input.parameters?.docs?.source}}},y.input.parameters={...y.input.parameters,docs:{...y.input.parameters?.docs,source:{originalSource:`meta.story({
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
})`,...y.input.parameters?.docs?.source}}}})))()}x();export{_ as AllProtocols,v as NarrowContainer,y as RussianLocale,b as __namedExportsOrder};