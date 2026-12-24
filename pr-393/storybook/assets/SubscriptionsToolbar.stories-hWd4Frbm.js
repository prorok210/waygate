import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-CRCW6qBv.js";import{n as a,t as o}from"./SubscriptionsToolbar-qZjLILwY.js";var s,c,l,u,d,f,p,m,h;function g(){return(g=e((()=>{n(),i(),a(),t(),{expect:s,fn:c,screen:l}=__STORYBOOK_MODULE_TEST__,u=r.meta({title:`Subscriptions/SubscriptionsToolbar`,component:o,args:{searchText:``,selectedUserId:void 0,userFilterOptions:[{value:``,label:`All users`},{value:`1`,label:`alice`},{value:`2`,label:`boris`}],validStatus:``,pageSize:25,onSearchChange:c(),onUserFilterChange:c(),onStatusFilterChange:c(),onPageSizeChange:c()}}),d=u.story({play:async({canvas:e,userEvent:t,args:n})=>{await t.type(e.getByRole(`textbox`,{name:`Search subscriptions`}),`phone`),await s(n.onSearchChange).toHaveBeenCalled(),await t.click(e.getByRole(`button`,{name:/^Limited$/})),await s(n.onStatusFilterChange).toHaveBeenCalledWith(`limited`),await t.click(e.getByRole(`combobox`,{name:`Subscriptions per page`})),await t.click(await l.findByRole(`option`,{name:`100 / page`})),await s(n.onPageSizeChange).toHaveBeenCalledWith(100)}}),f=u.story({args:{searchText:`long-device-subscription-profile-name-for-overflow-check`,selectedUserId:1,userFilterOptions:[{value:``,label:`All users`},{value:`1`,label:`engineering-corporate-account-owner`}],validStatus:`expired`,pageSize:50}}),p=u.story({globals:{viewport:{value:`mobile2`,isRotated:!1}}}),m=u.story({globals:{locale:`ru`},play:async({canvasElement:e})=>{await s(e.textContent).toContain(`25 / стр.`),await s(e.textContent).toContain(`Истекла`)}}),h=[`Default`,`LongUserAndQuery`,`MobileViewport`,`RussianLocale`],d.input.parameters={...d.input.parameters,docs:{...d.input.parameters?.docs,source:{originalSource:`meta.story({
  play: async ({ canvas, userEvent, args }) => {
    await userEvent.type(canvas.getByRole('textbox', { name: 'Search subscriptions' }), 'phone');
    await expect(args.onSearchChange).toHaveBeenCalled();

    await userEvent.click(canvas.getByRole('button', { name: /^Limited$/ }));
    await expect(args.onStatusFilterChange).toHaveBeenCalledWith('limited');

    await userEvent.click(canvas.getByRole('combobox', { name: 'Subscriptions per page' }));
    await userEvent.click(await screen.findByRole('option', { name: '100 / page' }));
    await expect(args.onPageSizeChange).toHaveBeenCalledWith(100);
  },
})`,...d.input.parameters?.docs?.source}}},f.input.parameters={...f.input.parameters,docs:{...f.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    searchText: 'long-device-subscription-profile-name-for-overflow-check',
    selectedUserId: 1,
    userFilterOptions: [
      { value: '', label: 'All users' },
      { value: '1', label: 'engineering-corporate-account-owner' },
    ],
    validStatus: 'expired',
    pageSize: 50,
  },
})`,...f.input.parameters?.docs?.source}}},p.input.parameters={...p.input.parameters,docs:{...p.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: {
    viewport: { value: 'mobile2', isRotated: false },
  },
})`,...p.input.parameters?.docs?.source}}},m.input.parameters={...m.input.parameters,docs:{...m.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: {
    locale: 'ru',
  },
  play: async ({ canvasElement }) => {
    await expect(canvasElement.textContent).toContain('25 / стр.');
    await expect(canvasElement.textContent).toContain('Истекла');
  },
})`,...m.input.parameters?.docs?.source}}}})))()}g();export{d as Default,f as LongUserAndQuery,p as MobileViewport,m as RussianLocale,h as __namedExportsOrder};