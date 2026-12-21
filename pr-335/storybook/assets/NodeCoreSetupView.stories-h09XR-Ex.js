import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./preview-CzKw292N.js";import{c as r,r as i}from"./fixtures-CIl3XDD7.js";import{n as a,t as o}from"./NodeCoreSetupView-iIAF8wam.js";var s,c,l,u,d,f,p,m;function h(){return(h=e((()=>{n(),r(),a(),s=i[0],c=t.meta({title:`Nodes/NodeCoreSetupView`,component:o,args:{node:{...s,core_type:`none`,core_configured:!1,core_running:!1,installed_cores:[{type:`xray`,available:!1,service_active:!1,managed:!1},{type:`haproxy`,available:!0,version:`2.8.5`,service_active:!1,managed:!1}]},activatingCore:null,installActive:!1,onActivateCore:()=>{},onOpenXrayInstall:()=>{},onOpenSingboxInstall:()=>{}}}),l=c.story({}),u=c.story({args:{node:{...s,core_type:`none`,core_configured:!1,core_running:!1,installed_cores:[{type:`xray`,available:!0,version:`25.5.1`,service_active:!1,managed:!0},{type:`haproxy`,available:!0,version:`2.8.5`,service_active:!1,managed:!1},{type:`singbox`,available:!0,version:`1.12.0`,service_active:!1,managed:!0}]}}}),d=c.story({args:{node:{...s,core_type:`none`,core_configured:!1,core_running:!1,installed_cores:[{type:`xray`,available:!0,version:`25.5.1`,service_active:!1,managed:!0},{type:`haproxy`,available:!0,version:`2.8.5`,service_active:!1,managed:!1},{type:`singbox`,available:!0,version:`1.12.0`,service_active:!1,managed:!0,build_tags:{known:!0,has_v2ray_api:!1,has_clash_api:!0}}]}}}),f=c.story({args:{activatingCore:`xray`}}),p=c.story({globals:{locale:`ru`}}),m=[`XrayNotInstalled`,`XrayInstalledManaged`,`SingboxOfficialBuild`,`ActivatingXray`,`RussianLocale`],l.input.parameters={...l.input.parameters,docs:{...l.input.parameters?.docs,source:{originalSource:`meta.story({})`,...l.input.parameters?.docs?.source}}},u.input.parameters={...u.input.parameters,docs:{...u.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    node: {
      ...baseNode,
      core_type: 'none',
      core_configured: false,
      core_running: false,
      installed_cores: [
        { type: 'xray', available: true, version: '25.5.1', service_active: false, managed: true },
        { type: 'haproxy', available: true, version: '2.8.5', service_active: false, managed: false },
        { type: 'singbox', available: true, version: '1.12.0', service_active: false, managed: true },
      ],
    },
  },
})`,...u.input.parameters?.docs?.source}}},d.input.parameters={...d.input.parameters,docs:{...d.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    node: {
      ...baseNode,
      core_type: 'none',
      core_configured: false,
      core_running: false,
      installed_cores: [
        { type: 'xray', available: true, version: '25.5.1', service_active: false, managed: true },
        { type: 'haproxy', available: true, version: '2.8.5', service_active: false, managed: false },
        {
          type: 'singbox',
          available: true,
          version: '1.12.0',
          service_active: false,
          managed: true,
          build_tags: { known: true, has_v2ray_api: false, has_clash_api: true },
        },
      ],
    },
  },
})`,...d.input.parameters?.docs?.source}}},f.input.parameters={...f.input.parameters,docs:{...f.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    activatingCore: 'xray',
  },
})`,...f.input.parameters?.docs?.source}}},p.input.parameters={...p.input.parameters,docs:{...p.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: {
    locale: 'ru',
  },
})`,...p.input.parameters?.docs?.source}}}})))()}h();export{f as ActivatingXray,p as RussianLocale,d as SingboxOfficialBuild,u as XrayInstalledManaged,l as XrayNotInstalled,m as __namedExportsOrder};