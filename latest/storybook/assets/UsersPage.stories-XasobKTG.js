import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-caT_5A_K.js";import{t as a}from"./jsx-runtime-DclU3Yl9.js";import{i as o,r as s}from"./useMutation-DWcogk4y.js";import{Jt as c,_t as ee,an as l,dt as u,et as d,g as te,in as f,n as ne,t as p,v as m}from"./ui-DLR7dulS.js";import{$o as h,H as re,Li as ie,O as ae,gs as g,hs as oe,i as _,j as v,p as y,r as se,s as ce,t as b}from"./i18n-BIB9gS6M.js";import{n as le,t as x}from"./http-response-BkOidJ8Q.js";import{n as ue,t as S}from"./http-T9733LiY.js";import{r as de,t as C}from"./handlers-QoWUxBQl.js";import{c as fe,o as pe}from"./fixtures-BzAWiTYN.js";import{a as me,i as w,r as T}from"./fixturesEntities-BWABlNUK.js";import{c as he}from"./dnsSyncMessages-DsCqZ_UH.js";import{t as ge}from"./nodes-B5xW0ETl.js";import{n as _e,t as ve}from"./chains-BLOodLjP.js";import{t as ye}from"./subscriptions-OhWBYos0.js";import{r as E}from"./SubscriptionDeliveryHero-_wHBsJZa.js";import{t as D}from"./SubscriptionFormDrawer-DGB_oj0i.js";import{t as O}from"./SubscriptionDeliveryDrawer-BmV4e7J8.js";import{i as k,l as A,n as j,t as M,u as N}from"./users-Ug7JkwBn.js";import{r as P}from"./UserOverviewCard-CofvTEXL.js";import{t as be}from"./UserExpandedSubscriptions-CsfctjP8.js";import{t as F}from"./UserIpActivityCell-aSfxz-PA.js";function xe(){let{t:e}=y(),t=ce(),n=_(),r=se(),i=A(),a=i.userFormState.open||i.subFormState.open||i.activeSubId!==null,s=o({..._e.list(),enabled:a,retry:!1}),l=o({...he.list(),enabled:i.subFormState.open||i.activeSubId!==null,retry:!1}),p=[{key:`user`,header:e(`users.columns.user`),renderCell:e=>{let t=N(e.display_name,e.telegram_id);return(0,I.jsx)(`div`,{className:`min-w-0`,children:t?(0,I.jsx)(ne,{title:e.username,subtitle:t,subtitleMono:!1,to:`/users/${e.id}`}):(0,I.jsx)(f,{to:`/users/$id`,params:{id:String(e.id)},translate:`no`,className:`type-table truncate font-medium text-fg hover:text-accent-signal hover:underline`,children:e.username})})}},{key:`status`,header:e(`users.columns.status`),renderCell:e=>(0,I.jsx)(m,{variant:e.status,label:n(e.status)})},{key:`subs`,header:e(`users.columns.subs`),renderCell:n=>(0,I.jsx)(`span`,{className:`type-mono-sm whitespace-nowrap text-fg`,children:t(n.active_subscriptions_count,{one:e(`users.activeSubsRatioOne`),few:e(`users.activeSubsRatioFew`),many:e(`users.activeSubsRatio`),other:e(`users.activeSubsRatio`)},{active:n.active_subscriptions_count,total:n.subscriptions_count})})},{key:`traffic`,header:e(`users.columns.totalTraffic`),renderCell:e=>(0,I.jsx)(`div`,{className:`min-w-[160px]`,children:(0,I.jsx)(E,{usedBytes:e.total_traffic_used_bytes,limitBytes:e.total_traffic_limit_bytes})})},{key:`ip_activity`,header:e(`users.columns.ipActivity`),renderCell:e=>(0,I.jsx)(F,{entries:P(e,i.subsByUserId.get(e.id))})},{key:`actions`,header:e(`users.columns.actions`),align:`right`,renderCell:e=>(0,I.jsx)(j,{user:e,layout:`desktop`,onAddSubscription:i.openCreateSubscription,onEdit:i.openEditUser,onDelete:i.requestDeleteUser})}],g=[{value:``,label:e(`common.all`),count:i.allUsers.length},{value:`active`,label:e(`users.filterActive`),count:i.activeCount},{value:`disabled`,label:e(`users.filterDisabled`),count:i.disabledCount}],b=(0,I.jsxs)(`div`,{className:`flex w-full flex-wrap items-center justify-between gap-2.5`,children:[(0,I.jsx)(v,{"aria-label":e(`users.searchLabel`),name:`user-search`,spellCheck:!1,value:i.searchQueryParam,placeholder:e(`users.searchPlaceholder`),className:`h-9 w-full text-[0.8125rem] md:h-9 md:text-[0.8125rem] sm:w-80`,onChange:e=>i.setSearch(e.target.value)}),(0,I.jsx)(`div`,{className:`flex flex-wrap items-center gap-2`,children:(0,I.jsx)(`div`,{role:`group`,"aria-label":e(`users.statusFilterLabel`),className:`inline-flex flex-wrap items-center gap-1 rounded-md border border-line-hairline bg-input p-1`,children:g.map(e=>{let t=i.statusFilter===e.value;return(0,I.jsx)(`button`,{type:`button`,"aria-pressed":t,onClick:()=>i.setStatusFilter(e.value),className:oe(`waygate-touch-target waygate-pill inline-flex h-7 items-center justify-center rounded-sm border px-2.5 text-[0.75rem] leading-none font-medium whitespace-nowrap transition-[background-color,border-color,color] duration-150 ease-out`,t?`waygate-pill-active border-accent-signal/35 text-fg`:`border-transparent text-fg-secondary hover:text-fg`),children:(0,I.jsx)(ae,{children:`${e.label} (${e.count})`})},e.value||`all`)})})})]});return(0,I.jsxs)(`div`,{className:`flex flex-col gap-5`,children:[(0,I.jsx)(te,{title:e(`users.title`),freshness:e(`users.freshness`,{total:i.allUsers.length,active:i.activeCount}),actions:(0,I.jsx)(ie,{variant:`primary`,size:`md`,leftIcon:(0,I.jsx)(h,{size:16}),onClick:i.openCreateUser,children:e(`users.newUser`)})}),(0,I.jsx)(u,{variant:`dense`,rows:i.filteredUsers,columns:p,getRowKey:e=>e.id,labels:r,loading:i.isLoading,error:i.errorMessage,onRetry:i.retryList,isFiltered:i.isFiltered,toolbar:b,expandable:{expandedKeys:i.expandedUserIds,onToggle:i.toggleExpandedUser,renderExpanded:e=>(0,I.jsx)(be,{user:e,subscriptions:i.subsByUserId.get(e.id)??[],loading:i.subsLoading,error:i.subsError,onRetry:i.retrySubs,onAddSubscription:e=>i.openCreateSubscription(e.id),onOpenDelivery:e=>i.openDelivery(e.id),onEditSubscription:i.openEditSubscription})},onRowClick:e=>i.toggleExpandedUser(e.id),renderMobileCard:r=>{let a=N(r.display_name,r.telegram_id),o=P(r,i.subsByUserId.get(r.id));return(0,I.jsxs)(`div`,{className:`flex flex-col gap-2.5`,children:[(0,I.jsxs)(`div`,{className:`flex items-start justify-between gap-2`,children:[(0,I.jsxs)(`div`,{className:`flex min-w-0 flex-col gap-0.5`,children:[(0,I.jsx)(f,{to:`/users/$id`,params:{id:String(r.id)},translate:`no`,onClick:e=>e.stopPropagation(),className:`type-table truncate text-fg hover:text-accent-signal hover:underline`,children:r.username}),a?(0,I.jsx)(`span`,{translate:`no`,className:`type-mono-sm truncate text-fg-secondary`,children:a}):null]}),(0,I.jsx)(m,{variant:r.status,label:n(r.status),size:`sm`})]}),(0,I.jsxs)(`div`,{className:`flex flex-wrap items-center justify-between gap-2`,children:[(0,I.jsx)(F,{entries:o}),(0,I.jsx)(`span`,{className:`type-mono-sm text-fg-secondary`,children:t(r.active_subscriptions_count,{one:e(`users.activeSubsRatioOne`),few:e(`users.activeSubsRatioFew`),many:e(`users.activeSubsRatio`),other:e(`users.activeSubsRatio`)},{active:r.active_subscriptions_count,total:r.subscriptions_count})})]}),(0,I.jsx)(E,{usedBytes:r.total_traffic_used_bytes,limitBytes:r.total_traffic_limit_bytes}),(0,I.jsx)(j,{user:r,layout:`mobile`,onAddSubscription:i.openCreateSubscription,onEdit:i.openEditUser,onDelete:i.requestDeleteUser})]})},emptyState:(0,I.jsx)(d,{icon:(0,I.jsx)(c,{size:20}),headingLevel:`h2`,title:e(`users.emptyTitle`),description:e(`users.emptyDescription`),primaryAction:{label:e(`users.newUser`),leftIcon:(0,I.jsx)(h,{size:16}),onClick:i.openCreateUser}}),filteredEmptyState:(0,I.jsx)(d,{icon:(0,I.jsx)(c,{size:20}),headingLevel:`h2`,title:e(`users.filteredEmptyTitle`),description:e(`users.filteredEmptyDescription`),primaryAction:{label:e(`users.resetFilters`),onClick:i.resetFilters}})}),(0,I.jsx)(k,{open:i.userFormState.open,onOpenChange:i.setUserFormOpen,mode:i.userFormState.mode,user:i.userFormState.user,chains:s.data?.items}),(0,I.jsx)(D,{open:i.subFormState.open,onOpenChange:i.setSubFormOpen,mode:i.subFormState.mode,subscription:i.subFormState.subscription,defaultUserId:i.subFormState.defaultUserId,users:i.allUsers,chains:s.data?.items,nodes:l.data?.items,chainsLoading:s.isLoading}),(0,I.jsx)(O,{open:i.activeSubId!==null,onOpenChange:e=>{e||i.closeDelivery()},subscriptionId:i.activeSubId,initialSubscription:i.activeSub,chains:s.data?.items,nodes:l.data?.items,onEditSubscription:i.openEditSubscription}),(0,I.jsx)(ee,{open:i.deleteTarget!==null,onOpenChange:e=>{e||i.closeDeleteDialog()},variant:`destructive`,title:i.deleteTarget?e(`users.detail.deleteDialogTitle`,{username:i.deleteTarget.username}):e(`users.deleteDialogTitleFallback`),description:i.deleteTarget?e(`users.detail.deleteDialogDesc`,{username:i.deleteTarget.username,count:i.deleteTarget.subscriptions_count}):``,confirmLabel:e(`users.detail.deleteUser`),cancelLabel:e(`common.cancel`),closeLabel:e(`common.dialog.closeAria`),loading:i.deletingUser,onConfirm:i.confirmDeleteUser,children:i.deleteError?(0,I.jsx)(re,{severity:`error`,message:i.deleteError}):null})]})}var I;function L(){return(L=e((()=>{s(),l(),g(),p(),b(),ve(),ge(),ye(),M(),I=a()})))()}var R,z,B,V,H,U,W,G,K,q,J,Y,X,Z,Q;function $(){return($=e((()=>{n(),le(),ue(),i(),me(),fe(),de(),L(),t(),{expect:R,screen:z,within:B}=__STORYBOOK_MODULE_TEST__,V=[{...w[0],id:11,username:`alexandra.bartholomew-kowalski-eu-ops`,display_name:`Alexandra Bartholomew-Kowalski (Platform SRE Lead)`,telegram_id:`@alexandra_platform_sre_team_eu`,subscriptions_count:2,active_subscriptions_count:2,connected_ip:`2001:db8:85a3:0:0:8a2e:370:7334, 198.51.100.11, 198.51.100.12`},...w],H=[{...T[0],id:201,user_id:11,username:`alexandra.bartholomew-kowalski-eu-ops`,name:`engineering-corporate-workstation-eu-central-primary`,connected_ip:`2001:db8:85a3:0:0:8a2e:370:7334, 198.51.100.11, 198.51.100.12, 203.0.113.44`},{...T[1],id:202,user_id:11,username:`alexandra.bartholomew-kowalski-eu-ops`,name:`backup-travel-relay-gateway-profile`,connected_ip:`192.0.2.88, 203.0.113.99`,updated_at:pe},...T],U=r.meta({title:`Pages/UsersPage`,component:xe,parameters:{layout:`padded`,useMsw:!0},beforeEach({msw:e}){e.use(...C)}}),W=U.story({play:async({canvas:e,userEvent:t})=>{let n=await e.findByRole(`table`),r=B(n).getByRole(`link`,{name:`alice`}).closest(`tr`);await t.click(B(r).getByText(`1 / 1 active`));let i=await B(n).findByTestId(`user-expanded-subscriptions`);await R(i).toBeVisible(),await R(B(i).getByText(`macbook-pro`)).toBeVisible(),await t.click(B(r).getByTestId(`user-ip-activity-trigger`)),await R(await z.findByTestId(`user-ip-activity-popover`)).toBeVisible()}}),G=U.story({parameters:{skipQuerySettle:!0},beforeEach({msw:e}){e.use(S.get(`/api/v1/users`,()=>new Promise(()=>{})),S.get(`/api/v1/subscriptions`,()=>new Promise(()=>{})),...C)},play:async({canvas:e})=>{await R(e.queryByRole(`table`)).not.toBeInTheDocument()}}),K=U.story({beforeEach({msw:e}){e.use(S.get(`/api/v1/users`,()=>x.json({items:[]})),S.get(`/api/v1/subscriptions`,()=>x.json({items:[]})),...C)}}),q=U.story({beforeEach({msw:e}){e.use(S.get(`/api/v1/users`,()=>x.json({code:`unavailable`,error:`Unable to load users.`},{status:500})),...C)}}),J=U.story({beforeEach({msw:e}){e.use(S.delete(`/api/v1/users/:id`,()=>x.json({code:`internal_error`,error:`Delete failed on control plane.`},{status:500})),...C)},play:async({canvas:e,userEvent:t})=>{let n=await e.findByRole(`table`),r=B(n).getByRole(`link`,{name:`alice`}).closest(`tr`);await t.click(B(r).getByRole(`button`,{name:`Delete`}));let i=await z.findByRole(`alertdialog`);await t.click(B(i).getByRole(`button`,{name:`Delete User`})),await R(await B(i).findByRole(`alert`)).toHaveTextContent(`Delete failed on control plane.`)}}),Y=U.story({beforeEach({msw:e}){e.use(S.get(`/api/v1/users`,()=>x.json({items:V})),S.get(`/api/v1/subscriptions`,()=>x.json({items:H})),...C)},play:async({canvas:e,userEvent:t})=>{let n=await e.findByRole(`table`),r=B(n).getByRole(`link`,{name:`alexandra.bartholomew-kowalski-eu-ops`}).closest(`tr`);await t.click(B(r).getByTestId(`user-ip-activity-trigger`)),await R(await z.findByTestId(`user-ip-activity-popover`)).toBeVisible()}}),X=U.story({globals:{viewport:{value:`mobile2`,isRotated:!1}},play:async({canvas:e,userEvent:t})=>{let n=await e.findByTestId(`datatable-mobile-cards`);await R(n).toBeVisible();let r=B(n).getByRole(`link`,{name:`alice`}).closest(`[tabindex]`);await t.click(B(r).getByRole(`button`,{name:`Show Details`})),await R(await B(n).findByTestId(`user-expanded-subscriptions`)).toBeVisible()}}),Z=U.story({globals:{locale:`ru`}}),Q=[`Default`,`Loading`,`EmptyUsers`,`LoadError`,`DeleteUserError`,`LongStringsAndManyIps`,`MobileViewport`,`RussianLocale`],W.input.parameters={...W.input.parameters,docs:{...W.input.parameters?.docs,source:{originalSource:`meta.story({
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