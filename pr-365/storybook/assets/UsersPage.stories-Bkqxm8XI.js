import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-Bs-QwDvG.js";import{t as a}from"./jsx-runtime-DclU3Yl9.js";import{n as o,t as s}from"./useQuery-BoLNpC8J.js";import{Qt as c,_ as ee,bt as te,cn as l,dt as u,et as d,ln as f,n as ne,t as p,xt as re,y as m,yt as h}from"./ui-DpA5eYhg.js";import{Ii as ie,U as ae,i as oe,m as se,r as ce,rs as g,s as _,t as v}from"./i18n-1fvljA9Z.js";import{a as le,t as y}from"./auth-B8yXfz6-.js";import{n as b,t as x}from"./http-response-BkOidJ8Q.js";import{n as ue,t as S}from"./http-T9733LiY.js";import{r as C,t as w}from"./handlers-Biuf0A7K.js";import{c as de,o as fe}from"./fixtures-BzAWiTYN.js";import{a as pe,i as T,r as E}from"./fixturesEntities-BWABlNUK.js";import{c as me}from"./dnsSyncMessages-BOscu9Ag.js";import{t as he}from"./nodes-B2tjPhgl.js";import{n as ge,t as _e}from"./chains-Dj2nOksU.js";import{t as ve}from"./subscriptions-DFgzKTcG.js";import{r as D}from"./SubscriptionDeliveryHero-BH_rNAwv.js";import{t as ye}from"./SubscriptionFormDrawer-D3apGOnF.js";import{t as O}from"./SubscriptionDeliveryDrawer-u-pInaXv.js";import{i as k,l as A,n as j,t as M,u as N}from"./users-MJZJ5MpX.js";import{r as P}from"./UserOverviewCard-DeaR1wyC.js";import{t as be}from"./UserExpandedSubscriptions-BX0pr1Yy.js";import{t as F}from"./UserIpActivityCell-DLNWYI7b.js";import{t as xe}from"./UsersToolbar-DMxt5sfw.js";function Se(){let{t:e}=se(),t=te(`(max-width: 767px)`),{canMutate:n}=le(),r=_(),i=oe(),a=ce(),s=A(),f=s.userFormState.open||s.subFormState.open||s.activeSubId!==null,p=o({...ge.list(),enabled:f,retry:!1}),h=o({...me.list(),enabled:s.subFormState.open||s.activeSubId!==null,retry:!1}),v=[{key:`user`,header:e(`users.columns.user`),renderCell:e=>{let t=N(e.display_name,e.telegram_id);return(0,I.jsx)(`div`,{className:`min-w-0`,children:t?(0,I.jsx)(ne,{title:e.username,subtitle:t,subtitleMono:!1,to:`/users/${e.id}`}):(0,I.jsx)(l,{to:`/users/$id`,params:{id:String(e.id)},translate:`no`,className:`type-table truncate font-medium text-fg hover:text-accent-signal hover:underline`,children:e.username})})}},{key:`status`,header:e(`users.columns.status`),renderCell:e=>(0,I.jsx)(m,{variant:e.status,label:i(e.status)})},{key:`subs`,header:e(`users.columns.subs`),renderCell:t=>(0,I.jsx)(`span`,{className:`type-mono-sm whitespace-nowrap text-fg`,children:r(t.active_subscriptions_count,{one:e(`users.activeSubsRatioOne`),few:e(`users.activeSubsRatioFew`),many:e(`users.activeSubsRatio`),other:e(`users.activeSubsRatio`)},{active:t.active_subscriptions_count,total:t.subscriptions_count})})},{key:`traffic`,header:e(`users.columns.totalTraffic`),renderCell:e=>(0,I.jsx)(`div`,{className:`min-w-[160px]`,children:(0,I.jsx)(D,{usedBytes:e.total_traffic_used_bytes,limitBytes:e.total_traffic_limit_bytes})})},{key:`ip_activity`,header:e(`users.columns.ipActivity`),renderCell:e=>(0,I.jsx)(F,{entries:P(e,s.subsByUserId.get(e.id))})},...n?[{key:`actions`,header:e(`users.columns.actions`),align:`right`,renderCell:e=>(0,I.jsx)(j,{user:e,layout:`desktop`,onAddSubscription:s.openCreateSubscription,onEdit:s.openEditUser,onDelete:s.requestDeleteUser})}]:[]],y=(0,I.jsx)(xe,{searchText:s.searchText,statusFilter:s.statusFilter,pageSize:s.pageSize,onSearchChange:s.setSearch,onStatusFilterChange:s.setStatusFilter,onPageSizeChange:s.setPageSize});return(0,I.jsxs)(`div`,{className:`flex flex-col gap-5`,children:[(0,I.jsx)(ee,{title:e(`users.title`),freshness:e(t?`users.freshnessMobile`:`users.freshness`,{total:s.totalUsers}),actions:n?(0,I.jsx)(ie,{variant:`primary`,size:`md`,leftIcon:(0,I.jsx)(g,{size:16}),onClick:s.openCreateUser,children:e(`users.newUser`)}):void 0}),(0,I.jsx)(u,{variant:`dense`,rows:s.users,columns:v,getRowKey:e=>e.id,labels:a,loading:s.isLoading,error:s.errorMessage,onRetry:s.retryList,isFiltered:s.isFiltered,toolbar:y,pagination:{mode:`client`,page:s.page,pageSize:s.pageSize,totalItems:s.totalUsers,onPageChange:s.setPage},expandable:{expandedKeys:s.expandedUserIds,onToggle:s.toggleExpandedUser,renderExpanded:e=>(0,I.jsx)(be,{user:e,subscriptions:s.subsByUserId.get(e.id)??[],loading:s.subsLoading,error:s.subsError,onRetry:s.retrySubs,onAddSubscription:e=>s.openCreateSubscription(e.id),onOpenDelivery:e=>s.openDelivery(e.id),onEditSubscription:s.openEditSubscription,canMutate:n})},onRowClick:e=>s.toggleExpandedUser(e.id),renderMobileCard:t=>{let a=N(t.display_name,t.telegram_id),o=P(t,s.subsByUserId.get(t.id));return(0,I.jsxs)(`div`,{className:`flex flex-col gap-2.5`,children:[(0,I.jsxs)(`div`,{className:`flex items-start justify-between gap-2`,children:[(0,I.jsxs)(`div`,{className:`flex min-w-0 flex-col gap-0.5`,children:[(0,I.jsx)(l,{to:`/users/$id`,params:{id:String(t.id)},translate:`no`,onClick:e=>e.stopPropagation(),className:`type-table truncate text-fg hover:text-accent-signal hover:underline`,children:t.username}),a?(0,I.jsx)(`span`,{translate:`no`,className:`type-mono-sm truncate text-fg-secondary`,children:a}):null]}),(0,I.jsx)(m,{variant:t.status,label:i(t.status),size:`sm`})]}),(0,I.jsxs)(`div`,{className:`flex flex-wrap items-center justify-between gap-2`,children:[(0,I.jsx)(F,{entries:o}),(0,I.jsx)(`span`,{className:`type-mono-sm text-fg-secondary`,children:r(t.active_subscriptions_count,{one:e(`users.activeSubsRatioOne`),few:e(`users.activeSubsRatioFew`),many:e(`users.activeSubsRatio`),other:e(`users.activeSubsRatio`)},{active:t.active_subscriptions_count,total:t.subscriptions_count})})]}),(0,I.jsx)(D,{usedBytes:t.total_traffic_used_bytes,limitBytes:t.total_traffic_limit_bytes}),n?(0,I.jsx)(j,{user:t,layout:`mobile`,onAddSubscription:s.openCreateSubscription,onEdit:s.openEditUser,onDelete:s.requestDeleteUser}):null]})},emptyState:(0,I.jsx)(d,{icon:(0,I.jsx)(c,{size:20}),headingLevel:`h2`,title:e(`users.emptyTitle`),description:e(`users.emptyDescription`),primaryAction:n?{label:e(`users.newUser`),leftIcon:(0,I.jsx)(g,{size:16}),onClick:s.openCreateUser}:void 0}),filteredEmptyState:(0,I.jsx)(d,{icon:(0,I.jsx)(c,{size:20}),headingLevel:`h2`,title:e(`users.filteredEmptyTitle`),description:e(`users.filteredEmptyDescription`),primaryAction:{label:e(`users.resetFilters`),onClick:s.resetFilters}})}),(0,I.jsx)(k,{open:s.userFormState.open,onOpenChange:s.setUserFormOpen,mode:s.userFormState.mode,user:s.userFormState.user,chains:p.data?.items}),(0,I.jsx)(ye,{open:s.subFormState.open,onOpenChange:s.setSubFormOpen,mode:s.subFormState.mode,subscription:s.subFormState.subscription,defaultUserId:s.subFormState.defaultUserId,users:s.pickerUsers,chains:p.data?.items,nodes:h.data?.items,chainsLoading:p.isLoading}),(0,I.jsx)(O,{open:s.activeSubId!==null,onOpenChange:e=>{e||s.closeDelivery()},subscriptionId:s.activeSubId,initialSubscription:s.activeSub,chains:p.data?.items,nodes:h.data?.items,onEditSubscription:s.openEditSubscription}),(0,I.jsx)(re,{open:s.deleteTarget!==null,onOpenChange:e=>{e||s.closeDeleteDialog()},variant:`destructive`,title:s.deleteTarget?e(`users.detail.deleteDialogTitle`,{username:s.deleteTarget.username}):e(`users.deleteDialogTitleFallback`),description:s.deleteTarget?e(`users.detail.deleteDialogDesc`,{username:s.deleteTarget.username,count:s.deleteTarget.subscriptions_count}):``,confirmLabel:e(`users.detail.deleteUser`),cancelLabel:e(`common.cancel`),closeLabel:e(`common.dialog.closeAria`),loading:s.deletingUser,onConfirm:s.confirmDeleteUser,children:s.deleteError?(0,I.jsx)(ae,{severity:`error`,message:s.deleteError}):null})]})}var I;function L(){return(L=e((()=>{s(),f(),h(),p(),v(),y(),_e(),he(),ve(),M(),I=a()})))()}var R,z,B,V,H,U,W,G,K,q,J,Y,X,Z,Q;function $(){return($=e((()=>{n(),b(),ue(),i(),pe(),de(),C(),L(),t(),{expect:R,screen:z,within:B}=__STORYBOOK_MODULE_TEST__,V=[{...T[0],id:11,username:`alexandra.bartholomew-kowalski-eu-ops`,display_name:`Alexandra Bartholomew-Kowalski (Platform SRE Lead)`,telegram_id:`@alexandra_platform_sre_team_eu`,subscriptions_count:2,active_subscriptions_count:2,connected_ip:`2001:db8:85a3:0:0:8a2e:370:7334, 198.51.100.11, 198.51.100.12`},...T],H=[{...E[0],id:201,user_id:11,username:`alexandra.bartholomew-kowalski-eu-ops`,name:`engineering-corporate-workstation-eu-central-primary`,connected_ip:`2001:db8:85a3:0:0:8a2e:370:7334, 198.51.100.11, 198.51.100.12, 203.0.113.44`},{...E[1],id:202,user_id:11,username:`alexandra.bartholomew-kowalski-eu-ops`,name:`backup-travel-relay-gateway-profile`,connected_ip:`192.0.2.88, 203.0.113.99`,updated_at:fe},...E],U=r.meta({title:`Pages/UsersPage`,component:Se,parameters:{layout:`padded`,useMsw:!0},beforeEach({msw:e}){e.use(...w)}}),W=U.story({play:async({canvas:e,userEvent:t})=>{let n=await e.findByRole(`table`),r=B(n).getByRole(`link`,{name:`alice`}).closest(`tr`);await t.click(B(r).getByText(`1 / 1 active`));let i=await B(n).findByTestId(`user-expanded-subscriptions`);await R(i).toBeVisible(),await R(B(i).getByText(`macbook-pro`)).toBeVisible(),await t.click(B(r).getByTestId(`user-ip-activity-trigger`)),await R(await z.findByTestId(`user-ip-activity-popover`)).toBeVisible()}}),G=U.story({parameters:{skipQuerySettle:!0},beforeEach({msw:e}){e.use(S.get(`/api/v1/users`,()=>new Promise(()=>{})),S.get(`/api/v1/subscriptions`,()=>new Promise(()=>{})),...w)},play:async({canvas:e})=>{await R(e.queryByRole(`table`)).not.toBeInTheDocument()}}),K=U.story({beforeEach({msw:e}){e.use(S.get(`/api/v1/users`,()=>x.json({items:[],total:0})),S.get(`/api/v1/subscriptions`,()=>x.json({items:[],total:0})),...w)}}),q=U.story({beforeEach({msw:e}){e.use(S.get(`/api/v1/users`,()=>x.json({code:`unavailable`,error:`Unable to load users.`},{status:500})),...w)}}),J=U.story({beforeEach({msw:e}){e.use(S.delete(`/api/v1/users/:id`,()=>x.json({code:`internal_error`,error:`Delete failed on control plane.`},{status:500})),...w)},play:async({canvas:e,userEvent:t})=>{let n=await e.findByRole(`table`),r=B(n).getByRole(`link`,{name:`alice`}).closest(`tr`);await t.click(B(r).getByRole(`button`,{name:`Delete`}));let i=await z.findByRole(`alertdialog`);await t.click(B(i).getByRole(`button`,{name:`Delete User`})),await R(await B(i).findByRole(`alert`)).toHaveTextContent(`Delete failed on control plane.`)}}),Y=U.story({beforeEach({msw:e}){e.use(S.get(`/api/v1/users`,()=>x.json({items:V,total:V.length})),S.get(`/api/v1/subscriptions`,()=>x.json({items:H,total:H.length})),...w)},play:async({canvas:e,userEvent:t})=>{let n=await e.findByRole(`table`),r=B(n).getByRole(`link`,{name:`alexandra.bartholomew-kowalski-eu-ops`}).closest(`tr`);await t.click(B(r).getByTestId(`user-ip-activity-trigger`)),await R(await z.findByTestId(`user-ip-activity-popover`)).toBeVisible()}}),X=U.story({globals:{viewport:{value:`mobile2`,isRotated:!1}},play:async({canvas:e,userEvent:t})=>{let n=await e.findByTestId(`datatable-mobile-cards`);await R(n).toBeVisible();let r=B(n).getByRole(`link`,{name:`alice`}).closest(`[tabindex]`);await t.click(B(r).getByRole(`button`,{name:`Show Details`})),await R(await B(n).findByTestId(`user-expanded-subscriptions`)).toBeVisible()}}),Z=U.story({globals:{locale:`ru`}}),Q=[`Default`,`Loading`,`EmptyUsers`,`LoadError`,`DeleteUserError`,`LongStringsAndManyIps`,`MobileViewport`,`RussianLocale`],W.input.parameters={...W.input.parameters,docs:{...W.input.parameters?.docs,source:{originalSource:`meta.story({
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
  parameters: { skipQuerySettle: true },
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
      http.get('/api/v1/users', () => HttpResponse.json({ items: [], total: 0 })),
      http.get('/api/v1/subscriptions', () => HttpResponse.json({ items: [], total: 0 })),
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
      http.get('/api/v1/users', () => HttpResponse.json({ items: LONG_USERS, total: LONG_USERS.length })),
      http.get('/api/v1/subscriptions', () =>
        HttpResponse.json({ items: LONG_SUBS, total: LONG_SUBS.length }),
      ),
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