const sdk=require('./sdk-backend.cjs')
const {execFile}=require('node:child_process')
const {homedir}=require('node:os')
const path=require('node:path')
const {watchFile}=require('node:fs')
const {deliver}=require('./reminders.cjs')
exports.verify=sdk.verify
exports.start=async ctx=>{
  await sdk.start(ctx)
  let current=[],busy=false,pending=false,debounce
  function refresh(){
    if(busy){pending=true;return}
    let file
    try{file=sdk.verify()}catch{return}
    busy=true
    execFile(file,['alerts','--json'],{cwd:homedir(),timeout:90000,windowsHide:true,maxBuffer:2048},(err,out)=>{
      busy=false
      if(!err){
        try{current=deliver(ctx.emit,current,JSON.parse(out))}catch{}
      }
      if(pending){pending=false;refresh()}
    })
  }
  function changed(){clearTimeout(debounce);debounce=setTimeout(refresh,1500)}
  // The HD worker is scoped to this plugin and terminates on last disconnect.
  for(const file of [path.join(homedir(),'.npmrc'),path.join(process.env.APPDATA,'npm-token','last-refresh-failed')]){
    watchFile(file,{interval:5000,persistent:false},(now,was)=>{if(now.mtimeMs!==was.mtimeMs)changed()})
  }
  changed()
  setInterval(refresh,6*3600000).unref()
  // Enabling the pet after the initial check must also surface existing alerts.
  setInterval(()=>deliver(ctx.emit,current,current),60000).unref()
}
