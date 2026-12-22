import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./preview-C82lhm2h.js";import{c as r,d as i}from"./client-BlonVUwP.js";import{n as a,t as o}from"./XrayInstallDialog-DvEwgkAM.js";var s,c,l,u,d,f,p,m,h,g;function _(){return(_=e((()=>{n(),r(),a(),s=t.meta({title:`Nodes/XrayInstallDialog`,component:o,args:{open:!0,nodeName:`core-de-02`,submitting:!1,onOpenChange:()=>{},onSubmit:()=>{}}}),c=s.story({args:{open:!0,nodeName:`agent-fresh-01`,installedVersion:void 0,managed:!1}}),l=s.story({args:{open:!0,nodeName:`core-de-02`,installedVersion:`25.4.0`,managed:!0}}),u=s.story({args:{open:!0,nodeName:`core-de-02`,installedVersion:`25.5.1`,managed:!0,submitError:new i({status:409,code:`version_already_installed`,error:`xray v25.5.1 is already installed on node`})}}),d=s.story({args:{open:!0,nodeName:`core-de-02`,installedVersion:`25.4.0`,managed:!0,submitError:new i({status:409,code:`install_in_progress`,error:`another core installation job is already active`})}}),f=s.story({globals:{locale:`ru`},args:{open:!0,nodeName:`core-de-02`,installedVersion:`25.4.0`,managed:!0}}),p={items:[{version:`1.12.2`,tag:`v1.12.2`,published_at:`2026-12-10T10:00:00Z`,latest:!0,prerelease:!1,asset_name:`sing-box-1.12.2-linux-amd64.tar.gz`,sha256:`a3f9c81e72b04d6f81c2e5a9b4d70f3e6c8a1b2d9e4f7a0c3b6d8e1f49b2d710`,download_url:`https://github.com/SagerNet/sing-box/releases/download/v1.12.2/sing-box-1.12.2-linux-amd64.tar.gz`},{version:`1.11.4`,tag:`v1.11.4`,published_at:`2026-10-14T10:00:00Z`,latest:!1,prerelease:!1,asset_name:`sing-box-1.11.4-linux-amd64.tar.gz`,sha256:`9c1d4e7f2a8b5c0d3e6f9a2b5c8d1e4f7a0b3c6d9e2f5a8b1c4d7e0f3a6b9c84`,download_url:`https://github.com/SagerNet/sing-box/releases/download/v1.11.4/sing-box-1.11.4-linux-amd64.tar.gz`}],loading:!1,error:!1,arch:`amd64`,repo:`SagerNet/sing-box`,includePrerelease:!1,onIncludePrereleaseChange:()=>{},onRefresh:()=>{}},m=s.story({args:{open:!0,nodeName:`edge-eu-01`,coreType:`singbox`,installedVersion:`1.11.4`,managed:!0,releaseCatalog:p}}),h=s.story({args:{open:!0,nodeName:`edge-eu-01`,coreType:`singbox`,releaseCatalog:{items:[],loading:!1,error:!0,arch:`amd64`,includePrerelease:!1,onIncludePrereleaseChange:()=>{},onRefresh:()=>{}}}}),g=[`FreshInstall`,`UpgradeManaged`,`ConflictVersionAlreadyInstalled`,`ConflictInstallInProgress`,`RussianLocale`,`SingboxReleasePicker`,`GitHubUnavailableFallback`],c.input.parameters={...c.input.parameters,docs:{...c.input.parameters?.docs,source:{originalSource:`meta.story({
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
    locale: 'ru',
  },
  args: {
    open: true,
    nodeName: 'core-de-02',
    installedVersion: '25.4.0',
    managed: true,
  },
})`,...f.input.parameters?.docs?.source}}},m.input.parameters={...m.input.parameters,docs:{...m.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    open: true,
    nodeName: 'edge-eu-01',
    coreType: 'singbox',
    installedVersion: '1.11.4',
    managed: true,
    releaseCatalog: MOCK_SINGBOX_CATALOG,
  },
})`,...m.input.parameters?.docs?.source}}},h.input.parameters={...h.input.parameters,docs:{...h.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    open: true,
    nodeName: 'edge-eu-01',
    coreType: 'singbox',
    releaseCatalog: {
      items: [],
      loading: false,
      error: true,
      arch: 'amd64',
      includePrerelease: false,
      onIncludePrereleaseChange: () => {},
      onRefresh: () => {},
    },
  },
})`,...h.input.parameters?.docs?.source}}}})))()}_();export{d as ConflictInstallInProgress,u as ConflictVersionAlreadyInstalled,c as FreshInstall,h as GitHubUnavailableFallback,f as RussianLocale,m as SingboxReleasePicker,l as UpgradeManaged,g as __namedExportsOrder};