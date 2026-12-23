import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-B_zEleaT.js";import{t as a}from"./jsx-runtime-DclU3Yl9.js";import{n as o,t as s}from"./useQuery-CrF2jFgs.js";import{$t as c,St as ee,_ as te,bt as l,ft as u,ln as d,n as ne,t as f,tt as p,un as m,xt as re,y as h}from"./ui-BxqXo1Dq.js";import{Ii as ie,M as ae,U as g,bs as oe,i as se,k as ce,m as le,r as ue,rs as _,s as v,t as y,xs as b}from"./i18n-OLS5rSmB.js";import{s as de,t as x}from"./auth-DQiZ4n7Y.js";import{n as fe,t as S}from"./http-response-BkOidJ8Q.js";import{n as pe,t as C}from"./http-T9733LiY.js";import{r as me,t as w}from"./handlers-D1pKdf_7.js";import{d as he,l as ge}from"./fixtures-Ub8nGYq_.js";import{a as _e,i as T,r as E}from"./fixturesEntities-BWABlNUK.js";import{c as ve}from"./dnsSyncMessages-7eg6rMaS.js";import{t as ye}from"./nodes-BIBxHyiD.js";import{n as be,t as xe}from"./chains-B7TynqMf.js";import{t as D}from"./subscriptions-B-xHhPEu.js";import{r as O}from"./SubscriptionDeliveryHero-CdgXBROY.js";import{t as k}from"./SubscriptionFormDrawer-CJLfzVeG.js";import{t as A}from"./SubscriptionDeliveryDrawer-C2ehRsUE.js";import{i as j,l as Se,n as M,t as Ce,u as N}from"./users-MVj6yBgV.js";import{r as P}from"./UserOverviewCard-YHCe3ecA.js";import{t as we}from"./UserExpandedSubscriptions-DeIEXaxY.js";import{t as F}from"./UserIpActivityCell-DEnOvc5E.js";function Te(){let{t:e}=le(),t=re(`(max-width: 767px)`),{canMutate:n}=de(),r=v(),i=se(),a=ue(),s=Se(),l=s.userFormState.open||s.subFormState.open||s.activeSubId!==null,f=o({...be.list(),enabled:l,retry:!1}),m=o({...ve.list(),enabled:s.subFormState.open||s.activeSubId!==null,retry:!1}),y=[{key:`user`,header:e(`users.columns.user`),renderCell:e=>{let t=N(e.display_name,e.telegram_id);return(0,I.jsx)(`div`,{className:`min-w-0`,children:t?(0,I.jsx)(ne,{title:e.username,subtitle:t,subtitleMono:!1,to:`/users/${e.id}`}):(0,I.jsx)(d,{to:`/users/$id`,params:{id:String(e.id)},translate:`no`,className:`type-table truncate font-medium text-fg hover:text-accent-signal hover:underline`,children:e.username})})}},{key:`status`,header:e(`users.columns.status`),renderCell:e=>(0,I.jsx)(h,{variant:e.status,label:i(e.status)})},{key:`subs`,header:e(`users.columns.subs`),renderCell:t=>(0,I.jsx)(`span`,{className:`type-mono-sm whitespace-nowrap text-fg`,children:r(t.active_subscriptions_count,{one:e(`users.activeSubsRatioOne`),few:e(`users.activeSubsRatioFew`),many:e(`users.activeSubsRatio`),other:e(`users.activeSubsRatio`)},{active:t.active_subscriptions_count,total:t.subscriptions_count})})},{key:`traffic`,header:e(`users.columns.totalTraffic`),renderCell:e=>(0,I.jsx)(`div`,{className:`min-w-[160px]`,children:(0,I.jsx)(O,{usedBytes:e.total_traffic_used_bytes,limitBytes:e.total_traffic_limit_bytes})})},{key:`ip_activity`,header:e(`users.columns.ipActivity`),renderCell:e=>(0,I.jsx)(F,{entries:P(e,s.subsByUserId.get(e.id))})},...n?[{key:`actions`,header:e(`users.columns.actions`),align:`right`,renderCell:e=>(0,I.jsx)(M,{user:e,layout:`desktop`,onAddSubscription:s.openCreateSubscription,onEdit:s.openEditUser,onDelete:s.requestDeleteUser})}]:[]],b=[{value:``,label:e(`common.all`),count:s.allUsers.length},{value:`active`,label:e(`users.filterActive`),count:s.activeCount},{value:`disabled`,label:e(`users.filterDisabled`),count:s.disabledCount}],x=(0,I.jsxs)(`div`,{className:`flex w-full flex-wrap items-center justify-between gap-2.5`,children:[(0,I.jsx)(ae,{"aria-label":e(`users.searchLabel`),name:`user-search`,spellCheck:!1,value:s.searchQueryParam,placeholder:e(`users.searchPlaceholder`),className:`h-9 w-full text-[0.8125rem] md:h-9 md:text-[0.8125rem] sm:w-80`,onChange:e=>s.setSearch(e.target.value)}),(0,I.jsx)(`div`,{className:`flex flex-wrap items-center gap-2`,children:(0,I.jsx)(`div`,{role:`group`,"aria-label":e(`users.statusFilterLabel`),className:`inline-flex flex-wrap items-center gap-1 rounded-md border border-line-hairline bg-input p-1`,children:b.map(e=>{let t=s.statusFilter===e.value;return(0,I.jsx)(`button`,{type:`button`,"aria-pressed":t,onClick:()=>s.setStatusFilter(e.value),className:oe(`waygate-touch-target waygate-pill inline-flex h-7 items-center justify-center rounded-sm border px-2.5 text-[0.75rem] leading-none font-medium whitespace-nowrap transition-[background-color,border-color,color] duration-150 ease-out`,t?`waygate-pill-active border-accent-signal/35 text-fg`:`border-transparent text-fg-secondary hover:text-fg`),children:(0,I.jsx)(ce,{children:`${e.label} (${e.count})`})},e.value||`all`)})})})]});return(0,I.jsxs)(`div`,{className:`flex flex-col gap-5`,children:[(0,I.jsx)(te,{title:e(`users.title`),freshness:e(t?`users.freshnessMobile`:`users.freshness`,{total:s.allUsers.length,active:s.activeCount}),actions:n?(0,I.jsx)(ie,{variant:`primary`,size:`md`,leftIcon:(0,I.jsx)(_,{size:16}),onClick:s.openCreateUser,children:e(`users.newUser`)}):void 0}),(0,I.jsx)(u,{variant:`dense`,rows:s.filteredUsers,columns:y,getRowKey:e=>e.id,labels:a,loading:s.isLoading,error:s.errorMessage,onRetry:s.retryList,isFiltered:s.isFiltered,toolbar:x,expandable:{expandedKeys:s.expandedUserIds,onToggle:s.toggleExpandedUser,renderExpanded:e=>(0,I.jsx)(we,{user:e,subscriptions:s.subsByUserId.get(e.id)??[],loading:s.subsLoading,error:s.subsError,onRetry:s.retrySubs,onAddSubscription:e=>s.openCreateSubscription(e.id),onOpenDelivery:e=>s.openDelivery(e.id),onEditSubscription:s.openEditSubscription,canMutate:n})},onRowClick:e=>s.toggleExpandedUser(e.id),renderMobileCard:t=>{let a=N(t.display_name,t.telegram_id),o=P(t,s.subsByUserId.get(t.id));return(0,I.jsxs)(`div`,{className:`flex flex-col gap-2.5`,children:[(0,I.jsxs)(`div`,{className:`flex items-start justify-between gap-2`,children:[(0,I.jsxs)(`div`,{className:`flex min-w-0 flex-col gap-0.5`,children:[(0,I.jsx)(d,{to:`/users/$id`,params:{id:String(t.id)},translate:`no`,onClick:e=>e.stopPropagation(),className:`type-table truncate text-fg hover:text-accent-signal hover:underline`,children:t.username}),a?(0,I.jsx)(`span`,{translate:`no`,className:`type-mono-sm truncate text-fg-secondary`,children:a}):null]}),(0,I.jsx)(h,{variant:t.status,label:i(t.status),size:`sm`})]}),(0,I.jsxs)(`div`,{className:`flex flex-wrap items-center justify-between gap-2`,children:[(0,I.jsx)(F,{entries:o}),(0,I.jsx)(`span`,{className:`type-mono-sm text-fg-secondary`,children:r(t.active_subscriptions_count,{one:e(`users.activeSubsRatioOne`),few:e(`users.activeSubsRatioFew`),many:e(`users.activeSubsRatio`),other:e(`users.activeSubsRatio`)},{active:t.active_subscriptions_count,total:t.subscriptions_count})})]}),(0,I.jsx)(O,{usedBytes:t.total_traffic_used_bytes,limitBytes:t.total_traffic_limit_bytes}),n?(0,I.jsx)(M,{user:t,layout:`mobile`,onAddSubscription:s.openCreateSubscription,onEdit:s.openEditUser,onDelete:s.requestDeleteUser}):null]})},emptyState:(0,I.jsx)(p,{icon:(0,I.jsx)(c,{size:20}),headingLevel:`h2`,title:e(`users.emptyTitle`),description:e(`users.emptyDescription`),primaryAction:n?{label:e(`users.newUser`),leftIcon:(0,I.jsx)(_,{size:16}),onClick:s.openCreateUser}:void 0}),filteredEmptyState:(0,I.jsx)(p,{icon:(0,I.jsx)(c,{size:20}),headingLevel:`h2`,title:e(`users.filteredEmptyTitle`),description:e(`users.filteredEmptyDescription`),primaryAction:{label:e(`users.resetFilters`),onClick:s.resetFilters}})}),(0,I.jsx)(j,{open:s.userFormState.open,onOpenChange:s.setUserFormOpen,mode:s.userFormState.mode,user:s.userFormState.user,chains:f.data?.items}),(0,I.jsx)(k,{open:s.subFormState.open,onOpenChange:s.setSubFormOpen,mode:s.subFormState.mode,subscription:s.subFormState.subscription,defaultUserId:s.subFormState.defaultUserId,users:s.allUsers,chains:f.data?.items,nodes:m.data?.items,chainsLoading:f.isLoading}),(0,I.jsx)(A,{open:s.activeSubId!==null,onOpenChange:e=>{e||s.closeDelivery()},subscriptionId:s.activeSubId,initialSubscription:s.activeSub,chains:f.data?.items,nodes:m.data?.items,onEditSubscription:s.openEditSubscription}),(0,I.jsx)(ee,{open:s.deleteTarget!==null,onOpenChange:e=>{e||s.closeDeleteDialog()},variant:`destructive`,title:s.deleteTarget?e(`users.detail.deleteDialogTitle`,{username:s.deleteTarget.username}):e(`users.deleteDialogTitleFallback`),description:s.deleteTarget?e(`users.detail.deleteDialogDesc`,{username:s.deleteTarget.username,count:s.deleteTarget.subscriptions_count}):``,confirmLabel:e(`users.detail.deleteUser`),cancelLabel:e(`common.cancel`),closeLabel:e(`common.dialog.closeAria`),loading:s.deletingUser,onConfirm:s.confirmDeleteUser,children:s.deleteError?(0,I.jsx)(g,{severity:`error`,message:s.deleteError}):null})]})}var I;function L(){return(L=e((()=>{s(),m(),b(),l(),f(),y(),x(),xe(),ye(),D(),Ce(),I=a()})))()}var R,z,B,V,H,U,W,G,K,q,J,Y,X,Z,Q;function $(){return($=e((()=>{n(),fe(),pe(),i(),_e(),he(),me(),L(),t(),{expect:R,screen:z,within:B}=__STORYBOOK_MODULE_TEST__,V=[{...T[0],id:11,username:`alexandra.bartholomew-kowalski-eu-ops`,display_name:`Alexandra Bartholomew-Kowalski (Platform SRE Lead)`,telegram_id:`@alexandra_platform_sre_team_eu`,subscriptions_count:2,active_subscriptions_count:2,connected_ip:`2001:db8:85a3:0:0:8a2e:370:7334, 198.51.100.11, 198.51.100.12`},...T],H=[{...E[0],id:201,user_id:11,username:`alexandra.bartholomew-kowalski-eu-ops`,name:`engineering-corporate-workstation-eu-central-primary`,connected_ip:`2001:db8:85a3:0:0:8a2e:370:7334, 198.51.100.11, 198.51.100.12, 203.0.113.44`},{...E[1],id:202,user_id:11,username:`alexandra.bartholomew-kowalski-eu-ops`,name:`backup-travel-relay-gateway-profile`,connected_ip:`192.0.2.88, 203.0.113.99`,updated_at:ge},...E],U=r.meta({title:`Pages/UsersPage`,component:Te,parameters:{layout:`padded`,useMsw:!0},beforeEach({msw:e}){e.use(...w)}}),W=U.story({play:async({canvas:e,userEvent:t})=>{let n=await e.findByRole(`table`),r=B(n).getByRole(`link`,{name:`alice`}).closest(`tr`);await t.click(B(r).getByText(`1 / 1 active`));let i=await B(n).findByTestId(`user-expanded-subscriptions`);await R(i).toBeVisible(),await R(B(i).getByText(`macbook-pro`)).toBeVisible(),await t.click(B(r).getByTestId(`user-ip-activity-trigger`)),await R(await z.findByTestId(`user-ip-activity-popover`)).toBeVisible()}}),G=U.story({parameters:{skipQuerySettle:!0},beforeEach({msw:e}){e.use(C.get(`/api/v1/users`,()=>new Promise(()=>{})),C.get(`/api/v1/subscriptions`,()=>new Promise(()=>{})),...w)},play:async({canvas:e})=>{await R(e.queryByRole(`table`)).not.toBeInTheDocument()}}),K=U.story({beforeEach({msw:e}){e.use(C.get(`/api/v1/users`,()=>S.json({items:[]})),C.get(`/api/v1/subscriptions`,()=>S.json({items:[]})),...w)}}),q=U.story({beforeEach({msw:e}){e.use(C.get(`/api/v1/users`,()=>S.json({code:`unavailable`,error:`Unable to load users.`},{status:500})),...w)}}),J=U.story({beforeEach({msw:e}){e.use(C.delete(`/api/v1/users/:id`,()=>S.json({code:`internal_error`,error:`Delete failed on control plane.`},{status:500})),...w)},play:async({canvas:e,userEvent:t})=>{let n=await e.findByRole(`table`),r=B(n).getByRole(`link`,{name:`alice`}).closest(`tr`);await t.click(B(r).getByRole(`button`,{name:`Delete`}));let i=await z.findByRole(`alertdialog`);await t.click(B(i).getByRole(`button`,{name:`Delete User`})),await R(await B(i).findByRole(`alert`)).toHaveTextContent(`Delete failed on control plane.`)}}),Y=U.story({beforeEach({msw:e}){e.use(C.get(`/api/v1/users`,()=>S.json({items:V})),C.get(`/api/v1/subscriptions`,()=>S.json({items:H})),...w)},play:async({canvas:e,userEvent:t})=>{let n=await e.findByRole(`table`),r=B(n).getByRole(`link`,{name:`alexandra.bartholomew-kowalski-eu-ops`}).closest(`tr`);await t.click(B(r).getByTestId(`user-ip-activity-trigger`)),await R(await z.findByTestId(`user-ip-activity-popover`)).toBeVisible()}}),X=U.story({globals:{viewport:{value:`mobile2`,isRotated:!1}},play:async({canvas:e,userEvent:t})=>{let n=await e.findByTestId(`datatable-mobile-cards`);await R(n).toBeVisible();let r=B(n).getByRole(`link`,{name:`alice`}).closest(`[tabindex]`);await t.click(B(r).getByRole(`button`,{name:`Show Details`})),await R(await B(n).findByTestId(`user-expanded-subscriptions`)).toBeVisible()}}),Z=U.story({globals:{locale:`ru`}}),Q=[`Default`,`Loading`,`EmptyUsers`,`LoadError`,`DeleteUserError`,`LongStringsAndManyIps`,`MobileViewport`,`RussianLocale`],W.input.parameters={...W.input.parameters,docs:{...W.input.parameters?.docs,source:{originalSource:`meta.story({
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