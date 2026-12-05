import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{D as t,E as n}from"./emotion-EJbHKSKA.js";import{n as r,t as i}from"./preview-Cw74-0eq.js";import{t as a}from"./jsx-runtime-DclU3Yl9.js";import{Ct as o,c as s,k as c}from"./i18n-B8mwG6dH.js";var l,u,d,f,p,m,h,g,_;function v(){return(v=e((()=>{n(),i(),s(),l=a(),t(),{expect:u,fn:d,within:f}=__STORYBOOK_MODULE_TEST__,p=[{id:1,name:`core-de-02`,core:`xray`,ipv4:`192.0.2.10`,status:`up`},{id:2,name:`edge-eu-01`,core:`haproxy`,ipv4:`198.51.100.42`,status:`up`},{id:3,name:`exit-us-03`,core:`xray`,ipv4:`203.0.113.77`,status:`degraded`}],m=[{key:`name`,header:`Node`,sortable:!0,stickyFirst:!0,renderCell:e=>(0,l.jsx)(`span`,{className:`type-mono text-fg`,children:e.name})},{key:`core`,header:`Core`,renderCell:e=>(0,l.jsx)(c,{variant:e.core,size:`sm`})},{key:`ipv4`,header:`Public IPv4`,renderCell:e=>(0,l.jsx)(`span`,{className:`type-mono-sm text-fg-secondary`,children:e.ipv4})},{key:`status`,header:`Status`,stickyLast:!0,renderCell:e=>(0,l.jsx)(c,{variant:e.status,size:`sm`})}],h=r.meta({title:`UI/DataTable`,component:o,args:{columns:m,rows:p,getRowKey:e=>e.id,onRowClick:d()}}),g=h.story({render:e=>(0,l.jsx)(o,{title:`Cluster Nodes`,columns:m,rows:p,getRowKey:e=>e.id,onRowClick:e.onRowClick,sort:{key:`name`,direction:`asc`},onSort:d()}),play:async({canvas:e})=>{let t=e.getByRole(`table`);await u(f(t).getByText(`core-de-02`)).toBeVisible(),await u(f(t).getByText(`edge-eu-01`)).toBeVisible()}}),_=[`Dense`],g.input.parameters={...g.input.parameters,docs:{...g.input.parameters?.docs,source:{originalSource:`meta.story({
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
  },
})`,...g.input.parameters?.docs?.source}}}})))()}v();export{g as Dense,_ as __namedExportsOrder};