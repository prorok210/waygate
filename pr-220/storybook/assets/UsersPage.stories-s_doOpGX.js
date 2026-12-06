import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{D as t,E as n}from"./emotion-EJbHKSKA.js";import{$ as r,K as i,Q as a,W as o,X as s,Y as c,Z as l,a as ee,i as u,n as te,t as d}from"./preview-BqEUsWUb.js";import{t as ne}from"./jsx-runtime-DclU3Yl9.js";import{n as f,t as p}from"./useQuery-L8Lwx9gM.js";import{At as m,D as re,Et as ie,Kn as ae,Mt as oe,Pt as h,Rn as g,Zn as _,c as v,dr as se,i as ce,k as y,l as le,nt as ue,pt as de,qn as fe,r as pe,t as me,tn as b,ur as x,vt as S}from"./i18n-CNbI36fO.js";import{i as he,r as C}from"./is-common-asset-request-Bln-NyXz.js";import{n as w,t as ge}from"./chains-BHtTmgj7.js";import{i as _e}from"./nodes.queries-CMpk11LU.js";import{t as ve}from"./nodes-DQqk7Hxh.js";import{n as ye,t as T}from"./subscriptions-DMc_c1Dx.js";import{r as E}from"./SubscriptionDeliveryHero-o6XTa9zt.js";import{t as D}from"./SubscriptionFormDrawer-bn4kcPFT.js";import{c as O,n as k,s as A,t as j}from"./users-CNkXS527.js";import{r as M}from"./UserOverviewCard-Cg_zXduZ.js";import{t as N}from"./UserExpandedSubscriptions-B4Ip4q9_.js";import{t as P}from"./UserIpActivityCell-Dgx7_S8s.js";function F({user:e,layout:t,onAddSubscription:n,onEdit:r,onDelete:i}){let{t:a}=_(),o=t===`mobile`;return(0,I.jsxs)(`div`,{className:o?`flex flex-wrap items-center gap-2 pt-1`:`flex flex-nowrap items-center justify-end gap-1.5`,onClick:e=>e.stopPropagation(),children:[(0,I.jsx)(h,{variant:`secondary`,size:`sm`,className:o?`min-h-11 flex-1`:`whitespace-nowrap`,leftIcon:(0,I.jsx)(b,{size:12}),onClick:()=>n(e.id),children:a(`users.addSubscriptionRow`)}),(0,I.jsx)(h,{variant:`secondary`,size:`sm`,className:o?`min-h-11`:`whitespace-nowrap`,onClick:()=>r(e),children:a(`common.edit`)}),(0,I.jsx)(h,{variant:`danger-outline`,size:`sm`,className:o?`min-h-11`:`whitespace-nowrap`,onClick:()=>i(e),children:a(`common.delete`)})]})}function be(){let{t:e}=_(),t=ce(),n=pe(),r=A(),i=r.userFormState.open||r.subFormState.open||r.activeSubId!==null,a=f({...w.list(),enabled:i,retry:!1}),o=f({..._e.list(),enabled:r.subFormState.open||r.activeSubId!==null,retry:!1}),s=[{key:`user`,header:e(`users.columns.user`),renderCell:e=>{let t=O(e.display_name,e.telegram_id);return(0,I.jsx)(`div`,{className:`min-w-0`,children:t?(0,I.jsx)(le,{title:e.username,subtitle:t,to:`/users/${e.id}`}):(0,I.jsx)(x,{to:`/users/$id`,params:{id:String(e.id)},translate:`no`,className:`type-table truncate text-fg hover:text-accent-signal hover:underline`,children:e.username})})}},{key:`status`,header:e(`users.columns.status`),renderCell:e=>(0,I.jsx)(y,{variant:e.status,label:t(e.status)})},{key:`subs`,header:e(`users.columns.subs`),renderCell:t=>(0,I.jsx)(`span`,{className:`type-mono-sm whitespace-nowrap text-fg`,children:e(`users.activeSubsRatio`,{active:t.active_subscriptions_count,total:t.subscriptions_count})})},{key:`traffic`,header:e(`users.columns.totalTraffic`),renderCell:e=>(0,I.jsx)(`div`,{className:`min-w-[160px]`,children:(0,I.jsx)(E,{usedBytes:e.total_traffic_used_bytes,limitBytes:e.total_traffic_limit_bytes})})},{key:`ip_activity`,header:e(`users.columns.ipActivity`),renderCell:e=>(0,I.jsx)(P,{entries:M(e,r.subsByUserId.get(e.id))})},{key:`actions`,header:e(`users.columns.actions`),align:`right`,renderCell:e=>(0,I.jsx)(F,{user:e,layout:`desktop`,onAddSubscription:r.openCreateSubscription,onEdit:r.openEditUser,onDelete:r.requestDeleteUser})}],c=[{value:``,label:e(`common.all`),count:r.allUsers.length},{value:`active`,label:e(`common.active`),count:r.activeCount},{value:`disabled`,label:e(`common.disabled`),count:r.disabledCount}],l=(0,I.jsxs)(`div`,{className:`flex w-full flex-wrap items-center justify-between gap-2.5`,children:[(0,I.jsx)(de,{"aria-label":e(`users.searchLabel`),name:`user-search`,spellCheck:!1,value:r.searchQueryParam,placeholder:e(`users.searchPlaceholder`),className:`h-9 w-full text-[0.8125rem] md:h-9 md:text-[0.8125rem] sm:w-80`,onChange:e=>r.setSearch(e.target.value)}),(0,I.jsx)(`div`,{className:`flex flex-wrap items-center gap-2`,children:(0,I.jsx)(`div`,{role:`group`,"aria-label":e(`users.statusFilterLabel`),className:`flex flex-wrap items-center gap-1.5`,children:c.map(e=>{let t=r.statusFilter===e.value;return(0,I.jsx)(`button`,{type:`button`,"aria-pressed":t,onClick:()=>r.setStatusFilter(e.value),className:ae(`waygate-touch-target waygate-pill inline-flex h-8 items-center justify-center rounded-full border px-3 text-[0.75rem] leading-none font-medium whitespace-nowrap transition-[background-color,border-color,color] duration-150 ease-out`,t?`waygate-pill-active border-accent-signal/40 text-fg`:`border-line-hairline bg-input text-fg-secondary hover:text-fg`),children:(0,I.jsx)(ue,{children:`${e.label} (${e.count})`})},e.value||`all`)})})})]});return(0,I.jsxs)(`div`,{className:`flex flex-col gap-5`,children:[(0,I.jsx)(re,{title:e(`users.title`),freshness:e(`users.freshness`,{total:r.allUsers.length,active:r.activeCount}),actions:(0,I.jsx)(h,{variant:`primary`,size:`md`,leftIcon:(0,I.jsx)(b,{size:16}),onClick:r.openCreateUser,children:e(`users.newUser`)})}),(0,I.jsx)(ie,{variant:`pill-list`,rows:r.filteredUsers,columns:s,getRowKey:e=>e.id,labels:n,loading:r.isLoading,error:r.errorMessage,onRetry:r.retryList,isFiltered:r.isFiltered,toolbar:l,expandable:{expandedKeys:r.expandedUserIds,onToggle:r.toggleExpandedUser,renderExpanded:e=>(0,I.jsx)(N,{user:e,subscriptions:r.subsByUserId.get(e.id)??[],loading:r.subsLoading,error:r.subsError,onRetry:r.retrySubs,onAddSubscription:e=>r.openCreateSubscription(e.id),onOpenDelivery:e=>r.openDelivery(e.id),onEditSubscription:r.openEditSubscription})},onRowClick:e=>r.toggleExpandedUser(e.id),renderMobileCard:n=>{let i=O(n.display_name,n.telegram_id),a=M(n,r.subsByUserId.get(n.id));return(0,I.jsxs)(`div`,{className:`flex flex-col gap-2.5`,children:[(0,I.jsxs)(`div`,{className:`flex items-start justify-between gap-2`,children:[(0,I.jsxs)(`div`,{className:`flex min-w-0 flex-col gap-0.5`,children:[(0,I.jsx)(x,{to:`/users/$id`,params:{id:String(n.id)},translate:`no`,onClick:e=>e.stopPropagation(),className:`type-table truncate text-fg hover:text-accent-signal hover:underline`,children:n.username}),i?(0,I.jsx)(`span`,{translate:`no`,className:`type-mono-sm truncate text-fg-secondary`,children:i}):null]}),(0,I.jsx)(y,{variant:n.status,label:t(n.status),size:`sm`})]}),(0,I.jsxs)(`div`,{className:`flex flex-wrap items-center justify-between gap-2`,children:[(0,I.jsx)(P,{entries:a}),(0,I.jsx)(`span`,{className:`type-mono-sm text-fg-secondary`,children:e(`users.activeSubsRatio`,{active:n.active_subscriptions_count,total:n.subscriptions_count})})]}),(0,I.jsx)(E,{usedBytes:n.total_traffic_used_bytes,limitBytes:n.total_traffic_limit_bytes}),(0,I.jsx)(F,{user:n,layout:`mobile`,onAddSubscription:r.openCreateSubscription,onEdit:r.openEditUser,onDelete:r.requestDeleteUser})]})},emptyState:(0,I.jsx)(S,{icon:(0,I.jsx)(g,{size:20}),headingLevel:`h2`,title:e(`users.emptyTitle`),description:e(`users.emptyDescription`),primaryAction:{label:e(`users.newUser`),leftIcon:(0,I.jsx)(b,{size:16}),onClick:r.openCreateUser}}),filteredEmptyState:(0,I.jsx)(S,{icon:(0,I.jsx)(g,{size:20}),headingLevel:`h2`,title:e(`users.filteredEmptyTitle`),description:e(`users.filteredEmptyDescription`),primaryAction:{label:e(`users.resetFilters`),onClick:r.resetFilters}})}),(0,I.jsx)(k,{open:r.userFormState.open,onOpenChange:r.setUserFormOpen,mode:r.userFormState.mode,user:r.userFormState.user,chains:a.data?.items}),(0,I.jsx)(D,{open:r.subFormState.open,onOpenChange:r.setSubFormOpen,mode:r.subFormState.mode,subscription:r.subFormState.subscription,defaultUserId:r.subFormState.defaultUserId,users:r.allUsers,chains:a.data?.items,nodes:o.data?.items,chainsLoading:a.isLoading}),(0,I.jsx)(ye,{open:r.activeSubId!==null,onOpenChange:e=>{e||r.closeDelivery()},subscriptionId:r.activeSubId,initialSubscription:r.activeSub,chains:a.data?.items,nodes:o.data?.items,onEditSubscription:r.openEditSubscription}),(0,I.jsx)(oe,{open:r.deleteTarget!==null,onOpenChange:e=>{e||r.closeDeleteDialog()},variant:`destructive`,title:r.deleteTarget?e(`users.detail.deleteDialogTitle`,{username:r.deleteTarget.username}):e(`users.deleteDialogTitleFallback`),description:r.deleteTarget?e(`users.detail.deleteDialogDesc`,{username:r.deleteTarget.username,count:r.deleteTarget.subscriptions_count}):``,confirmLabel:e(`users.detail.deleteUser`),cancelLabel:e(`common.cancel`),closeLabel:e(`common.dialog.closeAria`),loading:r.deletingUser,onConfirm:r.confirmDeleteUser,children:r.deleteError?(0,I.jsx)(m,{severity:`error`,message:r.deleteError}):null})]})}var I;function L(){return(L=e((()=>{p(),se(),fe(),v(),me(),ge(),ve(),T(),j(),I=ne()})))()}var R,z,B,V,H,U,W,G,K,q,J,Y,X,Z,Q;function $(){return($=e((()=>{n(),he(),r(),d(),l(),i(),ee(),L(),t(),{expect:R,screen:z,within:B}=__STORYBOOK_MODULE_TEST__,V=[{...s[0],id:11,username:`alexandra.bartholomew-kowalski-eu-ops`,display_name:`Alexandra Bartholomew-Kowalski (Platform SRE Lead)`,telegram_id:`@alexandra_platform_sre_team_eu`,subscriptions_count:2,active_subscriptions_count:2,connected_ip:`2001:db8:85a3:0:0:8a2e:370:7334, 198.51.100.11, 198.51.100.12`},...s],H=[{...c[0],id:201,user_id:11,username:`alexandra.bartholomew-kowalski-eu-ops`,name:`engineering-corporate-workstation-eu-central-primary`,connected_ip:`2001:db8:85a3:0:0:8a2e:370:7334, 198.51.100.11, 198.51.100.12, 203.0.113.44`},{...c[1],id:202,user_id:11,username:`alexandra.bartholomew-kowalski-eu-ops`,name:`backup-travel-relay-gateway-profile`,connected_ip:`192.0.2.88, 203.0.113.99`,updated_at:o},...c],U=te.meta({title:`Pages/UsersPage`,component:be,parameters:{layout:`padded`},beforeEach({msw:e}){e.use(...u)}}),W=U.story({play:async({canvas:e,userEvent:t})=>{let n=await e.findByRole(`table`),r=B(n).getByRole(`link`,{name:`alice`}).closest(`tr`);await t.click(B(r).getByText(`1 / 1 active`));let i=await B(n).findByTestId(`user-expanded-subscriptions`);await R(i).toBeVisible(),await R(B(i).getByText(`macbook-pro`)).toBeVisible(),await t.click(B(r).getByTestId(`user-ip-activity-trigger`)),await R(await z.findByTestId(`user-ip-activity-popover`)).toBeVisible()}}),G=U.story({beforeEach({msw:e}){e.use(a.get(`/api/v1/users`,()=>new Promise(()=>{})),a.get(`/api/v1/subscriptions`,()=>new Promise(()=>{})),...u)},play:async({canvas:e})=>{await R(e.queryByRole(`table`)).not.toBeInTheDocument()}}),K=U.story({beforeEach({msw:e}){e.use(a.get(`/api/v1/users`,()=>C.json({items:[]})),a.get(`/api/v1/subscriptions`,()=>C.json({items:[]})),...u)}}),q=U.story({beforeEach({msw:e}){e.use(a.get(`/api/v1/users`,()=>C.json({code:`unavailable`,error:`Unable to load users.`},{status:500})),...u)}}),J=U.story({beforeEach({msw:e}){e.use(a.delete(`/api/v1/users/:id`,()=>C.json({code:`internal_error`,error:`Delete failed on control plane.`},{status:500})),...u)},play:async({canvas:e,userEvent:t})=>{let n=await e.findByRole(`table`),r=B(n).getByRole(`link`,{name:`alice`}).closest(`tr`);await t.click(B(r).getByRole(`button`,{name:`Delete`}));let i=await z.findByRole(`alertdialog`);await t.click(B(i).getByRole(`button`,{name:`Delete User`})),await R(await B(i).findByRole(`alert`)).toHaveTextContent(`Delete failed on control plane.`)}}),Y=U.story({beforeEach({msw:e}){e.use(a.get(`/api/v1/users`,()=>C.json({items:V})),a.get(`/api/v1/subscriptions`,()=>C.json({items:H})),...u)},play:async({canvas:e,userEvent:t})=>{let n=await e.findByRole(`table`),r=B(n).getByRole(`link`,{name:`alexandra.bartholomew-kowalski-eu-ops`}).closest(`tr`);await t.click(B(r).getByTestId(`user-ip-activity-trigger`)),await R(await z.findByTestId(`user-ip-activity-popover`)).toBeVisible()}}),X=U.story({globals:{viewport:{value:`mobile2`,isRotated:!1}},play:async({canvas:e,userEvent:t})=>{let n=await e.findByTestId(`datatable-mobile-cards`);await R(n).toBeVisible();let r=B(n).getByRole(`link`,{name:`alice`}).closest(`[tabindex]`);await t.click(B(r).getByRole(`button`,{name:`Show Details`})),await R(await B(n).findByTestId(`user-expanded-subscriptions`)).toBeVisible()}}),Z=U.story({globals:{locale:`ru`}}),Q=[`Default`,`Loading`,`EmptyUsers`,`LoadError`,`DeleteUserError`,`LongStringsAndManyIps`,`MobileViewport`,`RussianLocale`],W.input.parameters={...W.input.parameters,docs:{...W.input.parameters?.docs,source:{originalSource:`meta.story({
  play: async ({ canvas, userEvent }) => {
    const table = await canvas.findByRole('table');
    const aliceRow = within(table).getByRole('link', { name: 'alice' }).closest('tr')!;
    await userEvent.click(within(aliceRow).getByText('1 / 1 active'));

    const expanded = await within(table).findByTestId('user-expanded-subscriptions');
    await expect(expanded).toBeVisible();
    await expect(within(expanded).getByText('macbook-pro')).toBeVisible();

    await userEvent.click(within(aliceRow).getByTestId('user-ip-activity-trigger'));
    await expect(await screen.findByTestId('user-ip-activity-popover')).toBeVisible();
  },
})`,...W.input.parameters?.docs?.source}}},G.input.parameters={...G.input.parameters,docs:{...G.input.parameters?.docs,source:{originalSource:`meta.story({
  beforeEach({ msw }) {
    msw.use(
      http.get('/api/v1/users', () => new Promise(() => {})),
      http.get('/api/v1/subscriptions', () => new Promise(() => {})),
      ...handlers,
    );
  },
  play: async ({ canvas }) => {
    await expect(canvas.queryByRole('table')).not.toBeInTheDocument();
  },
})`,...G.input.parameters?.docs?.source}}},K.input.parameters={...K.input.parameters,docs:{...K.input.parameters?.docs,source:{originalSource:`meta.story({
  beforeEach({ msw }) {
    msw.use(
      http.get('/api/v1/users', () => HttpResponse.json({ items: [] })),
      http.get('/api/v1/subscriptions', () => HttpResponse.json({ items: [] })),
      ...handlers,
    );
  },
})`,...K.input.parameters?.docs?.source}}},q.input.parameters={...q.input.parameters,docs:{...q.input.parameters?.docs,source:{originalSource:`meta.story({
  beforeEach({ msw }) {
    msw.use(
      http.get('/api/v1/users', () =>
        HttpResponse.json({ code: 'unavailable', error: 'Unable to load users.' }, { status: 500 }),
      ),
      ...handlers,
    );
  },
})`,...q.input.parameters?.docs?.source}}},J.input.parameters={...J.input.parameters,docs:{...J.input.parameters?.docs,source:{originalSource:`meta.story({
  beforeEach({ msw }) {
    msw.use(
      http.delete('/api/v1/users/:id', () =>
        HttpResponse.json(
          { code: 'internal_error', error: 'Delete failed on control plane.' },
          { status: 500 },
        ),
      ),
      ...handlers,
    );
  },
  play: async ({ canvas, userEvent }) => {
    const table = await canvas.findByRole('table');
    const aliceRow = within(table).getByRole('link', { name: 'alice' }).closest('tr')!;
    await userEvent.click(within(aliceRow).getByRole('button', { name: 'Delete' }));
    const dialog = await screen.findByRole('alertdialog');
    await userEvent.click(within(dialog).getByRole('button', { name: 'Delete User' }));
    await expect(await within(dialog).findByRole('alert')).toHaveTextContent(
      'Delete failed on control plane.',
    );
  },
})`,...J.input.parameters?.docs?.source}}},Y.input.parameters={...Y.input.parameters,docs:{...Y.input.parameters?.docs,source:{originalSource:`meta.story({
  beforeEach({ msw }) {
    msw.use(
      http.get('/api/v1/users', () => HttpResponse.json({ items: LONG_USERS })),
      http.get('/api/v1/subscriptions', () => HttpResponse.json({ items: LONG_SUBS })),
      ...handlers,
    );
  },
  play: async ({ canvas, userEvent }) => {
    const table = await canvas.findByRole('table');
    const longRow = within(table)
      .getByRole('link', { name: 'alexandra.bartholomew-kowalski-eu-ops' })
      .closest('tr')!;
    await userEvent.click(within(longRow).getByTestId('user-ip-activity-trigger'));
    await expect(await screen.findByTestId('user-ip-activity-popover')).toBeVisible();
  },
})`,...Y.input.parameters?.docs?.source}}},X.input.parameters={...X.input.parameters,docs:{...X.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: {
    viewport: { value: 'mobile2', isRotated: false },
  },
  play: async ({ canvas, userEvent }) => {
    const mobileCards = await canvas.findByTestId('datatable-mobile-cards');
    await expect(mobileCards).toBeVisible();
    const aliceCard = within(mobileCards).getByRole('link', { name: 'alice' }).closest('[tabindex]')!;
    await userEvent.click(within(aliceCard as HTMLElement).getByRole('button', { name: 'Show Details' }));
    await expect(await within(mobileCards).findByTestId('user-expanded-subscriptions')).toBeVisible();
  },
})`,...X.input.parameters?.docs?.source}}},Z.input.parameters={...Z.input.parameters,docs:{...Z.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: {
    locale: 'ru',
  },
})`,...Z.input.parameters?.docs?.source}}}})))()}$();export{W as Default,J as DeleteUserError,K as EmptyUsers,q as LoadError,G as Loading,Y as LongStringsAndManyIps,X as MobileViewport,Z as RussianLocale,Q as __namedExportsOrder};