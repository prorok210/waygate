import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-C8Fx_0eq.js";import{t as a}from"./jsx-runtime-DclU3Yl9.js";import{$ as o,C as s,F as c,J as l,Q as u,S as d,X as f,Y as p,Z as m,g as h,t as g,tt as _,vn as v}from"./ui-BSvTms5n.js";import{Ii as y,Uo as b,is as x,ps as S}from"./i18n-DuareVkV.js";var C,w,T,E,D,O,k,A,j,M,N;function P(){return(P=e((()=>{n(),i(),g(),C=a(),t(),{expect:w,fn:T,screen:E,waitFor:D}=__STORYBOOK_MODULE_TEST__,O=r.meta({title:`UI/EntityDetailDrawer`,component:c,args:{open:!0,onOpenChange:T(),title:`gw-egress-01`,testId:`story-entity-detail`,onEdit:T(),children:null}}),k=O.story({render:e=>(0,C.jsxs)(c,{...e,badges:(0,C.jsx)(h,{variant:`up`,label:`Healthy`,size:`sm`}),leadingActions:(0,C.jsx)(y,{variant:`secondary`,size:`md`,leftIcon:(0,C.jsx)(x,{size:14}),children:`Probe`}),children:[(0,C.jsxs)(f,{children:[(0,C.jsx)(_,{label:`Probe Latency`,value:`28 ms`,tone:`ok`}),(0,C.jsx)(o,{label:`Last Probed`,iso:`2026-12-02T14:55:00Z`})]}),(0,C.jsx)(u,{title:`Connection`,children:(0,C.jsxs)(p,{children:[(0,C.jsx)(m,{label:`Endpoint`,value:`203.0.113.55:443`,copyable:!0}),(0,C.jsx)(m,{label:`SNI`,value:`egress.example.com`,copyable:!0})]})}),(0,C.jsx)(u,{title:`Referenced by Chains`,count:1,children:(0,C.jsx)(l,{items:[{key:1,title:`eu-xhttp-relay`,subtitle:`EU XHTTP Relay`,icon:(0,C.jsx)(v,{size:14}),badge:(0,C.jsx)(h,{variant:`active`,label:`Enabled`,size:`sm`}),to:`/chains/1`}]})})]}),play:async()=>{let e=await E.findByRole(`dialog`);await D(()=>w(e).toBeVisible()),await w(e.querySelector(`svg.lucide-arrow-up-right`)).toBeNull()}}),A=O.story({args:{onEdit:void 0},render:e=>(0,C.jsx)(c,{...e,badges:(0,C.jsx)(h,{variant:`neutral`,label:`Read-only`,size:`sm`}),children:(0,C.jsx)(u,{title:`Row Actions Preview`,children:(0,C.jsxs)(s,{children:[(0,C.jsx)(d,{icon:(0,C.jsx)(x,{size:14}),label:`Probe`,onClick:T()}),(0,C.jsx)(d,{icon:(0,C.jsx)(b,{size:14}),label:`Edit`,onClick:T()}),(0,C.jsx)(d,{tone:`danger`,icon:(0,C.jsx)(S,{size:14}),label:`Delete`,onClick:T()})]})})}),play:async()=>{let e=await E.findByRole(`dialog`);await w(e.querySelector(`button[data-variant="primary"]`)).toBeNull()}}),j=O.story({globals:{theme:`light`},render:k.input.render}),M=O.story({globals:{viewport:{value:`mobile1`}},render:k.input.render}),N=[`Default`,`ViewerReadOnly`,`LightTheme`,`MobileViewport`],k.input.parameters={...k.input.parameters,docs:{...k.input.parameters?.docs,source:{originalSource:`meta.story({
  render: (args) => (
    <EntityDetailDrawer
      {...args}
      badges={<StatusBadge variant="up" label="Healthy" size="sm" />}
      leadingActions={
        <Button variant="secondary" size="md" leftIcon={<Probe size={14} />}>
          Probe
        </Button>
      }
    >
      <DetailMetricGrid>
        <InsetMiniTile label="Probe Latency" value="28 ms" tone="ok" />
        <DetailTimestampTile label="Last Probed" iso="2026-12-02T14:55:00Z" />
      </DetailMetricGrid>
      <DetailSection title="Connection">
        <DetailList>
          <DetailRow label="Endpoint" value="203.0.113.55:443" copyable />
          <DetailRow label="SNI" value="egress.example.com" copyable />
        </DetailList>
      </DetailSection>
      <DetailSection title="Referenced by Chains" count={1}>
        <DetailEntityLinkList
          items={[
            {
              key: 1,
              title: 'eu-xhttp-relay',
              subtitle: 'EU XHTTP Relay',
              icon: <NavChains size={14} />,
              badge: <StatusBadge variant="active" label="Enabled" size="sm" />,
              to: '/chains/1',
            },
          ]}
        />
      </DetailSection>
    </EntityDetailDrawer>
  ),
  play: async () => {
    const dialog = await screen.findByRole('dialog');
    await waitFor(() => expect(dialog).toBeVisible());
    await expect(dialog.querySelector('svg.lucide-arrow-up-right')).toBeNull();
  },
})`,...k.input.parameters?.docs?.source}}},A.input.parameters={...A.input.parameters,docs:{...A.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    onEdit: undefined,
  },
  render: (args) => (
    <EntityDetailDrawer {...args} badges={<StatusBadge variant="neutral" label="Read-only" size="sm" />}>
      <DetailSection title="Row Actions Preview">
        <RowActionsGroup>
          <RowActionButton icon={<Probe size={14} />} label="Probe" onClick={fn()} />
          <RowActionButton icon={<EditIcon size={14} />} label="Edit" onClick={fn()} />
          <RowActionButton tone="danger" icon={<Trash size={14} />} label="Delete" onClick={fn()} />
        </RowActionsGroup>
      </DetailSection>
    </EntityDetailDrawer>
  ),
  play: async () => {
    const dialog = await screen.findByRole('dialog');
    await expect(dialog.querySelector('button[data-variant="primary"]')).toBeNull();
  },
})`,...A.input.parameters?.docs?.source}}},j.input.parameters={...j.input.parameters,docs:{...j.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: { theme: 'light' },
  render: Default.input.render,
})`,...j.input.parameters?.docs?.source}}},M.input.parameters={...M.input.parameters,docs:{...M.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: { viewport: { value: 'mobile1' } },
  render: Default.input.render,
})`,...M.input.parameters?.docs?.source}}}})))()}P();export{k as Default,j as LightTheme,M as MobileViewport,A as ViewerReadOnly,N as __namedExportsOrder};