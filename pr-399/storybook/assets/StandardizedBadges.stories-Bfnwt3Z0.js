import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-C8Fx_0eq.js";import{t as a}from"./jsx-runtime-DclU3Yl9.js";import{Ft as o,It as s,Vt as c,b as l,k as u,t as d}from"./ui-BSvTms5n.js";var f,p,m,h,g,_,v,y,b,x,S;function C(){return(C=e((()=>{n(),i(),d(),f=a(),t(),{expect:p,within:m}=__STORYBOOK_MODULE_TEST__,h=r.meta({title:`UI/StandardizedBadges`,component:u,args:{protocol:`vless`}}),g=[`vless`,`hysteria2`,`anytls`,`tuic`,`trojan`,`vmess`,`shadowsocks`,`wireguard`,`socks5`,`http`],_=[`xhttp`,`vision`,`ws`,`grpc`,`httpupgrade`,`tcp`,`udp`],v=h.story({render:()=>(0,f.jsxs)(`div`,{className:`flex flex-col gap-4`,children:[(0,f.jsx)(`div`,{className:`flex flex-wrap items-center gap-2`,children:g.map(e=>(0,f.jsx)(u,{protocol:e},e))}),(0,f.jsx)(`div`,{className:`flex flex-wrap items-center gap-2`,children:g.map(e=>(0,f.jsx)(u,{protocol:e,showIcon:!0},`${e}-icon`))}),(0,f.jsxs)(`div`,{className:`flex flex-wrap items-center gap-2`,children:[_.map(e=>(0,f.jsx)(u,{protocol:e},e)),(0,f.jsx)(u,{protocol:`vless`,suffix:`vision`})]})]}),play:async({canvasElement:e})=>{let t=m(e);await p(t.getByText(`vless · vision`)).toBeVisible(),await p(t.getAllByText(`anytls`)).toHaveLength(2)}}),y=h.story({render:()=>(0,f.jsxs)(`div`,{className:`flex flex-col gap-4`,children:[(0,f.jsxs)(`div`,{className:`flex flex-wrap items-center gap-2`,children:[(0,f.jsx)(o,{coreType:`xray`}),(0,f.jsx)(o,{coreType:`singbox`}),(0,f.jsx)(o,{coreType:`haproxy`}),(0,f.jsx)(o,{coreType:`none`,label:`Not configured`})]}),(0,f.jsxs)(`div`,{className:`flex items-center gap-4`,children:[(0,f.jsx)(s,{coreType:`xray`,size:20,title:`Xray`}),(0,f.jsx)(s,{coreType:`singbox`,size:20,title:`sing-box`}),(0,f.jsx)(s,{coreType:`haproxy`,size:20,title:`HAProxy`}),(0,f.jsx)(s,{coreType:`none`,size:20,title:`None`})]}),(0,f.jsxs)(`div`,{className:`flex flex-wrap items-center gap-2`,children:[(0,f.jsx)(l,{mode:`reality`}),(0,f.jsx)(l,{mode:`tls`}),(0,f.jsx)(l,{mode:`none`,label:`None (Loopback)`})]})]})}),b=h.story({render:()=>(0,f.jsxs)(`div`,{className:`flex max-w-md flex-col gap-2 rounded-lg border border-line-hairline bg-surface p-4`,children:[(0,f.jsxs)(`div`,{className:`flex items-center justify-between gap-4`,children:[(0,f.jsx)(`span`,{className:`type-meta text-fg-muted`,children:`IPv4`}),(0,f.jsx)(c,{value:`198.51.100.42`,label:`IPv4`,align:`end`})]}),(0,f.jsxs)(`div`,{className:`flex items-center justify-between gap-4`,children:[(0,f.jsx)(`span`,{className:`type-meta text-fg-muted`,children:`IPv6`}),(0,f.jsx)(c,{value:`2001:db8:85a3::7334`,label:`IPv6`,align:`end`})]}),(0,f.jsxs)(`div`,{className:`flex items-center justify-between gap-4`,children:[(0,f.jsx)(`span`,{className:`type-meta text-fg-muted`,children:`Long domain`}),(0,f.jsx)(c,{value:`very-long-edge-gateway-subdomain.eu-central.example.com`,label:`Domain`,align:`end`})]}),(0,f.jsxs)(`div`,{className:`flex items-center justify-between gap-4`,children:[(0,f.jsx)(`span`,{className:`type-meta text-fg-muted`,children:`Empty`}),(0,f.jsx)(c,{value:``,align:`end`})]})]})}),x=h.story({globals:{theme:`light`},render:()=>(0,f.jsxs)(`div`,{className:`flex flex-wrap items-center gap-2`,children:[g.map(e=>(0,f.jsx)(u,{protocol:e},e)),(0,f.jsx)(o,{coreType:`xray`}),(0,f.jsx)(o,{coreType:`singbox`}),(0,f.jsx)(o,{coreType:`haproxy`}),(0,f.jsx)(l,{mode:`none`})]})}),S=[`AllProtocolsAndTransports`,`CoresAndSecurityBadges`,`CopyableAddresses`,`LightThemeShowcase`],v.input.parameters={...v.input.parameters,docs:{...v.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () => (
    <div className="flex flex-col gap-4">
      <div className="flex flex-wrap items-center gap-2">
        {PROXY_PROTOCOLS.map((proto) => (
          <ProtocolBadge key={proto} protocol={proto} />
        ))}
      </div>
      <div className="flex flex-wrap items-center gap-2">
        {PROXY_PROTOCOLS.map((proto) => (
          <ProtocolBadge key={\`\${proto}-icon\`} protocol={proto} showIcon />
        ))}
      </div>
      <div className="flex flex-wrap items-center gap-2">
        {TRANSPORTS.map((tr) => (
          <ProtocolBadge key={tr} protocol={tr} />
        ))}
        <ProtocolBadge protocol="vless" suffix="vision" />
      </div>
    </div>
  ),
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await expect(canvas.getByText('vless · vision')).toBeVisible();
    await expect(canvas.getAllByText('anytls')).toHaveLength(2);
  },
})`,...v.input.parameters?.docs?.source}}},y.input.parameters={...y.input.parameters,docs:{...y.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () => (
    <div className="flex flex-col gap-4">
      <div className="flex flex-wrap items-center gap-2">
        <CoreBadge coreType="xray" />
        <CoreBadge coreType="singbox" />
        <CoreBadge coreType="haproxy" />
        <CoreBadge coreType="none" label="Not configured" />
      </div>
      <div className="flex items-center gap-4">
        <CoreIcon coreType="xray" size={20} title="Xray" />
        <CoreIcon coreType="singbox" size={20} title="sing-box" />
        <CoreIcon coreType="haproxy" size={20} title="HAProxy" />
        <CoreIcon coreType="none" size={20} title="None" />
      </div>
      <div className="flex flex-wrap items-center gap-2">
        <SecurityBadge mode="reality" />
        <SecurityBadge mode="tls" />
        <SecurityBadge mode="none" label="None (Loopback)" />
      </div>
    </div>
  ),
})`,...y.input.parameters?.docs?.source}}},b.input.parameters={...b.input.parameters,docs:{...b.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () => (
    <div className="flex max-w-md flex-col gap-2 rounded-lg border border-line-hairline bg-surface p-4">
      <div className="flex items-center justify-between gap-4">
        <span className="type-meta text-fg-muted">IPv4</span>
        <CopyableValue value="198.51.100.42" label="IPv4" align="end" />
      </div>
      <div className="flex items-center justify-between gap-4">
        <span className="type-meta text-fg-muted">IPv6</span>
        <CopyableValue value="2001:db8:85a3::7334" label="IPv6" align="end" />
      </div>
      <div className="flex items-center justify-between gap-4">
        <span className="type-meta text-fg-muted">Long domain</span>
        <CopyableValue
          value="very-long-edge-gateway-subdomain.eu-central.example.com"
          label="Domain"
          align="end"
        />
      </div>
      <div className="flex items-center justify-between gap-4">
        <span className="type-meta text-fg-muted">Empty</span>
        <CopyableValue value="" align="end" />
      </div>
    </div>
  ),
})`,...b.input.parameters?.docs?.source}}},x.input.parameters={...x.input.parameters,docs:{...x.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: { theme: 'light' },
  render: () => (
    <div className="flex flex-wrap items-center gap-2">
      {PROXY_PROTOCOLS.map((proto) => (
        <ProtocolBadge key={proto} protocol={proto} />
      ))}
      <CoreBadge coreType="xray" />
      <CoreBadge coreType="singbox" />
      <CoreBadge coreType="haproxy" />
      <SecurityBadge mode="none" />
    </div>
  ),
})`,...x.input.parameters?.docs?.source}}}})))()}C();export{v as AllProtocolsAndTransports,b as CopyableAddresses,y as CoresAndSecurityBadges,x as LightThemeShowcase,S as __namedExportsOrder};