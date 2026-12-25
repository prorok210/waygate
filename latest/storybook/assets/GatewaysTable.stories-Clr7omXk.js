import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-nyD3Ns8V.js";import{n as a,t as o}from"./GatewaysTable-D8IhMtbV.js";function s(e,t,n){return{id:e,name:`gw-${t}-0${e}`,protocol:t,summary:{protocol:t,host:`198.51.100.${10+e}`,port:t===`wireguard`?51820:t===`shadowsocks`?8388:443,transport:t===`wireguard`?`udp`:`tcp`,security:t===`vless`?`reality`:t===`wireguard`?`wireguard`:t===`socks`?`none`:`tls`,...t===`vless`||t===`trojan`?{sni:`up.example.com`}:{}},last_probe_ok:n===`healthy`||n!==`failed`&&null,last_probe_rtt_ms:n===`healthy`?24+e:n===`failed`?1500:0,last_probe_egress_ip:n===`healthy`?`203.0.113.${10+e}`:``,last_probe_error:n===`failed`?`tls handshake timeout`:``,last_probe_at:n===`unprobed`?null:`2026-12-02T14:55:00Z`,created_at:`2026-12-01T10:00:00Z`,updated_at:`2026-12-02T14:55:00Z`}}var c,l,u,d,f,p,m,h,g,_,v,y,b,x;function S(){return(S=e((()=>{n(),i(),a(),t(),{expect:c,fn:l}=__STORYBOOK_MODULE_TEST__,u=[s(1,`vless`,`healthy`),s(2,`shadowsocks`,`healthy`),s(3,`vmess`,`unprobed`),s(4,`trojan`,`failed`),s(5,`wireguard`,`healthy`),s(6,`socks`,`unprobed`),s(7,`http`,`healthy`)],d=r.meta({title:`Gateways/GatewaysTable`,component:o,args:{gateways:u,totalCount:u.length,loading:!1,error:null,onRetry:l(),protocolFilter:`all`,onProtocolFilterChange:l(),search:``,onSearchChange:l(),probeNodeLabel:`core-de-02`,onAdd:l(),onProbe:l(),onEdit:l(),onDelete:l()}}),f=d.story({play:async({canvasElement:e})=>{let t=e.querySelector(`tbody tr`);await c(t).not.toBeNull(),await c(t?.querySelector(`button[aria-label="Probe"]`)).not.toBeNull(),await c(t?.querySelector(`button[aria-label="Delete"]`)).not.toBeNull();let n=Array.from(t?.querySelectorAll(`button`)??[]).filter(e=>e.textContent?.trim()===`Edit`||e.getAttribute(`aria-label`)===`Edit`);await c(n).toHaveLength(0)}}),p=d.story({args:{gateways:[],totalCount:0,loading:!0}}),m=d.story({args:{gateways:[],totalCount:0}}),h=d.story({args:{gateways:[],totalCount:u.length,protocolFilter:`wireguard`}}),g=d.story({args:{gateways:[],totalCount:0,error:`Failed to load external gateways.`}}),_=d.story({args:{gateways:[{...s(8,`vless`,`healthy`),name:`eu-central-frankfurt-primary-upstream-ingress-redundancy-pair-01`,summary:{protocol:`vless`,host:`very-long-external-upstream-endpoint-gateway.eu-central.example.com`,port:443,transport:`xhttp`,security:`reality`,sni:`cdn-assets-very-long-sni-hostname.eu-central.example.com`}}],totalCount:1}}),v=d.story({args:{gateways:[{...s(11,`vless`,`healthy`),name:`gw-v6-primary-01`,summary:{protocol:`vless`,host:`2001:db8::55`,port:443,transport:`xhttp`,security:`reality`,sni:`up.example.com`},last_probe_egress_ip:`2001:db8::55`},{...s(12,`socks`,`unprobed`),name:`gw-v6-compressed-02`,summary:{protocol:`socks`,host:`2001:db8::`,port:1080,transport:`tcp`,security:`none`}}],totalCount:2},play:async({canvasElement:e})=>{await c(e.textContent).toContain(`[2001:db8::55]:443`),await c(e.textContent).toContain(`[2001:db8::]:1080`)}}),y=d.story({parameters:{viewport:{options:{mobile390:{name:`Mobile 390×844`,styles:{width:`390px`,height:`844px`},type:`mobile`}}}},globals:{viewport:{value:`mobile390`,isRotated:!1}}}),b=d.story({globals:{locale:`ru`}}),x=[`AllSevenProtocols`,`Loading`,`Empty`,`FilteredEmpty`,`ErrorState`,`LongGatewayAndHostOverflow`,`IPv6Endpoints`,`MobileViewport`,`RussianLocale`],f.input.parameters={...f.input.parameters,docs:{...f.input.parameters?.docs,source:{originalSource:`meta.story({
  play: async ({ canvasElement }) => {
    const firstRow = canvasElement.querySelector('tbody tr');
    await expect(firstRow).not.toBeNull();
    await expect(firstRow?.querySelector('button[aria-label="Probe"]')).not.toBeNull();
    await expect(firstRow?.querySelector('button[aria-label="Delete"]')).not.toBeNull();
    const editButtons = Array.from(firstRow?.querySelectorAll('button') ?? []).filter(
      (btn) => btn.textContent?.trim() === 'Edit' || btn.getAttribute('aria-label') === 'Edit',
    );
    await expect(editButtons).toHaveLength(0);
  },
})`,...f.input.parameters?.docs?.source}}},p.input.parameters={...p.input.parameters,docs:{...p.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    gateways: [],
    totalCount: 0,
    loading: true,
  },
})`,...p.input.parameters?.docs?.source}}},m.input.parameters={...m.input.parameters,docs:{...m.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    gateways: [],
    totalCount: 0,
  },
})`,...m.input.parameters?.docs?.source}}},h.input.parameters={...h.input.parameters,docs:{...h.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    gateways: [],
    totalCount: ALL_PROTOCOL_ROWS.length,
    protocolFilter: 'wireguard',
  },
})`,...h.input.parameters?.docs?.source}}},g.input.parameters={...g.input.parameters,docs:{...g.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    gateways: [],
    totalCount: 0,
    error: 'Failed to load external gateways.',
  },
})`,...g.input.parameters?.docs?.source}}},_.input.parameters={..._.input.parameters,docs:{..._.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    gateways: [
      {
        ...makeStoryGateway(8, 'vless', 'healthy'),
        name: 'eu-central-frankfurt-primary-upstream-ingress-redundancy-pair-01',
        summary: {
          protocol: 'vless',
          host: 'very-long-external-upstream-endpoint-gateway.eu-central.example.com',
          port: 443,
          transport: 'xhttp',
          security: 'reality',
          sni: 'cdn-assets-very-long-sni-hostname.eu-central.example.com',
        },
      },
    ],
    totalCount: 1,
  },
})`,..._.input.parameters?.docs?.source}}},v.input.parameters={...v.input.parameters,docs:{...v.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    gateways: [
      {
        ...makeStoryGateway(11, 'vless', 'healthy'),
        name: 'gw-v6-primary-01',
        summary: {
          protocol: 'vless',
          host: '2001:db8::55',
          port: 443,
          transport: 'xhttp',
          security: 'reality',
          sni: 'up.example.com',
        },
        last_probe_egress_ip: '2001:db8::55',
      },
      {
        ...makeStoryGateway(12, 'socks', 'unprobed'),
        name: 'gw-v6-compressed-02',
        summary: {
          protocol: 'socks',
          host: '2001:db8::',
          port: 1080,
          transport: 'tcp',
          security: 'none',
        },
      },
    ],
    totalCount: 2,
  },
  play: async ({ canvasElement }) => {
    await expect(canvasElement.textContent).toContain('[2001:db8::55]:443');
    await expect(canvasElement.textContent).toContain('[2001:db8::]:1080');
  },
})`,...v.input.parameters?.docs?.source}}},y.input.parameters={...y.input.parameters,docs:{...y.input.parameters?.docs,source:{originalSource:`meta.story({
  parameters: {
    viewport: {
      options: {
        mobile390: {
          name: 'Mobile 390×844',
          styles: { width: '390px', height: '844px' },
          type: 'mobile',
        },
      },
    },
  },
  globals: {
    viewport: { value: 'mobile390', isRotated: false },
  },
})`,...y.input.parameters?.docs?.source}}},b.input.parameters={...b.input.parameters,docs:{...b.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: {
    locale: 'ru',
  },
})`,...b.input.parameters?.docs?.source}}}})))()}S();export{f as AllSevenProtocols,m as Empty,g as ErrorState,h as FilteredEmpty,v as IPv6Endpoints,p as Loading,_ as LongGatewayAndHostOverflow,y as MobileViewport,b as RussianLocale,x as __namedExportsOrder};