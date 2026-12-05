import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{Mo as t,R as n,jo as r,n as i,on as a,po as o,r as s}from"./iframe-BSG-BJGU.js";var c,l,u,d,f;function p(){return(p=e((()=>{r(),i(),n(),c=o(),t(),{fn:l}=__STORYBOOK_MODULE_TEST__,u=s.meta({title:`UI/InlineAlertBanner`,component:a,args:{severity:`warning`,code:`HEARTBEAT_DELAYED`,message:`exit-us-03 missed 2 consecutive agent heartbeats over wg0.`}}),d=u.story({render:()=>(0,c.jsxs)(`div`,{className:`flex max-w-2xl flex-col gap-3`,children:[(0,c.jsx)(a,{severity:`success`,code:`SYNCED`,message:`Cluster configuration applied to all 3 nodes.`}),(0,c.jsx)(a,{severity:`info`,code:`DRY_RUN`,message:`Template validated locally without restarting xray.`}),(0,c.jsx)(a,{severity:`warning`,code:`RATE_LIMITED`,message:`Cloudflare DNS API rate limit encountered during rotation.`,retryAfterSec:30,action:{label:`Retry`,onClick:l()}}),(0,c.jsx)(a,{severity:`error`,code:`APPLY_FAILED`,message:`Agent rejected configuration: invalid reality_short_id length.`,action:{label:`Inspect Config`,onClick:l()}})]})}),f=[`AllSeverities`],d.input.parameters={...d.input.parameters,docs:{...d.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () => (
    <div className="flex max-w-2xl flex-col gap-3">
      <InlineAlertBanner
        severity="success"
        code="SYNCED"
        message="Cluster configuration applied to all 3 nodes."
      />
      <InlineAlertBanner
        severity="info"
        code="DRY_RUN"
        message="Template validated locally without restarting xray."
      />
      <InlineAlertBanner
        severity="warning"
        code="RATE_LIMITED"
        message="Cloudflare DNS API rate limit encountered during rotation."
        retryAfterSec={30}
        action={{ label: 'Retry', onClick: fn() }}
      />
      <InlineAlertBanner
        severity="error"
        code="APPLY_FAILED"
        message="Agent rejected configuration: invalid reality_short_id length."
        action={{ label: 'Inspect Config', onClick: fn() }}
      />
    </div>
  ),
})`,...d.input.parameters?.docs?.source}}}})))()}p();export{d as AllSeverities,f as __namedExportsOrder};