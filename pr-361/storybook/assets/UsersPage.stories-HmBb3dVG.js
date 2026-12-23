import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-DUL9pP7z.js";import{t as a}from"./jsx-runtime-DclU3Yl9.js";import{i as o,r as s}from"./useMutation-DwA8BOig.js";import{Yt as c,_ as ee,an as l,ft as te,n as u,on as d,t as f,tt as p,vt as ne,y as m}from"./ui-CI1j276j.js";import{Ii as h,M as re,U as ie,i as ae,k as oe,m as se,ns as g,r as ce,s as _,t as v,vs as le,ys as y}from"./i18n-z7zUxrQ2.js";import{a as ue,t as b}from"./auth-Cg6eBW91.js";import{n as de,t as x}from"./http-response-BkOidJ8Q.js";import{n as fe,t as S}from"./http-T9733LiY.js";import{r as pe,t as C}from"./handlers-Cg644OOV.js";import{c as me,o as he}from"./fixtures-BzAWiTYN.js";import{a as ge,i as w,r as T}from"./fixturesEntities-BWABlNUK.js";import{c as _e}from"./dnsSyncMessages-qcRMuJzg.js";import{t as ve}from"./nodes-POdmKWg7.js";import{n as ye,t as be}from"./chains-VttrkXyQ.js";import{t as E}from"./subscriptions-CMDCIU14.js";import{r as D}from"./SubscriptionDeliveryHero-HM3SSaTv.js";import{t as O}from"./SubscriptionFormDrawer-wjXh1hv_.js";import{t as k}from"./SubscriptionDeliveryDrawer-D-DTvioq.js";import{i as A,l as j,n as M,t as xe,u as N}from"./users-x1w6U5Ka.js";import{r as P}from"./UserOverviewCard-CNE_hexd.js";import{t as Se}from"./UserExpandedSubscriptions-DZz0HiFo.js";import{t as F}from"./UserIpActivityCell-DYG4pVyU.js";function Ce(){let{t:e}=se(),{canMutate:t}=ue(),n=_(),r=ae(),i=ce(),a=j(),s=a.userFormState.open||a.subFormState.open||a.activeSubId!==null,d=o({...ye.list(),enabled:s,retry:!1}),f=o({..._e.list(),enabled:a.subFormState.open||a.activeSubId!==null,retry:!1}),v=[{key:`user`,header:e(`users.columns.user`),renderCell:e=>{let t=N(e.display_name,e.telegram_id);return(0,I.jsx)(`div`,{className:`min-w-0`,children:t?(0,I.jsx)(u,{title:e.username,subtitle:t,subtitleMono:!1,to:`/users/${e.id}`}):(0,I.jsx)(l,{to:`/users/$id`,params:{id:String(e.id)},translate:`no`,className:`type-table truncate font-medium text-fg hover:text-accent-signal hover:underline`,children:e.username})})}},{key:`status`,header:e(`users.columns.status`),renderCell:e=>(0,I.jsx)(m,{variant:e.status,label:r(e.status)})},{key:`subs`,header:e(`users.columns.subs`),renderCell:t=>(0,I.jsx)(`span`,{className:`type-mono-sm whitespace-nowrap text-fg`,children:n(t.active_subscriptions_count,{one:e(`users.activeSubsRatioOne`),few:e(`users.activeSubsRatioFew`),many:e(`users.activeSubsRatio`),other:e(`users.activeSubsRatio`)},{active:t.active_subscriptions_count,total:t.subscriptions_count})})},{key:`traffic`,header:e(`users.columns.totalTraffic`),renderCell:e=>(0,I.jsx)(`div`,{className:`min-w-[160px]`,children:(0,I.jsx)(D,{usedBytes:e.total_traffic_used_bytes,limitBytes:e.total_traffic_limit_bytes})})},{key:`ip_activity`,header:e(`users.columns.ipActivity`),renderCell:e=>(0,I.jsx)(F,{entries:P(e,a.subsByUserId.get(e.id))})},...t?[{key:`actions`,header:e(`users.columns.actions`),align:`right`,renderCell:e=>(0,I.jsx)(M,{user:e,layout:`desktop`,onAddSubscription:a.openCreateSubscription,onEdit:a.openEditUser,onDelete:a.requestDeleteUser})}]:[]],y=[{value:``,label:e(`common.all`),count:a.allUsers.length},{value:`active`,label:e(`users.filterActive`),count:a.activeCount},{value:`disabled`,label:e(`users.filterDisabled`),count:a.disabledCount}],b=(0,I.jsxs)(`div`,{className:`flex w-full flex-wrap items-center justify-between gap-2.5`,children:[(0,I.jsx)(re,{"aria-label":e(`users.searchLabel`),name:`user-search`,spellCheck:!1,value:a.searchQueryParam,placeholder:e(`users.searchPlaceholder`),className:`h-9 w-full text-[0.8125rem] md:h-9 md:text-[0.8125rem] sm:w-80`,onChange:e=>a.setSearch(e.target.value)}),(0,I.jsx)(`div`,{className:`flex flex-wrap items-center gap-2`,children:(0,I.jsx)(`div`,{role:`group`,"aria-label":e(`users.statusFilterLabel`),className:`inline-flex flex-wrap items-center gap-1 rounded-md border border-line-hairline bg-input p-1`,children:y.map(e=>{let t=a.statusFilter===e.value;return(0,I.jsx)(`button`,{type:`button`,"aria-pressed":t,onClick:()=>a.setStatusFilter(e.value),className:le(`waygate-touch-target waygate-pill inline-flex h-7 items-center justify-center rounded-sm border px-2.5 text-[0.75rem] leading-none font-medium whitespace-nowrap transition-[background-color,border-color,color] duration-150 ease-out`,t?`waygate-pill-active border-accent-signal/35 text-fg`:`border-transparent text-fg-secondary hover:text-fg`),children:(0,I.jsx)(oe,{children:`${e.label} (${e.count})`})},e.value||`all`)})})})]});return(0,I.jsxs)(`div`,{className:`flex flex-col gap-5`,children:[(0,I.jsx)(ee,{title:e(`users.title`),freshness:e(`users.freshness`,{total:a.allUsers.length,active:a.activeCount}),actions:t?(0,I.jsx)(h,{variant:`primary`,size:`md`,leftIcon:(0,I.jsx)(g,{size:16}),onClick:a.openCreateUser,children:e(`users.newUser`)}):void 0}),(0,I.jsx)(te,{variant:`dense`,rows:a.filteredUsers,columns:v,getRowKey:e=>e.id,labels:i,loading:a.isLoading,error:a.errorMessage,onRetry:a.retryList,isFiltered:a.isFiltered,toolbar:b,expandable:{expandedKeys:a.expandedUserIds,onToggle:a.toggleExpandedUser,renderExpanded:e=>(0,I.jsx)(Se,{user:e,subscriptions:a.subsByUserId.get(e.id)??[],loading:a.subsLoading,error:a.subsError,onRetry:a.retrySubs,onAddSubscription:e=>a.openCreateSubscription(e.id),onOpenDelivery:e=>a.openDelivery(e.id),onEditSubscription:a.openEditSubscription,canMutate:t})},onRowClick:e=>a.toggleExpandedUser(e.id),renderMobileCard:i=>{let o=N(i.display_name,i.telegram_id),s=P(i,a.subsByUserId.get(i.id));return(0,I.jsxs)(`div`,{className:`flex flex-col gap-2.5`,children:[(0,I.jsxs)(`div`,{className:`flex items-start justify-between gap-2`,children:[(0,I.jsxs)(`div`,{className:`flex min-w-0 flex-col gap-0.5`,children:[(0,I.jsx)(l,{to:`/users/$id`,params:{id:String(i.id)},translate:`no`,onClick:e=>e.stopPropagation(),className:`type-table truncate text-fg hover:text-accent-signal hover:underline`,children:i.username}),o?(0,I.jsx)(`span`,{translate:`no`,className:`type-mono-sm truncate text-fg-secondary`,children:o}):null]}),(0,I.jsx)(m,{variant:i.status,label:r(i.status),size:`sm`})]}),(0,I.jsxs)(`div`,{className:`flex flex-wrap items-center justify-between gap-2`,children:[(0,I.jsx)(F,{entries:s}),(0,I.jsx)(`span`,{className:`type-mono-sm text-fg-secondary`,children:n(i.active_subscriptions_count,{one:e(`users.activeSubsRatioOne`),few:e(`users.activeSubsRatioFew`),many:e(`users.activeSubsRatio`),other:e(`users.activeSubsRatio`)},{active:i.active_subscriptions_count,total:i.subscriptions_count})})]}),(0,I.jsx)(D,{usedBytes:i.total_traffic_used_bytes,limitBytes:i.total_traffic_limit_bytes}),t?(0,I.jsx)(M,{user:i,layout:`mobile`,onAddSubscription:a.openCreateSubscription,onEdit:a.openEditUser,onDelete:a.requestDeleteUser}):null]})},emptyState:(0,I.jsx)(p,{icon:(0,I.jsx)(c,{size:20}),headingLevel:`h2`,title:e(`users.emptyTitle`),description:e(`users.emptyDescription`),primaryAction:t?{label:e(`users.newUser`),leftIcon:(0,I.jsx)(g,{size:16}),onClick:a.openCreateUser}:void 0}),filteredEmptyState:(0,I.jsx)(p,{icon:(0,I.jsx)(c,{size:20}),headingLevel:`h2`,title:e(`users.filteredEmptyTitle`),description:e(`users.filteredEmptyDescription`),primaryAction:{label:e(`users.resetFilters`),onClick:a.resetFilters}})}),(0,I.jsx)(A,{open:a.userFormState.open,onOpenChange:a.setUserFormOpen,mode:a.userFormState.mode,user:a.userFormState.user,chains:d.data?.items}),(0,I.jsx)(O,{open:a.subFormState.open,onOpenChange:a.setSubFormOpen,mode:a.subFormState.mode,subscription:a.subFormState.subscription,defaultUserId:a.subFormState.defaultUserId,users:a.allUsers,chains:d.data?.items,nodes:f.data?.items,chainsLoading:d.isLoading}),(0,I.jsx)(k,{open:a.activeSubId!==null,onOpenChange:e=>{e||a.closeDelivery()},subscriptionId:a.activeSubId,initialSubscription:a.activeSub,chains:d.data?.items,nodes:f.data?.items,onEditSubscription:a.openEditSubscription}),(0,I.jsx)(ne,{open:a.deleteTarget!==null,onOpenChange:e=>{e||a.closeDeleteDialog()},variant:`destructive`,title:a.deleteTarget?e(`users.detail.deleteDialogTitle`,{username:a.deleteTarget.username}):e(`users.deleteDialogTitleFallback`),description:a.deleteTarget?e(`users.detail.deleteDialogDesc`,{username:a.deleteTarget.username,count:a.deleteTarget.subscriptions_count}):``,confirmLabel:e(`users.detail.deleteUser`),cancelLabel:e(`common.cancel`),closeLabel:e(`common.dialog.closeAria`),loading:a.deletingUser,onConfirm:a.confirmDeleteUser,children:a.deleteError?(0,I.jsx)(ie,{severity:`error`,message:a.deleteError}):null})]})}var I;function L(){return(L=e((()=>{s(),d(),y(),f(),v(),b(),be(),ve(),E(),xe(),I=a()})))()}var R,z,B,V,H,U,W,G,K,q,J,Y,X,Z,Q;function $(){return($=e((()=>{n(),de(),fe(),i(),ge(),me(),pe(),L(),t(),{expect:R,screen:z,within:B}=__STORYBOOK_MODULE_TEST__,V=[{...w[0],id:11,username:`alexandra.bartholomew-kowalski-eu-ops`,display_name:`Alexandra Bartholomew-Kowalski (Platform SRE Lead)`,telegram_id:`@alexandra_platform_sre_team_eu`,subscriptions_count:2,active_subscriptions_count:2,connected_ip:`2001:db8:85a3:0:0:8a2e:370:7334, 198.51.100.11, 198.51.100.12`},...w],H=[{...T[0],id:201,user_id:11,username:`alexandra.bartholomew-kowalski-eu-ops`,name:`engineering-corporate-workstation-eu-central-primary`,connected_ip:`2001:db8:85a3:0:0:8a2e:370:7334, 198.51.100.11, 198.51.100.12, 203.0.113.44`},{...T[1],id:202,user_id:11,username:`alexandra.bartholomew-kowalski-eu-ops`,name:`backup-travel-relay-gateway-profile`,connected_ip:`192.0.2.88, 203.0.113.99`,updated_at:he},...T],U=r.meta({title:`Pages/UsersPage`,component:Ce,parameters:{layout:`padded`,useMsw:!0},beforeEach({msw:e}){e.use(...C)}}),W=U.story({play:async({canvas:e,userEvent:t})=>{let n=await e.findByRole(`table`),r=B(n).getByRole(`link`,{name:`alice`}).closest(`tr`);await t.click(B(r).getByText(`1 / 1 active`));let i=await B(n).findByTestId(`user-expanded-subscriptions`);await R(i).toBeVisible(),await R(B(i).getByText(`macbook-pro`)).toBeVisible(),await t.click(B(r).getByTestId(`user-ip-activity-trigger`)),await R(await z.findByTestId(`user-ip-activity-popover`)).toBeVisible()}}),G=U.story({parameters:{skipQuerySettle:!0},beforeEach({msw:e}){e.use(S.get(`/api/v1/users`,()=>new Promise(()=>{})),S.get(`/api/v1/subscriptions`,()=>new Promise(()=>{})),...C)},play:async({canvas:e})=>{await R(e.queryByRole(`table`)).not.toBeInTheDocument()}}),K=U.story({beforeEach({msw:e}){e.use(S.get(`/api/v1/users`,()=>x.json({items:[]})),S.get(`/api/v1/subscriptions`,()=>x.json({items:[]})),...C)}}),q=U.story({beforeEach({msw:e}){e.use(S.get(`/api/v1/users`,()=>x.json({code:`unavailable`,error:`Unable to load users.`},{status:500})),...C)}}),J=U.story({beforeEach({msw:e}){e.use(S.delete(`/api/v1/users/:id`,()=>x.json({code:`internal_error`,error:`Delete failed on control plane.`},{status:500})),...C)},play:async({canvas:e,userEvent:t})=>{let n=await e.findByRole(`table`),r=B(n).getByRole(`link`,{name:`alice`}).closest(`tr`);await t.click(B(r).getByRole(`button`,{name:`Delete`}));let i=await z.findByRole(`alertdialog`);await t.click(B(i).getByRole(`button`,{name:`Delete User`})),await R(await B(i).findByRole(`alert`)).toHaveTextContent(`Delete failed on control plane.`)}}),Y=U.story({beforeEach({msw:e}){e.use(S.get(`/api/v1/users`,()=>x.json({items:V})),S.get(`/api/v1/subscriptions`,()=>x.json({items:H})),...C)},play:async({canvas:e,userEvent:t})=>{let n=await e.findByRole(`table`),r=B(n).getByRole(`link`,{name:`alexandra.bartholomew-kowalski-eu-ops`}).closest(`tr`);await t.click(B(r).getByTestId(`user-ip-activity-trigger`)),await R(await z.findByTestId(`user-ip-activity-popover`)).toBeVisible()}}),X=U.story({globals:{viewport:{value:`mobile2`,isRotated:!1}},play:async({canvas:e,userEvent:t})=>{let n=await e.findByTestId(`datatable-mobile-cards`);await R(n).toBeVisible();let r=B(n).getByRole(`link`,{name:`alice`}).closest(`[tabindex]`);await t.click(B(r).getByRole(`button`,{name:`Show Details`})),await R(await B(n).findByTestId(`user-expanded-subscriptions`)).toBeVisible()}}),Z=U.story({globals:{locale:`ru`}}),Q=[`Default`,`Loading`,`EmptyUsers`,`LoadError`,`DeleteUserError`,`LongStringsAndManyIps`,`MobileViewport`,`RussianLocale`],W.input.parameters={...W.input.parameters,docs:{...W.input.parameters?.docs,source:{originalSource:`meta.story({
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