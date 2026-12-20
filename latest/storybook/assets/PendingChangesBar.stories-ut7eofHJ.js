import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./preview-BccOa6-W.js";import{t as r}from"./jsx-runtime-DclU3Yl9.js";import{n as i,t as a}from"./PendingChangesBar-DvXyP4Gp.js";var o,s,c,l,u,d,f,p,m,h,g,_;function v(){return(v=e((()=>{n(),i(),o=r(),s={has_pending:!0,pending_count:4,disruptive_count:3,nodes:[{node_id:1,node_name:`exit-eu-01`,core_type:`xray`,restart_mode:`restart`,disruptive:!0,reason:`config_changed`},{node_id:2,node_name:`relay-sb-02`,core_type:`singbox`,restart_mode:`reload_disruptive`,disruptive:!0,reason:`not_applied`},{node_id:3,node_name:`entry-ha-03`,core_type:`haproxy`,restart_mode:`reload_graceful`,disruptive:!1,reason:`config_changed`},{node_id:4,node_name:`entry-xr-04`,core_type:`xray`,restart_mode:`restart`,disruptive:!0,reason:`config_changed`,last_error:`dial tcp 198.51.100.40:9223: connect: connection refused`}]},c={has_pending:!0,pending_count:1,disruptive_count:0,nodes:[{node_id:3,node_name:`entry-ha-03`,core_type:`haproxy`,restart_mode:`reload_graceful`,disruptive:!1,reason:`config_changed`}]},l=t.meta({title:`Cluster/PendingChangesBar`,component:a,args:{pending:s,applying:!1,onOpenModal:()=>{}}}),u=l.story({}),d=l.story({args:{pending:c}}),f=l.story({args:{pending:{has_pending:!1,pending_count:0,disruptive_count:0,nodes:[]}}}),p=l.story({args:{applying:!0}}),m=l.story({args:{pending:{has_pending:!0,pending_count:5,disruptive_count:4,nodes:[{...s.nodes[0],node_name:`edge-eu-central-frankfurt-primary-ingress-01.example.com`},{...s.nodes[1],node_name:`relay-ap-southeast-singapore-backup-node-02.example.com`},{...s.nodes[2],node_name:`entry-us-east-virginia-haproxy-passthrough-03.example.com`},{...s.nodes[3],node_name:`exit-nl-amsterdam-high-capacity-node-04.example.com`},{node_id:5,node_name:`exit-fi-helsinki-secondary-node-05.example.com`,core_type:`xray`,restart_mode:`restart`,disruptive:!0,reason:`config_changed`}]}}}),h=l.story({globals:{viewport:{value:`mobile`}},decorators:[e=>(0,o.jsx)(`div`,{className:`w-[375px] max-w-full`,children:(0,o.jsx)(e,{})})]}),g=l.story({globals:{locale:`ru`}}),_=[`DisruptiveWithOverflow`,`GracefulOnly`,`EmptyHidden`,`ApplyingLoading`,`LongNamesOverflow`,`MobileViewport`,`RussianLocale`],u.input.parameters={...u.input.parameters,docs:{...u.input.parameters?.docs,source:{originalSource:`meta.story({})`,...u.input.parameters?.docs?.source}}},d.input.parameters={...d.input.parameters,docs:{...d.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    pending: gracefulOnlyPending,
  },
})`,...d.input.parameters?.docs?.source}}},f.input.parameters={...f.input.parameters,docs:{...f.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    pending: {
      has_pending: false,
      pending_count: 0,
      disruptive_count: 0,
      nodes: [],
    },
  },
})`,...f.input.parameters?.docs?.source}}},p.input.parameters={...p.input.parameters,docs:{...p.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    applying: true,
  },
})`,...p.input.parameters?.docs?.source}}},m.input.parameters={...m.input.parameters,docs:{...m.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    pending: {
      has_pending: true,
      pending_count: 5,
      disruptive_count: 4,
      nodes: [
        {
          ...multiDisruptivePending.nodes[0]!,
          node_name: 'edge-eu-central-frankfurt-primary-ingress-01.example.com',
        },
        {
          ...multiDisruptivePending.nodes[1]!,
          node_name: 'relay-ap-southeast-singapore-backup-node-02.example.com',
        },
        {
          ...multiDisruptivePending.nodes[2]!,
          node_name: 'entry-us-east-virginia-haproxy-passthrough-03.example.com',
        },
        {
          ...multiDisruptivePending.nodes[3]!,
          node_name: 'exit-nl-amsterdam-high-capacity-node-04.example.com',
        },
        {
          node_id: 5,
          node_name: 'exit-fi-helsinki-secondary-node-05.example.com',
          core_type: 'xray',
          restart_mode: 'restart',
          disruptive: true,
          reason: 'config_changed',
        },
      ],
    },
  },
})`,...m.input.parameters?.docs?.source}}},h.input.parameters={...h.input.parameters,docs:{...h.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: {
    viewport: { value: 'mobile' },
  },
  decorators: [
    (Story) => (
      <div className="w-[375px] max-w-full">
        <Story />
      </div>
    ),
  ],
})`,...h.input.parameters?.docs?.source}}},g.input.parameters={...g.input.parameters,docs:{...g.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: {
    locale: 'ru',
  },
})`,...g.input.parameters?.docs?.source}}}})))()}v();export{p as ApplyingLoading,u as DisruptiveWithOverflow,f as EmptyHidden,d as GracefulOnly,m as LongNamesOverflow,h as MobileViewport,g as RussianLocale,_ as __namedExportsOrder};