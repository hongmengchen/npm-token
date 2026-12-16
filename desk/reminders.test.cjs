const test=require('node:test')
const assert=require('node:assert/strict')
const {deliver}=require('./reminders.cjs')
test('Only fixed status codes can reach the pet. Resolve expired events.',()=>{
  const events=[]
  const emit=(name,payload)=>{assert.equal(name,'assistant');events.push(payload)}
  const state=deliver(emit,[],['due7','due7','refresh','access','constructor','private-data'])
  assert.deepEqual(events.map(e=>e.status),['waiting','failed','failed'])
  assert(!JSON.stringify(events).includes('private-data'))
  assert.deepEqual(deliver(emit,state,[]),[])
  assert(events.slice(3).every(e=>e.status==='cancelled'))
})
