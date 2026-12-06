import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{D as t,E as n}from"./emotion-EJbHKSKA.js";import{_ as r,n as i,t as a,v as o}from"./preview-C0fXNQKK.js";function s(e,t,n){return{id:e,name:`gw-${t}-0${e}`,protocol:t,summary:{protocol:t,host:`198.51.100.${10+e}`,port:t===`wireguard`?51820:t===`shadowsocks`?8388:443,transport:t===`wireguard`?`udp`:`tcp`,security:t===`vless`?`reality`:t===`wireguard`?`wireguard`:t===`socks`?`none`:`tls`,...t===`vless`||t===`trojan`?{sni:`up.example.com`}:{}},last_probe_ok:n===`healthy`||n!==`failed`&&null,last_probe_rtt_ms:n===`healthy`?24+e:n===`failed`?1500:0,last_probe_egress_ip:n===`healthy`?`203.0.113.${10+e}`:``,last_probe_error:n===`failed`?`tls handshake timeout`:``,last_probe_at:n===`unprobed`?null:`2026-12-02T14:55:00Z`,created_at:`2026-12-01T10:00:00Z`,updated_at:`2026-12-02T14:55:00Z`}}var c,l,u,d,f,p,m,h,g,_,v,y;function b(){return(b=e((()=>{n(),a(),o(),t(),{fn:c}=__STORYBOOK_MODULE_TEST__,l=[s(1,`vless`,`healthy`),s(2,`shadowsocks`,`healthy`),s(3,`vmess`,`unprobed`),s(4,`trojan`,`failed`),s(5,`wireguard`,`healthy`),s(6,`socks`,`unprobed`),s(7,`http`,`healthy`)],u=i.meta({title:`Gateways/GatewaysTable`,component:r,args:{gateways:l,totalCount:l.length,loading:!1,error:null,onRetry:c(),protocolFilter:`all`,onProtocolFilterChange:c(),search:``,onSearchChange:c(),probeNodeLabel:`core-de-02`,onAdd:c(),onProbe:c(),onEdit:c(),onDelete:c()}}),d=u.story({}),f=u.story({args:{gateways:[],totalCount:0,loading:!0}}),p=u.story({args:{gateways:[],totalCount:0}}),m=u.story({args:{gateways:[],totalCount:l.length,protocolFilter:`wireguard`}}),h=u.story({args:{gateways:[],totalCount:0,error:`Failed to load external gateways.`}}),g=u.story({args:{gateways:[{...s(8,`vless`,`healthy`),name:`eu-central-frankfurt-primary-upstream-ingress-redundancy-pair-01`,summary:{protocol:`vless`,host:`very-long-external-upstream-endpoint-gateway.eu-central.example.com`,port:443,transport:`xhttp`,security:`reality`,sni:`cdn-assets-very-long-sni-hostname.eu-central.example.com`}}],totalCount:1}}),_=u.story({parameters:{viewport:{options:{mobile390:{name:`Mobile 390×844`,styles:{width:`390px`,height:`844px`},type:`mobile`}}}},globals:{viewport:{value:`mobile390`,isRotated:!1}}}),v=u.story({globals:{locale:`ru`}}),y=[`AllSevenProtocols`,`Loading`,`Empty`,`FilteredEmpty`,`ErrorState`,`LongGatewayAndHostOverflow`,`MobileViewport`,`RussianLocale`],d.input.parameters={...d.input.parameters,docs:{...d.input.parameters?.docs,source:{originalSource:`meta.story({})`,...d.input.parameters?.docs?.source}}},f.input.parameters={...f.input.parameters,docs:{...f.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    gateways: [],
    totalCount: 0,
    loading: true,
  },
})`,...f.input.parameters?.docs?.source}}},p.input.parameters={...p.input.parameters,docs:{...p.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    gateways: [],
    totalCount: 0,
  },
})`,...p.input.parameters?.docs?.source}}},m.input.parameters={...m.input.parameters,docs:{...m.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    gateways: [],
    totalCount: ALL_PROTOCOL_ROWS.length,
    protocolFilter: 'wireguard',
  },
})`,...m.input.parameters?.docs?.source}}},h.input.parameters={...h.input.parameters,docs:{...h.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    gateways: [],
    totalCount: 0,
    error: 'Failed to load external gateways.',
  },
})`,...h.input.parameters?.docs?.source}}},g.input.parameters={...g.input.parameters,docs:{...g.input.parameters?.docs,source:{originalSource:`meta.story({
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
})`,...g.input.parameters?.docs?.source}}},_.input.parameters={..._.input.parameters,docs:{..._.input.parameters?.docs,source:{originalSource:`meta.story({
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
})`,..._.input.parameters?.docs?.source}}},v.input.parameters={...v.input.parameters,docs:{...v.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: {
    locale: 'ru',
  },
})`,...v.input.parameters?.docs?.source}}}})))()}b();export{d as AllSevenProtocols,p as Empty,h as ErrorState,m as FilteredEmpty,f as Loading,g as LongGatewayAndHostOverflow,_ as MobileViewport,v as RussianLocale,y as __namedExportsOrder};