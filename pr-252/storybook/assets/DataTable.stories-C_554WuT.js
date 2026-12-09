import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{D as t,E as n}from"./emotion-EJbHKSKA.js";import{n as r,t as i}from"./preview-DvAdg0lz.js";import{t as a}from"./react-Dl6wxFMh.js";import{t as o}from"./jsx-runtime-DclU3Yl9.js";import{Ot as s,j as c,u as l}from"./queryString-D_ri2zFC.js";function u(){let[e,t]=(0,d.useState)(()=>new Set([1])),n=e=>{t(t=>{let n=new Set(t);return n.has(e)?n.delete(e):n.add(e),n})};return(0,f.jsx)(s,{variant:`pill-list`,columns:_,rows:g,getRowKey:e=>e.id,onRowClick:e=>n(e.id),expandable:{expandedKeys:e,onToggle:n,renderExpanded:e=>(0,f.jsxs)(`div`,{className:`type-meta text-fg-secondary`,children:[`Expanded node details for `,e.name,` (`,e.ipv4,`)`]})}})}var d,f,p,m,h,g,_,v,y,b,x;function S(){return(S=e((()=>{n(),d=a(),i(),l(),f=o(),t(),{expect:p,fn:m,within:h}=__STORYBOOK_MODULE_TEST__,g=[{id:1,name:`core-de-02`,core:`xray`,ipv4:`192.0.2.10`,status:`up`},{id:2,name:`edge-eu-01`,core:`haproxy`,ipv4:`198.51.100.42`,status:`up`},{id:3,name:`exit-us-03`,core:`xray`,ipv4:`203.0.113.77`,status:`degraded`}],_=[{key:`name`,header:`Node`,sortable:!0,stickyFirst:!0,renderCell:e=>(0,f.jsx)(`span`,{className:`type-mono text-fg`,children:e.name})},{key:`core`,header:`Core`,renderCell:e=>(0,f.jsx)(c,{variant:e.core,size:`sm`})},{key:`ipv4`,header:`Public IPv4`,renderCell:e=>(0,f.jsx)(`span`,{className:`type-mono-sm text-fg-secondary`,children:e.ipv4})},{key:`status`,header:`Status`,stickyLast:!0,renderCell:e=>(0,f.jsx)(c,{variant:e.status,size:`sm`})}],v=r.meta({title:`UI/DataTable`,component:s,args:{columns:_,rows:g,getRowKey:e=>e.id,onRowClick:m()}}),y=v.story({render:e=>(0,f.jsx)(s,{title:`Cluster Nodes`,columns:_,rows:g,getRowKey:e=>e.id,onRowClick:e.onRowClick,sort:{key:`name`,direction:`asc`},onSort:m()}),play:async({canvas:e})=>{let t=e.getByRole(`table`);await p(h(t).getByText(`core-de-02`)).toBeVisible(),await p(h(t).getByText(`edge-eu-01`)).toBeVisible();let n=e.getByRole(`heading`,{name:`Cluster Nodes`}),r=h(t).getByRole(`columnheader`,{name:`Node`}),i=h(t).getByText(`core-de-02`),a=n.getBoundingClientRect().left,o=h(r).getByRole(`button`).getBoundingClientRect().left,s=i.getBoundingClientRect().left;await p(Math.abs(a-o)).toBeLessThanOrEqual(1),await p(Math.abs(a-s)).toBeLessThanOrEqual(1);let c=h(t).getByRole(`columnheader`,{name:`Status`});await p(getComputedStyle(r).paddingLeft).toBe(`20px`),await p(getComputedStyle(c).paddingRight).toBe(`20px`)}}),b=v.story({render:()=>(0,f.jsx)(u,{}),play:async({canvas:e,userEvent:t})=>{let n=e.getByRole(`table`);await p(h(n).getByRole(`columnheader`,{name:`Expand row`})).toBeInTheDocument(),await p(h(n).getByText(`Expanded node details for core-de-02 (192.0.2.10)`)).toBeVisible();let r=h(n).getByText(`edge-eu-01`).closest(`tr`);await t.click(h(r).getByRole(`button`,{name:`Expand details`})),await p(h(n).getByText(`Expanded node details for edge-eu-01 (198.51.100.42)`)).toBeVisible()}}),x=[`Dense`,`Expandable`],y.input.parameters={...y.input.parameters,docs:{...y.input.parameters?.docs,source:{originalSource:`meta.story({
  render: (args) => (
    <DataTable
      title="Cluster Nodes"
      columns={COLUMNS}
      rows={ROWS}
      getRowKey={(row) => row.id}
      onRowClick={args.onRowClick}
      sort={{ key: 'name', direction: 'asc' }}
      onSort={fn()}
    />
  ),
  play: async ({ canvas }) => {
    const table = canvas.getByRole('table');
    await expect(within(table).getByText('core-de-02')).toBeVisible();
    await expect(within(table).getByText('edge-eu-01')).toBeVisible();

    const heading = canvas.getByRole('heading', { name: 'Cluster Nodes' });
    const firstHeader = within(table).getByRole('columnheader', { name: 'Node' });
    const firstCell = within(table).getByText('core-de-02');
    const headingLeft = heading.getBoundingClientRect().left;
    const headerBtnLeft = within(firstHeader).getByRole('button').getBoundingClientRect().left;
    const firstCellLeft = firstCell.getBoundingClientRect().left;
    await expect(Math.abs(headingLeft - headerBtnLeft)).toBeLessThanOrEqual(1);
    await expect(Math.abs(headingLeft - firstCellLeft)).toBeLessThanOrEqual(1);

    const lastHeader = within(table).getByRole('columnheader', { name: 'Status' });
    await expect(getComputedStyle(firstHeader).paddingLeft).toBe('20px');
    await expect(getComputedStyle(lastHeader).paddingRight).toBe('20px');
  },
})`,...y.input.parameters?.docs?.source}}},b.input.parameters={...b.input.parameters,docs:{...b.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () => <ExpandableDataTableStory />,
  play: async ({ canvas, userEvent }) => {
    const table = canvas.getByRole('table');
    await expect(within(table).getByRole('columnheader', { name: 'Expand row' })).toBeInTheDocument();
    await expect(within(table).getByText('Expanded node details for core-de-02 (192.0.2.10)')).toBeVisible();
    const edgeRow = within(table).getByText('edge-eu-01').closest('tr')!;
    await userEvent.click(within(edgeRow).getByRole('button', { name: 'Expand details' }));
    await expect(
      within(table).getByText('Expanded node details for edge-eu-01 (198.51.100.42)'),
    ).toBeVisible();
  },
})`,...b.input.parameters?.docs?.source}}}})))()}S();export{y as Dense,b as Expandable,x as __namedExportsOrder};