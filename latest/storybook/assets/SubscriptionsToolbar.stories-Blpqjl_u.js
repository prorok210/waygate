import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-nyD3Ns8V.js";import{n as a,t as o}from"./SubscriptionsToolbar-Bn3_ssEA.js";var s,c,l,u,d,f,p,m;function h(){return(h=e((()=>{n(),i(),a(),t(),{expect:s,fn:c}=__STORYBOOK_MODULE_TEST__,l=r.meta({title:`Subscriptions/SubscriptionsToolbar`,component:o,args:{searchText:``,selectedUserId:void 0,userFilterOptions:[{value:``,label:`All users`},{value:`1`,label:`alice`},{value:`2`,label:`boris`}],validStatus:``,onSearchChange:c(),onUserFilterChange:c(),onStatusFilterChange:c()}}),u=l.story({play:async({canvas:e,userEvent:t,args:n})=>{await t.type(e.getByRole(`textbox`,{name:`Search subscriptions`}),`phone`),await s(n.onSearchChange).toHaveBeenCalled(),await t.click(e.getByRole(`button`,{name:/^Limited$/})),await s(n.onStatusFilterChange).toHaveBeenCalledWith(`limited`)}}),d=l.story({args:{searchText:`long-device-subscription-profile-name-for-overflow-check`,selectedUserId:1,userFilterOptions:[{value:``,label:`All users`},{value:`1`,label:`engineering-corporate-account-owner`}],validStatus:`expired`}}),f=l.story({globals:{viewport:{value:`mobile2`,isRotated:!1}}}),p=l.story({globals:{locale:`ru`},play:async({canvasElement:e})=>{await s(e.textContent).toContain(`Истекла`)}}),m=[`Default`,`LongUserAndQuery`,`MobileViewport`,`RussianLocale`],u.input.parameters={...u.input.parameters,docs:{...u.input.parameters?.docs,source:{originalSource:`meta.story({
  play: async ({ canvas, userEvent, args }) => {
    await userEvent.type(canvas.getByRole('textbox', { name: 'Search subscriptions' }), 'phone');
    await expect(args.onSearchChange).toHaveBeenCalled();

    await userEvent.click(canvas.getByRole('button', { name: /^Limited$/ }));
    await expect(args.onStatusFilterChange).toHaveBeenCalledWith('limited');
  },
})`,...u.input.parameters?.docs?.source}}},d.input.parameters={...d.input.parameters,docs:{...d.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    searchText: 'long-device-subscription-profile-name-for-overflow-check',
    selectedUserId: 1,
    userFilterOptions: [
      { value: '', label: 'All users' },
      { value: '1', label: 'engineering-corporate-account-owner' },
    ],
    validStatus: 'expired',
  },
})`,...d.input.parameters?.docs?.source}}},f.input.parameters={...f.input.parameters,docs:{...f.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: {
    viewport: { value: 'mobile2', isRotated: false },
  },
})`,...f.input.parameters?.docs?.source}}},p.input.parameters={...p.input.parameters,docs:{...p.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: {
    locale: 'ru',
  },
  play: async ({ canvasElement }) => {
    await expect(canvasElement.textContent).toContain('Истекла');
  },
})`,...p.input.parameters?.docs?.source}}}})))()}h();export{u as Default,d as LongUserAndQuery,f as MobileViewport,p as RussianLocale,m as __namedExportsOrder};