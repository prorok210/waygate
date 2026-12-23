import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./preview-DFvVe1Lq.js";import{t as r}from"./jsx-runtime-DclU3Yl9.js";import{a as i,i as a,r as o}from"./fixturesNodeDetail-DgW-2Bvx.js";import{n as s,r as c,t as l}from"./NodeDetailHeader-k09LZe-2.js";var u,d,f,p,m,h,g,_,v,y,b,x,S,C;function w(){return(w=e((()=>{n(),i(),c(),u=r(),d=o(1),f=o(2),p=a(1),m=t.meta({title:`Nodes/NodeDetailHeader`,component:l,args:{detail:{...d,node:{...d.node,public_ipv4:`198.51.100.11`,public_ipv6:`2001:db8:cafe:11::1`,publish_ipv6:!0,wg_ip:`10.250.0.11`,agent_version:`0.5.0`,last_core_version:`25.5.1`,core_running:!0}},hostInfo:p}}),h=m.story({}),g=m.story({args:{detail:{...f,node:{...f.node,core_type:`haproxy`,core_configured:!0,core_running:!1,public_ipv4:`198.51.100.12`,public_ipv6:`2001:db8:dead:beef::12`,publish_ipv6:!1,wg_ip:`10.250.0.12`,agent_version:`0.5.0`,last_core_version:`2.8.5`,last_error:`haproxy service exited unexpectedly (code 1)`},xray_status:{...f.xray_status,xray_up:!1}}}}),_=m.story({args:{detail:{...d,node:{...d.node,core_type:`none`,core_configured:!1,core_running:!1,public_ipv6:``,publish_ipv6:!1,agent_version:`0.5.0`,last_core_version:``,last_xray_version:``,last_error:``},xray_status:{...d.xray_status,xray_up:!1,last_xray_version:``}}}}),v=m.story({render:e=>(0,u.jsxs)(`div`,{className:`flex flex-col gap-3`,children:[(0,u.jsx)(s,{detail:e.detail,showInstallNotice:!0,coreInstallStatus:{job_id:`inst-story-hdr-1`,core_type:`xray`,state:`downloading`,version:`v25.6.0`,previous_version:`v25.5.1`,progress_pct:48},onOpenCoreTab:()=>{}}),(0,u.jsx)(l,{...e})]})}),y=m.story({args:{detail:{...d,node:{...d.node,name:`edge-reverse-01`,agent_addr:``,wg_ip:``,public_ipv4:`203.0.113.41`,public_ipv6:``,publish_ipv6:!1,connection_mode:`reverse`,agent_id:`agent-edge-reverse-01`,tunnel:{connected:!0,transport:`mtls`,remote_addr:`203.0.113.41:51422`,connected_at:`2026-12-05T10:00:00Z`,uptime_sec:7265}}}}}),b=m.story({args:{detail:{...d,node:{...d.node,name:`edge-reverse-02`,agent_addr:``,wg_ip:``,public_ipv4:`203.0.113.42`,public_ipv6:``,publish_ipv6:!1,connection_mode:`reverse`,agent_id:`agent-edge-reverse-02`,last_status:`down`,tunnel:{connected:!1,transport:`wss`,uptime_sec:0}}}}}),x=m.story({args:{detail:{...d,node:{...d.node,name:`exit-us-03`,client_transport:`vision`,transit_transport:`vision`,config_mode:`template`,public_ipv4:`203.0.113.77`,public_ipv6:`2001:db8::77`,publish_ipv6:!1,wg_ip:`10.250.0.3`,agent_version:`0.5.0`,last_core_version:`25.5.1`,core_running:!0}}}}),S=m.story({globals:{locale:`ru`}}),C=[`XrayRunningWithPublishedIPv6`,`HAProxyDownTransitIPv6`,`AgentOnlyNotConfigured`,`ActiveInstallNotice`,`ReverseTunnelConnected`,`ReverseTunnelDisconnected`,`VisionWithTemplateOverride`,`RussianLocale`],h.input.parameters={...h.input.parameters,docs:{...h.input.parameters?.docs,source:{originalSource:`meta.story({})`,...h.input.parameters?.docs?.source}}},g.input.parameters={...g.input.parameters,docs:{...g.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    detail: {
      ...haproxyDetail,
      node: {
        ...haproxyDetail.node,
        core_type: 'haproxy',
        core_configured: true,
        core_running: false,
        public_ipv4: '198.51.100.12',
        public_ipv6: '2001:db8:dead:beef::12',
        publish_ipv6: false,
        wg_ip: '10.250.0.12',
        agent_version: '0.5.0',
        last_core_version: '2.8.5',
        last_error: 'haproxy service exited unexpectedly (code 1)',
      },
      xray_status: {
        ...haproxyDetail.xray_status,
        xray_up: false,
      },
    },
  },
})`,...g.input.parameters?.docs?.source}}},_.input.parameters={..._.input.parameters,docs:{..._.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    detail: {
      ...xrayDetail,
      node: {
        ...xrayDetail.node,
        core_type: 'none',
        core_configured: false,
        core_running: false,
        public_ipv6: '',
        publish_ipv6: false,
        agent_version: '0.5.0',
        last_core_version: '',
        last_xray_version: '',
        last_error: '',
      },
      xray_status: {
        ...xrayDetail.xray_status,
        xray_up: false,
        last_xray_version: '',
      },
    },
  },
})`,..._.input.parameters?.docs?.source}}},v.input.parameters={...v.input.parameters,docs:{...v.input.parameters?.docs,source:{originalSource:`meta.story({
  render: (args) => (
    <div className="flex flex-col gap-3">
      <NodeDetailNotices
        detail={args.detail}
        showInstallNotice
        coreInstallStatus={{
          job_id: 'inst-story-hdr-1',
          core_type: 'xray',
          state: 'downloading',
          version: 'v25.6.0',
          previous_version: 'v25.5.1',
          progress_pct: 48,
        }}
        onOpenCoreTab={() => {}}
      />
      <NodeDetailHeader {...args} />
    </div>
  ),
})`,...v.input.parameters?.docs?.source}}},y.input.parameters={...y.input.parameters,docs:{...y.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    detail: {
      ...xrayDetail,
      node: {
        ...xrayDetail.node,
        name: 'edge-reverse-01',
        agent_addr: '',
        wg_ip: '',
        public_ipv4: '203.0.113.41',
        public_ipv6: '',
        publish_ipv6: false,
        connection_mode: 'reverse',
        agent_id: 'agent-edge-reverse-01',
        tunnel: {
          connected: true,
          transport: 'mtls',
          remote_addr: '203.0.113.41:51422',
          connected_at: '2026-12-05T10:00:00Z',
          uptime_sec: 7265,
        },
      },
    },
  },
})`,...y.input.parameters?.docs?.source}}},b.input.parameters={...b.input.parameters,docs:{...b.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    detail: {
      ...xrayDetail,
      node: {
        ...xrayDetail.node,
        name: 'edge-reverse-02',
        agent_addr: '',
        wg_ip: '',
        public_ipv4: '203.0.113.42',
        public_ipv6: '',
        publish_ipv6: false,
        connection_mode: 'reverse',
        agent_id: 'agent-edge-reverse-02',
        last_status: 'down',
        tunnel: {
          connected: false,
          transport: 'wss',
          uptime_sec: 0,
        },
      },
    },
  },
})`,...b.input.parameters?.docs?.source}}},x.input.parameters={...x.input.parameters,docs:{...x.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    detail: {
      ...xrayDetail,
      node: {
        ...xrayDetail.node,
        name: 'exit-us-03',
        client_transport: 'vision',
        transit_transport: 'vision',
        config_mode: 'template',
        public_ipv4: '203.0.113.77',
        public_ipv6: '2001:db8::77',
        publish_ipv6: false,
        wg_ip: '10.250.0.3',
        agent_version: '0.5.0',
        last_core_version: '25.5.1',
        core_running: true,
      },
    },
  },
})`,...x.input.parameters?.docs?.source}}},S.input.parameters={...S.input.parameters,docs:{...S.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: {
    locale: 'ru',
  },
})`,...S.input.parameters?.docs?.source}}}})))()}w();export{v as ActiveInstallNotice,_ as AgentOnlyNotConfigured,g as HAProxyDownTransitIPv6,y as ReverseTunnelConnected,b as ReverseTunnelDisconnected,S as RussianLocale,x as VisionWithTemplateOverride,h as XrayRunningWithPublishedIPv6,C as __namedExportsOrder};