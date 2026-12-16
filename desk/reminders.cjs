const labels={
  due14:['waiting','私有凭据将在 14 天内到期'],
  due7:['waiting','私有凭据将在 7 天内到期'],
  due1:['waiting','私有凭据将在 1 天内到期'],
  refresh:['failed','自动换新失败，请核对凭据'],
  access:['failed','私有源认证或项目访问失败'],
  offline:['review','暂时无法核实私有源状态']
}
exports.deliver=(emit,previous,codes)=>{
  if(!Array.isArray(codes))return previous
  const next=[...new Set(codes.filter(c=>typeof c==='string'&&Object.hasOwn(labels,c)))]
  for(const code of previous)if(!next.includes(code)){
    emit('assistant',{taskId:code,status:'cancelled',title:'提醒已解除'})
  }
  for(const code of next){
    const [status,title]=labels[code]
    emit('assistant',{taskId:code,status,title})
  }
  return next
}
