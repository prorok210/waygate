import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{gt as t,ht as n,n as r,t as i}from"./preview-d1mH9DQG.js";import{n as a,t as o}from"./NodeDetailHeader-B6RU6Q15.js";var s,c,l,u,d,f,p,m,h,g,_,v;function y(){return(y=e((()=>{i(),t(),a(),s=n(1),c=n(2),l=r.meta({title:`Nodes/NodeDetailHeader`,component:o,args:{detail:{...s,node:{...s.node,public_ipv4:`198.51.100.11`,public_ipv6:`2001:db8:cafe:11::1`,publish_ipv6:!0,wg_ip:`10.250.0.11`,agent_version:`0.5.0`,last_core_version:`25.5.1`,core_running:!0}}}}),u=l.story({}),d=l.story({args:{detail:{...c,node:{...c.node,core_type:`haproxy`,core_configured:!0,core_running:!1,public_ipv4:`198.51.100.12`,public_ipv6:`2001:db8:dead:beef::12`,publish_ipv6:!1,wg_ip:`10.250.0.12`,agent_version:`0.5.0`,last_core_version:`2.8.5`,last_error:`haproxy service exited unexpectedly (code 1)`},xray_status:{...c.xray_status,xray_up:!1}}}}),f=l.story({args:{detail:{...s,node:{...s.node,core_type:`none`,core_configured:!1,core_running:!1,public_ipv6:``,publish_ipv6:!1,agent_version:`0.5.0`,last_core_version:``,last_xray_version:``,last_error:``},xray_status:{...s.xray_status,xray_up:!1,last_xray_version:``}}}}),p=l.story({args:{showInstallNotice:!0,coreInstallStatus:{job_id:`inst-story-hdr-1`,core_type:`xray`,state:`downloading`,version:`v25.6.0`,previous_version:`v25.5.1`,progress_pct:48},onOpenCoreTab:()=>{}}}),m=l.story({args:{detail:{...s,node:{...s.node,name:`edge-reverse-01`,agent_addr:``,wg_ip:``,public_ipv4:`203.0.113.41`,public_ipv6:``,publish_ipv6:!1,connection_mode:`reverse`,agent_id:`agent-edge-reverse-01`,tunnel:{connected:!0,transport:`mtls`,remote_addr:`203.0.113.41:51422`,connected_at:`2026-12-05T10:00:00Z`,uptime_sec:7265}}}}}),h=l.story({args:{detail:{...s,node:{...s.node,name:`edge-reverse-02`,agent_addr:``,wg_ip:``,public_ipv4:`203.0.113.42`,public_ipv6:``,publish_ipv6:!1,connection_mode:`reverse`,agent_id:`agent-edge-reverse-02`,last_status:`down`,tunnel:{connected:!1,transport:`wss`,uptime_sec:0}}}}}),g=l.story({args:{detail:{...s,node:{...s.node,name:`exit-us-03`,client_transport:`vision`,transit_transport:`vision`,config_mode:`template`,public_ipv4:`203.0.113.77`,public_ipv6:`2001:db8::77`,publish_ipv6:!1,wg_ip:`10.250.0.3`,agent_version:`0.5.0`,last_core_version:`25.5.1`,core_running:!0}}}}),_=l.story({globals:{locale:`ru`}}),v=[`XrayRunningWithPublishedIPv6`,`HAProxyDownTransitIPv6`,`AgentOnlyNotConfigured`,`ActiveInstallNotice`,`ReverseTunnelConnected`,`ReverseTunnelDisconnected`,`VisionWithTemplateOverride`,`RussianLocale`],u.input.parameters={...u.input.parameters,docs:{...u.input.parameters?.docs,source:{originalSource:`meta.story({})`,...u.input.parameters?.docs?.source}}},d.input.parameters={...d.input.parameters,docs:{...d.input.parameters?.docs,source:{originalSource:`meta.story({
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
})`,...d.input.parameters?.docs?.source}}},f.input.parameters={...f.input.parameters,docs:{...f.input.parameters?.docs,source:{originalSource:`meta.story({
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
})`,...f.input.parameters?.docs?.source}}},p.input.parameters={...p.input.parameters,docs:{...p.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    showInstallNotice: true,
    coreInstallStatus: {
      job_id: 'inst-story-hdr-1',
      core_type: 'xray',
      state: 'downloading',
      version: 'v25.6.0',
      previous_version: 'v25.5.1',
      progress_pct: 48,
    },
    onOpenCoreTab: () => {},
  },
})`,...p.input.parameters?.docs?.source}}},m.input.parameters={...m.input.parameters,docs:{...m.input.parameters?.docs,source:{originalSource:`meta.story({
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
})`,...m.input.parameters?.docs?.source}}},h.input.parameters={...h.input.parameters,docs:{...h.input.parameters?.docs,source:{originalSource:`meta.story({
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
})`,...h.input.parameters?.docs?.source}}},g.input.parameters={...g.input.parameters,docs:{...g.input.parameters?.docs,source:{originalSource:`meta.story({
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
})`,...g.input.parameters?.docs?.source}}},_.input.parameters={..._.input.parameters,docs:{..._.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: {
    locale: 'ru',
  },
})`,..._.input.parameters?.docs?.source}}}})))()}y();export{p as ActiveInstallNotice,f as AgentOnlyNotConfigured,d as HAProxyDownTransitIPv6,m as ReverseTunnelConnected,h as ReverseTunnelDisconnected,_ as RussianLocale,g as VisionWithTemplateOverride,u as XrayRunningWithPublishedIPv6,v as __namedExportsOrder};