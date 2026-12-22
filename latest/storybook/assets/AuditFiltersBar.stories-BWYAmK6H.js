import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-BlW_vb9L.js";import{n as a,t as o}from"./AuditFiltersBar-HYF9c4ni.js";var s,c,l,u,d,f,p,m;function h(){return(h=e((()=>{n(),i(),a(),t(),{expect:s,fn:c}=__STORYBOOK_MODULE_TEST__,l=r.meta({title:`Audit/AuditFiltersBar`,component:o,args:{draftActor:``,draftAction:``,draftTargetKind:``,draftTargetId:``,pageSize:50,isFiltered:!1,onDraftActorChange:c(),onDraftActionChange:c(),onDraftTargetKindChange:c(),onDraftTargetIdChange:c(),onPageSizeChange:c(),onApply:c(e=>e.preventDefault()),onClear:c()}}),u=l.story({play:async({canvas:e})=>{await s(e.getByRole(`combobox`,{name:`Action`})).toHaveTextContent(`All actions`),await s(e.getByRole(`combobox`,{name:`Target Kind`})).toHaveTextContent(`All target kinds`)}}),d=l.story({args:{draftActor:`admin-ops`,draftAction:`node.update`,draftTargetKind:`node`,draftTargetId:`1`,isFiltered:!0},play:async({canvas:e})=>{await s(e.getByRole(`combobox`,{name:`Action`})).toHaveTextContent(`node.update`),await s(e.getByRole(`combobox`,{name:`Target Kind`})).toHaveTextContent(`node`),await s(e.getByRole(`button`,{name:`Clear`})).toBeVisible()}}),f=l.story({globals:{locale:`ru`},play:async({canvas:e})=>{await s(e.getByRole(`combobox`,{name:`Действие`})).toHaveTextContent(`Все действия`),await s(e.getByRole(`combobox`,{name:`Тип объекта`})).toHaveTextContent(`Все типы объектов`)}}),p=l.story({globals:{viewport:{value:`mobile2`,isRotated:!1}}}),m=[`DefaultAll`,`ActiveSelection`,`RussianLocale`,`MobileViewport`],u.input.parameters={...u.input.parameters,docs:{...u.input.parameters?.docs,source:{originalSource:`meta.story({
  play: async ({ canvas }) => {
    await expect(canvas.getByRole('combobox', { name: 'Action' })).toHaveTextContent('All actions');
    await expect(canvas.getByRole('combobox', { name: 'Target Kind' })).toHaveTextContent('All target kinds');
  },
})`,...u.input.parameters?.docs?.source}}},d.input.parameters={...d.input.parameters,docs:{...d.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    draftActor: 'admin-ops',
    draftAction: 'node.update',
    draftTargetKind: 'node',
    draftTargetId: '1',
    isFiltered: true,
  },
  play: async ({ canvas }) => {
    await expect(canvas.getByRole('combobox', { name: 'Action' })).toHaveTextContent('node.update');
    await expect(canvas.getByRole('combobox', { name: 'Target Kind' })).toHaveTextContent('node');
    await expect(canvas.getByRole('button', { name: 'Clear' })).toBeVisible();
  },
})`,...d.input.parameters?.docs?.source}}},f.input.parameters={...f.input.parameters,docs:{...f.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: {
    locale: 'ru',
  },
  play: async ({ canvas }) => {
    await expect(canvas.getByRole('combobox', { name: 'Действие' })).toHaveTextContent('Все действия');
    await expect(canvas.getByRole('combobox', { name: 'Тип объекта' })).toHaveTextContent(
      'Все типы объектов',
    );
  },
})`,...f.input.parameters?.docs?.source}}},p.input.parameters={...p.input.parameters,docs:{...p.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: {
    viewport: { value: 'mobile2', isRotated: false },
  },
})`,...p.input.parameters?.docs?.source}}}})))()}h();export{d as ActiveSelection,u as DefaultAll,p as MobileViewport,f as RussianLocale,m as __namedExportsOrder};