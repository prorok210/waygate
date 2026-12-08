import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./preview-TDBMn0s1.js";import{fr as r,mr as i}from"./queryString-D4sws3ru.js";import{n as a,t as o}from"./XrayInstallDialog-DnMmf3MZ.js";var s,c,l,u,d,f,p;function m(){return(m=e((()=>{n(),r(),a(),s=t.meta({title:`Nodes/XrayInstallDialog`,component:o,args:{open:!0,nodeName:`core-de-02`,submitting:!1,onOpenChange:()=>{},onSubmit:()=>{}}}),c=s.story({args:{open:!0,nodeName:`agent-fresh-01`,installedVersion:void 0,managed:!1}}),l=s.story({args:{open:!0,nodeName:`core-de-02`,installedVersion:`25.4.0`,managed:!0}}),u=s.story({args:{open:!0,nodeName:`core-de-02`,installedVersion:`25.5.1`,managed:!0,submitError:new i({status:409,code:`version_already_installed`,error:`xray v25.5.1 is already installed on node`})}}),d=s.story({args:{open:!0,nodeName:`core-de-02`,installedVersion:`25.4.0`,managed:!0,submitError:new i({status:409,code:`install_in_progress`,error:`another core installation job is already active`})}}),f=s.story({globals:{lang:`ru`},args:{open:!0,nodeName:`core-de-02`,installedVersion:`25.4.0`,managed:!0}}),p=[`FreshInstall`,`UpgradeManaged`,`ConflictVersionAlreadyInstalled`,`ConflictInstallInProgress`,`RussianLocale`],c.input.parameters={...c.input.parameters,docs:{...c.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    open: true,
    nodeName: 'agent-fresh-01',
    installedVersion: undefined,
    managed: false,
  },
})`,...c.input.parameters?.docs?.source}}},l.input.parameters={...l.input.parameters,docs:{...l.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    open: true,
    nodeName: 'core-de-02',
    installedVersion: '25.4.0',
    managed: true,
  },
})`,...l.input.parameters?.docs?.source}}},u.input.parameters={...u.input.parameters,docs:{...u.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    open: true,
    nodeName: 'core-de-02',
    installedVersion: '25.5.1',
    managed: true,
    submitError: new ApiError({
      status: 409,
      code: 'version_already_installed',
      error: 'xray v25.5.1 is already installed on node',
    }),
  },
})`,...u.input.parameters?.docs?.source}}},d.input.parameters={...d.input.parameters,docs:{...d.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    open: true,
    nodeName: 'core-de-02',
    installedVersion: '25.4.0',
    managed: true,
    submitError: new ApiError({
      status: 409,
      code: 'install_in_progress',
      error: 'another core installation job is already active',
    }),
  },
})`,...d.input.parameters?.docs?.source}}},f.input.parameters={...f.input.parameters,docs:{...f.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: {
    lang: 'ru',
  },
  args: {
    open: true,
    nodeName: 'core-de-02',
    installedVersion: '25.4.0',
    managed: true,
  },
})`,...f.input.parameters?.docs?.source}}}})))()}m();export{d as ConflictInstallInProgress,u as ConflictVersionAlreadyInstalled,c as FreshInstall,f as RussianLocale,l as UpgradeManaged,p as __namedExportsOrder};