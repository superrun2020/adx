// Minimum readable widths include sort buttons. Keep the site (or first
// dimension) on every group, even if it was selected after another dimension.
const widths = {
  url:156,account:132,channel:78,adUnit:135,adUnitId:96,date:90,advertiser:90,
  dataSource:76,dataStatus:92,adjustedEcpm:130,revenue:106,ecpm:82,
  firstRevenue:115,recoveryRevenue:126,rollbackRevenue:108,diffAmount:118,
  channelRevenue:106,upstreamRevenue:106,grossProfit:108,upstreamSharePercent:85,channelSharePercent:85
};
export function reportColumnGroups(columns,width) {
  const size=c=>c.dataIndex==='ecpm' && c.title?.props?.label?.length>4?110:
    c.dataIndex==='dataStatus' && c.compare?158:widths[c.dataIndex]||73;
  const available=width?Math.max(210,width-18):Infinity;
  const anchor=columns.find(c=>c.dataIndex==='url')||columns[0];
  if(!anchor)return [[]];
  const groups=[[anchor]];
  let used=size(anchor);
  for(const c of columns) {
    if(c===anchor)continue;
    if(used+size(c)>available && groups.at(-1).length>1){
      groups.push([anchor]);
      used=size(anchor);
    }
    groups.at(-1).push(c);
    used+=size(c);
  }
  return groups.map(group=>{
    const total=group.reduce((sum,c)=>sum+size(c),0);
    return (groups.length===1?columns:group).map(c=>({...c,width:100*size(c)/total+'%'}));
  });
}
