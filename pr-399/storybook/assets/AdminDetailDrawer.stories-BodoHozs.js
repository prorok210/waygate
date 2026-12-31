import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-C8Fx_0eq.js";import{t as a}from"./jsx-runtime-DclU3Yl9.js";import{F as o,Q as s,Y as c,Z as l,g as u,mt as d,t as f,wt as p}from"./ui-BSvTms5n.js";import{H as m,Ii as h,m as g,t as _}from"./i18n-DuareVkV.js";function v({admin:e,isSelf:t=!1,onClose:n,onResetPassword:r}){let{t:i}=g(),a=e?i(`admins.roles.${e.role}`):``,f=e?i(`admins.roles.${e.role}Desc`):``;return(0,y.jsx)(o,{open:!!e,onOpenChange:e=>{e||n()},width:480,title:e?.username??``,subtitle:e?`#${e.id}`:void 0,testId:`admin-detail-drawer`,leadingActions:e?(0,y.jsx)(h,{type:`button`,variant:`secondary`,size:`md`,onClick:()=>{n(),r(e)},children:i(`admins.resetPassword`)}):void 0,badges:e?(0,y.jsxs)(y.Fragment,{children:[(0,y.jsx)(m,{size:`sm`,className:`bg-capsule text-fg`,children:a}),t?(0,y.jsx)(m,{size:`sm`,className:`bg-accent-tint text-accent-signal`,children:i(`admins.youBadge`)}):null,(0,y.jsx)(u,{variant:e.totp_enabled?`active`:`muted`,tone:e.totp_enabled?`ok`:`muted`,size:`sm`,label:e.totp_enabled?i(`admins.twoFaEnabled`):i(`admins.twoFaDisabled`)})]}):void 0,children:e?(0,y.jsxs)(y.Fragment,{children:[(0,y.jsx)(s,{title:i(`admins.detail.sectionRoleScope`),children:(0,y.jsx)(`p`,{className:`type-body m-0 text-fg-secondary`,children:f})}),(0,y.jsx)(s,{title:i(`admins.detail.sectionAccount`),children:(0,y.jsxs)(c,{children:[(0,y.jsx)(l,{label:i(`admins.detail.fieldCreated`),value:d(e.created_at),mono:!0}),(0,y.jsx)(l,{label:i(`admins.detail.fieldUpdated`),value:d(e.updated_at),mono:!0})]})})]}):null})}var y;function b(){return(b=e((()=>{p(),f(),_(),y=a()})))()}var x,S,C,w,T,E,D,O,k,A;function j(){return(j=e((()=>{n(),i(),b(),t(),{expect:x,fn:S,screen:C,waitFor:w}=__STORYBOOK_MODULE_TEST__,T={id:1,username:`admin-ops`,role:`owner`,totp_enabled:!0,created_at:`2026-11-01T08:00:00Z`,updated_at:`2026-12-01T12:00:00Z`},E=r.meta({title:`Admins/AdminDetailDrawer`,component:v,args:{admin:T,isSelf:!0,onClose:S(),onResetPassword:S()}}),D=E.story({play:async()=>{let e=await C.findByRole(`dialog`);await w(()=>x(e).toBeVisible())}}),O=E.story({args:{admin:{...T,id:2,username:`operator-eu`,role:`operator`,totp_enabled:!1},isSelf:!1}}),k=E.story({globals:{locale:`ru`}}),A=[`OwnerSelf`,`OperatorNoTwoFa`,`RussianLocale`],D.input.parameters={...D.input.parameters,docs:{...D.input.parameters?.docs,source:{originalSource:`meta.story({
  play: async () => {
    const dialog = await screen.findByRole('dialog');
    await waitFor(() => expect(dialog).toBeVisible());
  },
})`,...D.input.parameters?.docs?.source}}},O.input.parameters={...O.input.parameters,docs:{...O.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    admin: {
      ...SAMPLE_ADMIN,
      id: 2,
      username: 'operator-eu',
      role: 'operator',
      totp_enabled: false,
    },
    isSelf: false,
  },
})`,...O.input.parameters?.docs?.source}}},k.input.parameters={...k.input.parameters,docs:{...k.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: { locale: 'ru' },
})`,...k.input.parameters?.docs?.source}}}})))()}j();export{O as OperatorNoTwoFa,D as OwnerSelf,k as RussianLocale,A as __namedExportsOrder};