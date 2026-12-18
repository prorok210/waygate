import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./preview-BZxoqmNO.js";import{c as r,r as i}from"./fixtures-BbhOHahP.js";import{n as a,t as o}from"./NodeCoreSetupView-BZzKAnfO.js";var s,c,l,u,d,f,p;function m(){return(m=e((()=>{n(),r(),a(),s=i[0],c=t.meta({title:`Nodes/NodeCoreSetupView`,component:o,args:{node:{...s,core_type:`none`,core_configured:!1,core_running:!1,installed_cores:[{type:`xray`,available:!1,service_active:!1,managed:!1},{type:`haproxy`,available:!0,version:`2.8.5`,service_active:!1,managed:!1}]},activatingCore:null,installActive:!1,onActivateCore:()=>{},onOpenXrayInstall:()=>{},onOpenSingboxInstall:()=>{}}}),l=c.story({}),u=c.story({args:{node:{...s,core_type:`none`,core_configured:!1,core_running:!1,installed_cores:[{type:`xray`,available:!0,version:`25.5.1`,service_active:!1,managed:!0},{type:`haproxy`,available:!0,version:`2.8.5`,service_active:!1,managed:!1},{type:`singbox`,available:!0,version:`1.12.0`,service_active:!1,managed:!0}]}}}),d=c.story({args:{activatingCore:`xray`}}),f=c.story({globals:{locale:`ru`}}),p=[`XrayNotInstalled`,`XrayInstalledManaged`,`ActivatingXray`,`RussianLocale`],l.input.parameters={...l.input.parameters,docs:{...l.input.parameters?.docs,source:{originalSource:`meta.story({})`,...l.input.parameters?.docs?.source}}},u.input.parameters={...u.input.parameters,docs:{...u.input.parameters?.docs,source:{originalSource:`meta.story({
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
    activatingCore: 'xray',
  },
})`,...d.input.parameters?.docs?.source}}},f.input.parameters={...f.input.parameters,docs:{...f.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: {
    locale: 'ru',
  },
})`,...f.input.parameters?.docs?.source}}}})))()}m();export{d as ActivatingXray,f as RussianLocale,u as XrayInstalledManaged,l as XrayNotInstalled,p as __namedExportsOrder};