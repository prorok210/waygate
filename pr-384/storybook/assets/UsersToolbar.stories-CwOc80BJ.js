import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-tk3EwL85.js";import{n as a,t as o}from"./UsersToolbar-NDd6QK0O.js";var s,c,l,u,d,f,p,m,h;function g(){return(g=e((()=>{n(),i(),a(),t(),{expect:s,fn:c,screen:l}=__STORYBOOK_MODULE_TEST__,u=r.meta({title:`Users/UsersToolbar`,component:o,args:{searchText:``,statusFilter:``,pageSize:25,onSearchChange:c(),onStatusFilterChange:c(),onPageSizeChange:c()}}),d=u.story({play:async({canvas:e,userEvent:t,args:n})=>{await t.type(e.getByRole(`textbox`,{name:`Search users`}),`alice`),await s(n.onSearchChange).toHaveBeenCalled(),await t.click(e.getByRole(`button`,{name:/^Disabled$/})),await s(n.onStatusFilterChange).toHaveBeenCalledWith(`disabled`),await t.click(e.getByRole(`combobox`,{name:`Users per page`})),await t.click(await l.findByRole(`option`,{name:`50 / page`})),await s(n.onPageSizeChange).toHaveBeenCalledWith(50)}}),f=u.story({args:{searchText:`engineering-corporate-user-long-display-name-filter@example.com`,statusFilter:`active`,pageSize:100}}),p=u.story({globals:{viewport:{value:`mobile2`,isRotated:!1}}}),m=u.story({globals:{locale:`ru`},play:async({canvasElement:e})=>{await s(e.textContent).toContain(`25 / стр.`),await s(e.textContent).toContain(`Активные`)}}),h=[`Default`,`ActiveFilterAndLongQuery`,`MobileViewport`,`RussianLocale`],d.input.parameters={...d.input.parameters,docs:{...d.input.parameters?.docs,source:{originalSource:`meta.story({
  play: async ({ canvas, userEvent, args }) => {
    await userEvent.type(canvas.getByRole('textbox', { name: 'Search users' }), 'alice');
    await expect(args.onSearchChange).toHaveBeenCalled();

    await userEvent.click(canvas.getByRole('button', { name: /^Disabled$/ }));
    await expect(args.onStatusFilterChange).toHaveBeenCalledWith('disabled');

    await userEvent.click(canvas.getByRole('combobox', { name: 'Users per page' }));
    await userEvent.click(await screen.findByRole('option', { name: '50 / page' }));
    await expect(args.onPageSizeChange).toHaveBeenCalledWith(50);
  },
})`,...d.input.parameters?.docs?.source}}},f.input.parameters={...f.input.parameters,docs:{...f.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    searchText: 'engineering-corporate-user-long-display-name-filter@example.com',
    statusFilter: 'active',
    pageSize: 100,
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
    await expect(canvasElement.textContent).toContain('Активные');
  },
})`,...m.input.parameters?.docs?.source}}}})))()}g();export{f as ActiveFilterAndLongQuery,d as Default,p as MobileViewport,m as RussianLocale,h as __namedExportsOrder};