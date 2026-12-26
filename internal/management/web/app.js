'use strict';
const byId=id=>document.getElementById(id);
const gate=byId('gate'), editor=byId('editor'), admin=byId('admin'), key=byId('key');
const statusTag=byId('status'), endpoint=byId('endpoint'), region=byId('region'), note=byId('note');
const suffix='/v0/resource/plugins/azure-translator/settings';
const api=new URL('/v0/management/azure-translator/settings',location.origin);
if(location.pathname.endsWith(suffix)) api.pathname=location.pathname.slice(0,-suffix.length)+api.pathname;
let token='', pending;
const overview=byId('overview'), manage=byId('manage');
const builtin=JSON.parse(byId('languages').textContent);
const example={model:'azure-translator',stream:false,messages:[{role:'user',content:JSON.stringify(JSON.parse(byId('payload').textContent))}]};
const requestBody=byId('requestBody');
requestBody.textContent=JSON.stringify(example,null,2);
byId('copyRequest').onclick=async()=>{
  try{await navigator.clipboard.writeText(requestBody.textContent);byId('copyNote').textContent='Request copied.'}
  catch{byId('copyNote').textContent='Select the request below to copy it.';byId('reference').querySelector('details').open=true}
};
let themeObserver;
function followTheme(){
  const root=document.documentElement;
  const dark=window.matchMedia('(prefers-color-scheme: dark)');
  const standalone=()=>{root.dataset.theme=dark.matches?'dark':'light'};
  try{
    if(parent!==window && parent.location.origin===location.origin){
      const host=parent.document.documentElement;
      const sync=()=>{
        root.dataset.theme=host.dataset.theme||'light';
        const style=parent.getComputedStyle(host);
        for(const name of ['bg-secondary','bg-primary','bg-tertiary','bg-quinary','text-primary','text-secondary',
            'border-color','border-primary','primary-color','primary-solid','primary-solid-hover','primary-contrast','error-color','success-color']){
          const value=style.getPropertyValue('--'+name).trim();
          if(/^#[a-f0-9]{3,8}$/i.test(value))root.style.setProperty('--'+name,value);
        }
      };
      sync();
      themeObserver=new MutationObserver(sync);
      themeObserver.observe(host,{attributes:true,attributeFilter:['data-theme','class']});
      return;
    }
  }catch{}
  standalone();
  dark.addEventListener('change',standalone);
}
async function send(url,method,payload,signal){
  if(!token)throw Error('Management key required');
  return fetch(url,{
    method,mode:'same-origin',credentials:'same-origin',cache:'no-store',redirect:'error',
    headers:{'Authorization':'Bearer '+token,'Content-Type':'application/json'},
    body:payload?JSON.stringify(payload):undefined,signal
  });
}
function message(text,error=false){note.textContent=text;note.dataset.error=error}
const search=byId('search'), entries=byId('entries'), refresh=byId('refresh');
const lookupNote=byId('lookupNote');
const lookupApi=new URL('languages',api);
let savedEndpoint='', rows=[], loading, sourceLabel='';
function lookupMessage(text,error=false){
  lookupNote.textContent=text;
  lookupNote.dataset.error=error;
}
function setCatalog(entries,updated){
  rows=Object.entries(entries).sort((a,b)=>a[1].name.localeCompare(b[1].name,'en'));
  rows.unshift(['auto',{name:'Auto-detect',nativeName:'Source only',dir:'ltr'}]);
  sourceLabel=updated?'Updated '+new Date(updated).toLocaleString('en'):'Built-in list';
  showLanguages();lookupMessage(sourceLabel);
}
function resetLookup(){
  loading?.abort();
  loading=undefined;
  savedEndpoint='';
  setCatalog(builtin);
  updateRefresh();
}
function showLanguages(){
  const query=search.value.trim().toLowerCase();
  const matches=rows.filter(([code,info])=>[code,info.name,info.nativeName].some(v=>v.toLowerCase().includes(query)));
  const exact=matches.findIndex(([code])=>code.toLowerCase()===query);
  if(exact>0)matches.unshift(...matches.splice(exact,1));
  byId('count').textContent=query?matches.length+' matches':(rows.length-1)+' languages';
  entries.replaceChildren();
  if(!matches.length)entries.textContent='No matches. Try another name or code.';
  for(const [code,info] of matches){
    const row=document.createElement('div'), tag=document.createElement('code');
    const label=document.createElement('div'), native=document.createElement('bdi'), copy=document.createElement('button');
    row.className='entry';row.setAttribute('role','listitem');
    tag.textContent=code;
    label.textContent=info.name;
    native.dir=info.dir; native.textContent=info.nativeName;
    label.append(native);
    copy.type='button'; copy.textContent='Copy';
    copy.setAttribute('aria-label','Copy '+code);
    copy.onclick=async()=>{
      try{await navigator.clipboard.writeText(code);lookupMessage('Copied '+code)}
      catch{lookupMessage('Select and copy the code manually.',true)}
    };
    row.append(tag,label,copy);entries.append(row);
  }
  entries.scrollTop=0;
}
function updateRefresh(){
  const changed=endpoint.value!==savedEndpoint;
  refresh.hidden=editor.hidden;
  refresh.disabled=editor.hidden||!!loading||!savedEndpoint||changed;
  byId('refreshHint').textContent=editor.hidden?'Search works offline. Unlock settings to refresh the list from Azure.':changed?'Save your endpoint change before refreshing.':
    !savedEndpoint?'The built-in list works offline. Save an endpoint to refresh it.':
    'Refresh uses the saved endpoint. No keys or search terms are sent to Azure.';
}
async function loadLanguages(manual){
  if(!token||loading||(manual&&refresh.disabled))return;
  const controller=new AbortController();
  loading=controller; updateRefresh();
  lookupMessage(manual?'Updating from Azure…':'Loading codes…');
  try{
    const response=await send(lookupApi,manual?'POST':'GET',manual?{endpoint:savedEndpoint}:undefined,controller.signal);
    if(controller.signal.aborted)return;
    if(response.status===401||response.status===403){lock();message('Unlock settings again to refresh the list.',true);return}
    if(!response.ok)throw Error();
    const data=await response.json();
    if(controller.signal.aborted)return;
    if(data.endpoint!==savedEndpoint){lookupMessage('Reopen settings to load the saved endpoint.',true);return}
    setCatalog(data.translation,data.updated);
  }catch{
    if(!controller.signal.aborted)lookupMessage(manual?'Refresh failed. The previous list is still available.':'Using the built-in list. Could not load updates.',true);
  }finally{
    if(loading===controller){loading=undefined;updateRefresh()}
  }
}
search.oninput=()=>{if(rows.length){showLanguages();if(!loading)lookupMessage(sourceLabel)}};
refresh.onclick=()=>loadLanguages(true);
endpoint.onchange=updateRefresh;
function lock(){
  pending?.abort();pending=null;
  token=''; gate.reset(); editor.reset();
  gate.hidden=editor.hidden=byId('lock').hidden=true;
  overview.hidden=false;
  byId('keyHint').textContent='';
  byId('remove').hidden=true;
  statusTag.textContent='Locked'; statusTag.dataset.ready=false;
  resetLookup();
  message('');
}
manage.onclick=()=>{
  if(pending||!editor.hidden)return;
  overview.hidden=true;gate.hidden=false;message('');admin.focus();
};
byId('cancel').onclick=()=>{lock();manage.focus()};
byId('lock').onclick=lock;
window.addEventListener('pagehide',()=>{themeObserver?.disconnect();lock()});
async function request(data){
  if(pending)return;
  const controller=new AbortController();
  pending=controller;
  document.querySelectorAll('form button').forEach(b=>b.disabled=true);
  message(data?'Saving…':'Checking access…');
  try{
    const response=await send(api,data?'PUT':'GET',data,controller.signal);
    if(controller.signal.aborted)return;
    if(response.status===401||response.status===403){
      const retry=!gate.hidden;
      lock();
      if(retry){overview.hidden=true;gate.hidden=false;admin.focus()}
      message('Access denied. Check your CLIProxyAPI management key.',true);return
    }
    if(!response.ok){
      if(editor.hidden)lock();
      message(response.status===400?'Check the region and subscription key format.':'Settings unavailable. Check the plugin and its private directory permissions.',true);
      return;
    }
    const s=await response.json();
    if(controller.signal.aborted)return;
    const reload=editor.hidden||savedEndpoint!==s.endpoint;
    overview.hidden=gate.hidden=true;editor.hidden=false;
    byId('lock').hidden=false;
    if(reload)resetLookup();
    savedEndpoint=s.endpoint;
    endpoint.value=s.endpoint;region.value=s.region;
    updateRefresh();
    if(reload&&savedEndpoint)loadLanguages(false);
    byId('remove').hidden=!s.hasKey;
    byId('keyHint').textContent=(s.hasKey?'Key saved. Leave blank to keep it or enter a replacement.':'Enter a key to enable translation.')+' The server stores the key in plaintext in a private file.';
    statusTag.textContent=s.configured?'Configured':'Paused';statusTag.dataset.ready=s.configured;
    const hint=s.configured?'Azure checks the key on the first translation.':
      s.endpoint?'Save a subscription key to start translating.':
      s.hasKey?'Select an endpoint to resume translation.':'Select an endpoint and save a key to start translating.';
    message((data?'Saved. ':'')+hint);
  }catch{
    if(!controller.signal.aborted){
      if(editor.hidden)lock();
      message(data?'Save not confirmed. Reload the panel and check the saved settings before retrying.':
        'Could not load settings. Check your connection and sign in to the access gateway again if needed.',true);
    }
  }finally{
    if(pending===controller)pending=null;
    if(editor.hidden)token='';
    document.querySelectorAll('form button').forEach(b=>b.disabled=false);
  }
}
gate.onsubmit=e=>{e.preventDefault();if(pending||gate.hidden)return;token=admin.value.trim();admin.value='';request()};
editor.onsubmit=e=>{
  e.preventDefault();
  const data={endpoint:endpoint.value,region:region.value.trim()};
  if(key.value)data.key=key.value;
  key.value='';request(data);
};
byId('remove').onclick=()=>{
  if(confirm('Remove the saved Azure key and pause translation?')){
    key.value='';request({endpoint:'',region:'',key:''});
  }
};
followTheme();
resetLookup();
if(!window.isSecureContext||!location.pathname.endsWith(suffix)||!['https:','http:'].includes(location.protocol)){
  message('Open settings over HTTPS or a trusted loopback connection to manage translation.',true);
}else{
  manage.disabled=false;
}
