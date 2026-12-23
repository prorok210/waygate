import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./preview-C1pniJAF.js";import{n as r,t as i}from"./ApplyChangesModal-HXrASFRy.js";var a,o,s,c,l,u,d,f,p,m,h;function g(){return(g=e((()=>{n(),r(),a={has_pending:!0,pending_count:3,disruptive_count:2,nodes:[{node_id:3,node_name:`exit-eu-01`,core_type:`xray`,restart_mode:`restart`,disruptive:!0,reason:`config_changed`},{node_id:2,node_name:`relay-sb-02`,core_type:`singbox`,restart_mode:`reload_disruptive`,disruptive:!0,reason:`not_applied`},{node_id:1,node_name:`entry-ha-03`,core_type:`haproxy`,restart_mode:`reload_graceful`,disruptive:!1,reason:`config_changed`}]},o=t.meta({title:`Cluster/ApplyChangesModal`,component:i,args:{open:!0,pending:a,applying:!1,applyError:null,onOpenChange:()=>{},onConfirmApply:()=>{}}}),s=o.story({}),c=o.story({args:{pending:{has_pending:!0,pending_count:1,disruptive_count:0,nodes:[a.nodes[2]]}}}),l=o.story({args:{applyError:`cluster reconcile failed on node relay-sb-02 (apply): dial tcp 198.51.100.20:9223: connect: connection refused`,pending:{has_pending:!0,pending_count:2,disruptive_count:1,nodes:[{...a.nodes[1],last_error:`dial tcp 198.51.100.20:9223: connect: connection refused`},a.nodes[2]]}}}),u=o.story({args:{pending:{has_pending:!1,pending_count:0,disruptive_count:0,nodes:[]}}}),d=o.story({args:{applying:!0}}),f=o.story({globals:{viewport:{value:`mobile`}}}),p=o.story({globals:{locale:`ru`}}),m=o.story({args:{pending:{has_pending:!0,pending_count:2,disruptive_count:1,nodes:[{node_id:3,node_name:`exit-eu-01`,core_type:`xray`,restart_mode:`restart`,disruptive:!0,reason:`observed_drift`},{node_id:1,node_name:`entry-ha-03`,core_type:`haproxy`,restart_mode:`reload_graceful`,disruptive:!1,reason:`observed_drift`}]}}}),h=[`MixedCoresReverseTopo`,`GracefulHAProxyOnly`,`PartialFailureRetry`,`EmptyState`,`ApplyingLoading`,`MobileViewport`,`RussianLocale`,`ObservedDrift`],s.input.parameters={...s.input.parameters,docs:{...s.input.parameters?.docs,source:{originalSource:`meta.story({})`,...s.input.parameters?.docs?.source}}},c.input.parameters={...c.input.parameters,docs:{...c.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    pending: {
      has_pending: true,
      pending_count: 1,
      disruptive_count: 0,
      nodes: [mixedPending.nodes[2]!],
    },
  },
})`,...c.input.parameters?.docs?.source}}},l.input.parameters={...l.input.parameters,docs:{...l.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    applyError:
      'cluster reconcile failed on node relay-sb-02 (apply): dial tcp 198.51.100.20:9223: connect: connection refused',
    pending: {
      has_pending: true,
      pending_count: 2,
      disruptive_count: 1,
      nodes: [
        {
          ...mixedPending.nodes[1]!,
          last_error: 'dial tcp 198.51.100.20:9223: connect: connection refused',
        },
        mixedPending.nodes[2]!,
      ],
    },
  },
})`,...l.input.parameters?.docs?.source}}},u.input.parameters={...u.input.parameters,docs:{...u.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    pending: {
      has_pending: false,
      pending_count: 0,
      disruptive_count: 0,
      nodes: [],
    },
  },
})`,...u.input.parameters?.docs?.source}}},d.input.parameters={...d.input.parameters,docs:{...d.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    applying: true,
  },
})`,...d.input.parameters?.docs?.source}}},f.input.parameters={...f.input.parameters,docs:{...f.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: {
    viewport: { value: 'mobile' },
  },
})`,...f.input.parameters?.docs?.source}}},p.input.parameters={...p.input.parameters,docs:{...p.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: {
    locale: 'ru',
  },
})`,...p.input.parameters?.docs?.source}}},m.input.parameters={...m.input.parameters,docs:{...m.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    pending: {
      has_pending: true,
      pending_count: 2,
      disruptive_count: 1,
      nodes: [
        {
          node_id: 3,
          node_name: 'exit-eu-01',
          core_type: 'xray',
          restart_mode: 'restart',
          disruptive: true,
          reason: 'observed_drift',
        },
        {
          node_id: 1,
          node_name: 'entry-ha-03',
          core_type: 'haproxy',
          restart_mode: 'reload_graceful',
          disruptive: false,
          reason: 'observed_drift',
        },
      ],
    },
  },
})`,...m.input.parameters?.docs?.source}}}})))()}g();export{d as ApplyingLoading,u as EmptyState,c as GracefulHAProxyOnly,s as MixedCoresReverseTopo,f as MobileViewport,m as ObservedDrift,l as PartialFailureRetry,p as RussianLocale,h as __namedExportsOrder};