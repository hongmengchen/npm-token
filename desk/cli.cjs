const {spawnSync}=require('node:child_process')
const {verify}=require('./backend.cjs')
const [mode,...args]=process.argv.slice(2)
// HD already resolved the project and set cwd. Do not pass arbitrary options to the binary.
if(args.at(-2)==='--project')args.splice(-2)
const json=args.includes('--json')
const doctor=mode==='cli'&&args.filter(a=>a!=='--json').join(' ')==='doctor'
if(doctor||(mode==='tui'&&!args.length&&process.stdin.isTTY&&process.stdout.isTTY)){
  try{
    const child=spawnSync(verify(),doctor?['doctor',...(json?['--json']:[])]:['tui'],{
      env:{...process.env,HARNESS_DESK_PLUGIN:'npm-token'},stdio:'inherit',windowsHide:true,shell:false
    })
    if(child.error)throw child.error
    process.exitCode=child.status??130
  }catch{console.error('无法启动 npm-token，请验证插件');process.exitCode=1}
}else require('./sdk-cli.cjs')
