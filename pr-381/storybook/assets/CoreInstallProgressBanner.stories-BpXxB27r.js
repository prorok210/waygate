import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./preview-beBZs_oX.js";import{n as r,t as i}from"./CoreInstallProgressBanner-BYwkRxde.js";var a,o,s,c,l,u,d,f,p;function m(){return(m=e((()=>{n(),r(),a=t.meta({title:`Nodes/CoreInstallProgressBanner`,component:i,args:{status:{job_id:`inst-story-01`,core_type:`xray`,state:`verifying`,version:`v25.5.1`,previous_version:`v25.4.0`,progress_pct:55}}}),o=a.story({}),s=a.story({args:{status:{job_id:`inst-story-02`,core_type:`xray`,state:`restarting`,version:`v25.5.1`,previous_version:`v25.5.1`,reinstall:!0,progress_pct:92}}}),c=a.story({args:{status:{job_id:`inst-story-03`,core_type:`xray`,state:`succeeded`,version:`v25.5.1`,previous_version:`v25.4.0`,progress_pct:100},onDismiss:()=>{}}}),l=a.story({args:{status:{job_id:`inst-story-04`,core_type:`xray`,state:`rolled_back`,version:`v25.5.1`,previous_version:`v25.4.0`,progress_pct:100,error:`candidate xray -test validation failed: exit status 23`},onDismiss:()=>{}}}),u=a.story({args:{status:{job_id:`inst-story-05`,core_type:`xray`,state:`failed`,version:`v25.5.1`,progress_pct:35,error:`download failed: unexpected HTTP 404 from release asset URL`},onDismiss:()=>{}}}),d=a.story({globals:{locale:`ru`},args:{status:{job_id:`inst-story-06`,core_type:`xray`,state:`rolled_back`,version:`v25.5.1`,previous_version:`v25.4.0`,progress_pct:100,error:`candidate xray -test validation failed: exit status 23`},onDismiss:()=>{}}}),f=a.story({args:{status:{job_id:`inst-story-07`,core_type:`singbox`,state:`failed`,version:`1.12.2`,progress_pct:50,error:`agent: artifact SHA-256 mismatch`},onDismiss:()=>{}}}),p=[`ActiveVerifying`,`ActiveRestartingReinstall`,`SucceededUpgrade`,`RolledBack`,`Failed`,`RussianRolledBack`,`SingboxFailed`],o.input.parameters={...o.input.parameters,docs:{...o.input.parameters?.docs,source:{originalSource:`meta.story({})`,...o.input.parameters?.docs?.source}}},s.input.parameters={...s.input.parameters,docs:{...s.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    status: {
      job_id: 'inst-story-02',
      core_type: 'xray',
      state: 'restarting',
      version: 'v25.5.1',
      previous_version: 'v25.5.1',
      reinstall: true,
      progress_pct: 92,
    },
  },
})`,...s.input.parameters?.docs?.source}}},c.input.parameters={...c.input.parameters,docs:{...c.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    status: {
      job_id: 'inst-story-03',
      core_type: 'xray',
      state: 'succeeded',
      version: 'v25.5.1',
      previous_version: 'v25.4.0',
      progress_pct: 100,
    },
    onDismiss: () => {},
  },
})`,...c.input.parameters?.docs?.source}}},l.input.parameters={...l.input.parameters,docs:{...l.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    status: {
      job_id: 'inst-story-04',
      core_type: 'xray',
      state: 'rolled_back',
      version: 'v25.5.1',
      previous_version: 'v25.4.0',
      progress_pct: 100,
      error: 'candidate xray -test validation failed: exit status 23',
    },
    onDismiss: () => {},
  },
})`,...l.input.parameters?.docs?.source}}},u.input.parameters={...u.input.parameters,docs:{...u.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    status: {
      job_id: 'inst-story-05',
      core_type: 'xray',
      state: 'failed',
      version: 'v25.5.1',
      progress_pct: 35,
      error: 'download failed: unexpected HTTP 404 from release asset URL',
    },
    onDismiss: () => {},
  },
})`,...u.input.parameters?.docs?.source}}},d.input.parameters={...d.input.parameters,docs:{...d.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: {
    locale: 'ru',
  },
  args: {
    status: {
      job_id: 'inst-story-06',
      core_type: 'xray',
      state: 'rolled_back',
      version: 'v25.5.1',
      previous_version: 'v25.4.0',
      progress_pct: 100,
      error: 'candidate xray -test validation failed: exit status 23',
    },
    onDismiss: () => {},
  },
})`,...d.input.parameters?.docs?.source}}},f.input.parameters={...f.input.parameters,docs:{...f.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    status: {
      job_id: 'inst-story-07',
      core_type: 'singbox',
      state: 'failed',
      version: '1.12.2',
      progress_pct: 50,
      error: 'agent: artifact SHA-256 mismatch',
    },
    onDismiss: () => {},
  },
})`,...f.input.parameters?.docs?.source}}}})))()}m();export{s as ActiveRestartingReinstall,o as ActiveVerifying,u as Failed,l as RolledBack,d as RussianRolledBack,f as SingboxFailed,c as SucceededUpgrade,p as __namedExportsOrder};