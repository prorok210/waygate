import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{$r as t,Dr as n,Ht as r,In as i,Lt as a,Mo as o,N as s,P as c,R as l,Tr as u,a as d,aa as f,ai as p,cn as m,di as h,fi as g,i as _,ii as v,it as y,j as ee,jo as te,li as b,n as ne,nn as re,nt as ie,oa as ae,oi as oe,on as se,po as ce,r as le,ti as x,ui as S,un as C,vr as w,wr as ue,z as de}from"./iframe-BSG-BJGU.js";import{n as T,t as E}from"./useQuery-B4idTjUA.js";import{i as fe}from"./nodes.queries-BoUfFP08.js";import{t as pe}from"./nodes-DFUAxyHr.js";import{c as D,h as me,m as he,n as ge,s as _e,t as ve}from"./users-Cs9SICbM.js";import{r as O}from"./SubscriptionDeliveryHero-Dl611CXY.js";import{i as k,n as A,t as j}from"./subscriptions-C71qQPNJ.js";import{r as M}from"./UserOverviewCard-C_7CSWdl.js";import{t as N}from"./UserExpandedSubscriptions-Hik6CEUt.js";import{t as P}from"./UserIpActivityCell-BxwO7Iuf.js";function F({user:e,layout:t,onAddSubscription:r,onEdit:a,onDelete:o}){let{t:s}=n(),c=t===`mobile`;return(0,I.jsxs)(`div`,{className:c?`flex flex-wrap items-center gap-2 pt-1`:`flex flex-nowrap items-center justify-end gap-1.5`,onClick:e=>e.stopPropagation(),children:[(0,I.jsx)(C,{variant:`secondary`,size:`sm`,className:c?`min-h-11 flex-1`:`whitespace-nowrap`,leftIcon:(0,I.jsx)(i,{size:12}),onClick:()=>r(e.id),children:s(`users.addSubscriptionRow`)}),(0,I.jsx)(C,{variant:`secondary`,size:`sm`,className:c?`min-h-11`:`whitespace-nowrap`,onClick:()=>a(e),children:s(`common.edit`)}),(0,I.jsx)(C,{variant:`danger-outline`,size:`sm`,className:c?`min-h-11`:`whitespace-nowrap`,onClick:()=>o(e),children:s(`common.delete`)})]})}function ye(){let{t:e}=n(),t=c(),o=s(),l=_e(),u=l.userFormState.open||l.subFormState.open||l.activeSubId!==null,d=T({...me.list(),enabled:u,retry:!1}),p=T({...fe.list(),enabled:l.activeSubId!==null,retry:!1}),h=[{key:`user`,header:e(`users.columns.user`),renderCell:e=>{let t=D(e.display_name,e.telegram_id);return(0,I.jsx)(`div`,{className:`min-w-0`,children:t?(0,I.jsx)(de,{title:e.username,subtitle:t,to:`/users/${e.id}`}):(0,I.jsx)(f,{to:`/users/$id`,params:{id:String(e.id)},translate:`no`,className:`type-table truncate text-fg hover:text-accent-signal hover:underline`,children:e.username})})}},{key:`status`,header:e(`users.columns.status`),renderCell:e=>(0,I.jsx)(y,{variant:e.status,label:t(e.status)})},{key:`subs`,header:e(`users.columns.subs`),renderCell:t=>(0,I.jsx)(`span`,{className:`type-mono-sm whitespace-nowrap text-fg`,children:e(`users.activeSubsRatio`,{active:t.active_subscriptions_count,total:t.subscriptions_count})})},{key:`traffic`,header:e(`users.columns.totalTraffic`),renderCell:e=>(0,I.jsx)(`div`,{className:`min-w-[160px]`,children:(0,I.jsx)(O,{usedBytes:e.total_traffic_used_bytes,limitBytes:e.total_traffic_limit_bytes})})},{key:`ip_activity`,header:e(`users.columns.ipActivity`),renderCell:e=>(0,I.jsx)(P,{entries:M(e,l.subsByUserId.get(e.id))})},{key:`actions`,header:e(`users.columns.actions`),align:`right`,renderCell:e=>(0,I.jsx)(F,{user:e,layout:`desktop`,onAddSubscription:l.openCreateSubscription,onEdit:l.openEditUser,onDelete:l.requestDeleteUser})}],g=[{value:``,label:e(`common.all`),count:l.allUsers.length},{value:`active`,label:e(`common.active`),count:l.activeCount},{value:`disabled`,label:e(`common.disabled`),count:l.disabledCount}],_=(0,I.jsxs)(`div`,{className:`flex w-full flex-wrap items-center justify-between gap-2.5`,children:[(0,I.jsx)(a,{"aria-label":e(`users.searchLabel`),name:`user-search`,spellCheck:!1,value:l.searchQueryParam,placeholder:e(`users.searchPlaceholder`),className:`h-9 w-full text-[0.8125rem] md:h-9 md:text-[0.8125rem] sm:w-80`,onChange:e=>l.setSearch(e.target.value)}),(0,I.jsx)(`div`,{className:`flex flex-wrap items-center gap-2`,children:(0,I.jsx)(`div`,{role:`group`,"aria-label":e(`users.statusFilterLabel`),className:`flex flex-wrap items-center gap-1.5`,children:g.map(e=>{let t=l.statusFilter===e.value;return(0,I.jsxs)(`button`,{type:`button`,"aria-pressed":t,onClick:()=>l.setStatusFilter(e.value),className:ue(`waygate-touch-target inline-flex h-8 items-center rounded-full border px-3 text-[0.75rem] font-medium whitespace-nowrap transition-[background-color,border-color,color] duration-150 ease-out`,t?`waygate-pill-active border-accent-signal/40 text-fg`:`border-line-hairline bg-input text-fg-secondary hover:text-fg`),children:[e.label,` (`,e.count,`)`]},e.value||`all`)})})})]});return(0,I.jsxs)(`div`,{className:`flex flex-col gap-5`,children:[(0,I.jsx)(ie,{title:e(`users.title`),freshness:e(`users.freshness`,{total:l.allUsers.length,active:l.activeCount}),actions:(0,I.jsx)(C,{variant:`primary`,size:`md`,leftIcon:(0,I.jsx)(i,{size:16}),onClick:l.openCreateUser,children:e(`users.newUser`)})}),(0,I.jsx)(re,{variant:`pill-list`,rows:l.filteredUsers,columns:h,getRowKey:e=>e.id,labels:o,loading:l.isLoading,error:l.errorMessage,onRetry:l.retryList,isFiltered:l.isFiltered,toolbar:_,expandable:{expandedKeys:l.expandedUserIds,onToggle:l.toggleExpandedUser,renderExpanded:e=>(0,I.jsx)(N,{user:e,subscriptions:l.subsByUserId.get(e.id)??[],loading:l.subsLoading,error:l.subsError,onRetry:l.retrySubs,onAddSubscription:e=>l.openCreateSubscription(e.id),onOpenDelivery:e=>l.openDelivery(e.id),onEditSubscription:l.openEditSubscription})},onRowClick:e=>l.toggleExpandedUser(e.id),renderMobileCard:n=>{let r=D(n.display_name,n.telegram_id),i=M(n,l.subsByUserId.get(n.id));return(0,I.jsxs)(`div`,{className:`flex flex-col gap-2.5`,children:[(0,I.jsxs)(`div`,{className:`flex items-start justify-between gap-2`,children:[(0,I.jsxs)(`div`,{className:`flex min-w-0 flex-col gap-0.5`,children:[(0,I.jsx)(f,{to:`/users/$id`,params:{id:String(n.id)},translate:`no`,onClick:e=>e.stopPropagation(),className:`type-table truncate text-fg hover:text-accent-signal hover:underline`,children:n.username}),r?(0,I.jsx)(`span`,{translate:`no`,className:`type-mono-sm truncate text-fg-secondary`,children:r}):null]}),(0,I.jsx)(y,{variant:n.status,label:t(n.status),size:`sm`})]}),(0,I.jsxs)(`div`,{className:`flex flex-wrap items-center justify-between gap-2`,children:[(0,I.jsx)(P,{entries:i}),(0,I.jsx)(`span`,{className:`type-mono-sm text-fg-secondary`,children:e(`users.activeSubsRatio`,{active:n.active_subscriptions_count,total:n.subscriptions_count})})]}),(0,I.jsx)(O,{usedBytes:n.total_traffic_used_bytes,limitBytes:n.total_traffic_limit_bytes}),(0,I.jsx)(F,{user:n,layout:`mobile`,onAddSubscription:l.openCreateSubscription,onEdit:l.openEditUser,onDelete:l.requestDeleteUser})]})},emptyState:(0,I.jsx)(r,{icon:(0,I.jsx)(w,{size:20}),headingLevel:`h2`,title:e(`users.emptyTitle`),description:e(`users.emptyDescription`),primaryAction:{label:e(`users.newUser`),leftIcon:(0,I.jsx)(i,{size:16}),onClick:l.openCreateUser}}),filteredEmptyState:(0,I.jsx)(r,{icon:(0,I.jsx)(w,{size:20}),headingLevel:`h2`,title:e(`users.filteredEmptyTitle`),description:e(`users.filteredEmptyDescription`),primaryAction:{label:e(`users.resetFilters`),onClick:l.resetFilters}})}),(0,I.jsx)(ge,{open:l.userFormState.open,onOpenChange:l.setUserFormOpen,mode:l.userFormState.mode,user:l.userFormState.user,chains:d.data?.items}),(0,I.jsx)(A,{open:l.subFormState.open,onOpenChange:l.setSubFormOpen,mode:l.subFormState.mode,subscription:l.subFormState.subscription,defaultUserId:l.subFormState.defaultUserId,users:l.allUsers,chains:d.data?.items,chainsLoading:d.isLoading}),(0,I.jsx)(k,{open:l.activeSubId!==null,onOpenChange:e=>{e||l.closeDelivery()},subscriptionId:l.activeSubId,initialSubscription:l.activeSub,chains:d.data?.items,nodes:p.data?.items,onEditSubscription:l.openEditSubscription}),(0,I.jsx)(m,{open:l.deleteTarget!==null,onOpenChange:e=>{e||l.closeDeleteDialog()},variant:`destructive`,title:l.deleteTarget?e(`users.detail.deleteDialogTitle`,{username:l.deleteTarget.username}):e(`users.deleteDialogTitleFallback`),description:l.deleteTarget?e(`users.detail.deleteDialogDesc`,{username:l.deleteTarget.username,count:l.deleteTarget.subscriptions_count}):``,confirmLabel:e(`users.detail.deleteUser`),cancelLabel:e(`common.cancel`),closeLabel:e(`common.dialog.closeAria`),loading:l.deletingUser,onConfirm:l.confirmDeleteUser,children:l.deleteError?(0,I.jsx)(se,{severity:`error`,message:l.deleteError}):null})]})}var I;function L(){return(L=e((()=>{E(),ae(),u(),l(),ee(),he(),pe(),j(),ve(),I=ce()})))()}var R,z,B,V,H,U,W,G,K,q,J,Y,X,Z,Q;function $(){return($=e((()=>{te(),S(),g(),ne(),oe(),x(),d(),L(),o(),{expect:R,screen:z,within:B}=__STORYBOOK_MODULE_TEST__,V=[{...p[0],id:11,username:`alexandra.bartholomew-kowalski-eu-ops`,display_name:`Alexandra Bartholomew-Kowalski (Platform SRE Lead)`,telegram_id:`@alexandra_platform_sre_team_eu`,subscriptions_count:2,active_subscriptions_count:2,connected_ip:`2001:db8:85a3:0:0:8a2e:370:7334, 198.51.100.11, 198.51.100.12`},...p],H=[{...v[0],id:201,user_id:11,username:`alexandra.bartholomew-kowalski-eu-ops`,name:`engineering-corporate-workstation-eu-central-primary`,connected_ip:`2001:db8:85a3:0:0:8a2e:370:7334, 198.51.100.11, 198.51.100.12, 203.0.113.44`},{...v[1],id:202,user_id:11,username:`alexandra.bartholomew-kowalski-eu-ops`,name:`backup-travel-relay-gateway-profile`,connected_ip:`192.0.2.88, 203.0.113.99`,updated_at:t},...v],U=le.meta({title:`Pages/UsersPage`,component:ye,parameters:{layout:`padded`},beforeEach({msw:e}){e.use(..._)}}),W=U.story({play:async({canvas:e,userEvent:t})=>{let n=await e.findByRole(`table`),r=B(n).getByRole(`link`,{name:`alice`}).closest(`tr`);await t.click(B(r).getByText(`1 / 1 active`));let i=await B(n).findByTestId(`user-expanded-subscriptions`);await R(i).toBeVisible(),await R(B(i).getByText(`macbook-pro`)).toBeVisible(),await t.click(B(r).getByTestId(`user-ip-activity-trigger`)),await R(await z.findByTestId(`user-ip-activity-popover`)).toBeVisible()}}),G=U.story({beforeEach({msw:e}){e.use(h.get(`/api/v1/users`,()=>new Promise(()=>{})),h.get(`/api/v1/subscriptions`,()=>new Promise(()=>{})),..._)},play:async({canvas:e})=>{await R(e.queryByRole(`table`)).not.toBeInTheDocument()}}),K=U.story({beforeEach({msw:e}){e.use(h.get(`/api/v1/users`,()=>b.json({items:[]})),h.get(`/api/v1/subscriptions`,()=>b.json({items:[]})),..._)}}),q=U.story({beforeEach({msw:e}){e.use(h.get(`/api/v1/users`,()=>b.json({code:`unavailable`,error:`Unable to load users.`},{status:500})),..._)}}),J=U.story({beforeEach({msw:e}){e.use(h.delete(`/api/v1/users/:id`,()=>b.json({code:`internal_error`,error:`Delete failed on control plane.`},{status:500})),..._)},play:async({canvas:e,userEvent:t})=>{let n=await e.findByRole(`table`),r=B(n).getByRole(`link`,{name:`alice`}).closest(`tr`);await t.click(B(r).getByRole(`button`,{name:`Delete`}));let i=await z.findByRole(`alertdialog`);await t.click(B(i).getByRole(`button`,{name:`Delete User`})),await R(await B(i).findByRole(`alert`)).toHaveTextContent(`Delete failed on control plane.`)}}),Y=U.story({beforeEach({msw:e}){e.use(h.get(`/api/v1/users`,()=>b.json({items:V})),h.get(`/api/v1/subscriptions`,()=>b.json({items:H})),..._)},play:async({canvas:e,userEvent:t})=>{let n=await e.findByRole(`table`),r=B(n).getByRole(`link`,{name:`alexandra.bartholomew-kowalski-eu-ops`}).closest(`tr`);await t.click(B(r).getByTestId(`user-ip-activity-trigger`)),await R(await z.findByTestId(`user-ip-activity-popover`)).toBeVisible()}}),X=U.story({globals:{viewport:{value:`mobile2`,isRotated:!1}},play:async({canvas:e,userEvent:t})=>{let n=await e.findByTestId(`datatable-mobile-cards`);await R(n).toBeVisible();let r=B(n).getByRole(`link`,{name:`alice`}).closest(`[tabindex]`);await t.click(B(r).getByRole(`button`,{name:`Show Details`})),await R(await B(n).findByTestId(`user-expanded-subscriptions`)).toBeVisible()}}),Z=U.story({globals:{locale:`ru`}}),Q=[`Default`,`Loading`,`EmptyUsers`,`LoadError`,`DeleteUserError`,`LongStringsAndManyIps`,`MobileViewport`,`RussianLocale`],W.input.parameters={...W.input.parameters,docs:{...W.input.parameters?.docs,source:{originalSource:`meta.story({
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