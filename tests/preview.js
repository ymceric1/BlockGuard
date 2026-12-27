// Test fixture only. Excluded from the installable KernelSU module.
(() => {
  const names=['备份工具','文件管理器','终端模拟器','系统监视器','下载管理器','日志查看器','记事本','照片管理'];
  const groups=names.map((_,i)=>({uid:10120+i,packages:['org.example.'+['backup','files','terminal','monitor','downloads','logs','notes','gallery'][i]]}));
  groups.push({uid:2000,packages:['com.android.shell']});
  const policy={version:1,revision:3,enabled:true,harden:true,default:'balanced',
    targets:[['blocks','全部块设备','all','*'],['adb','模块与配置','path','/data/adb'],['selinux','SELinux 控制','path','/sys/fs/selinux'],['sysctl','内核参数','path','/proc/sys']].map(([id,name,kind,path])=>({id,name,kind,path})),
    templates:[['balanced','日常防护',2,{blocks:3}],['strict','全部拦截',3,{}],['readonly','仅读取',2,{}],['pass','不限制读写',0,{}]].map(([id,name,base,rules])=>({id,name,base,rules})),
    apps:groups.slice(0,3).map((g,i)=>({...g,template:['readonly','balanced','strict'][i],rules:i===1?{adb:3}:{}}))};
  const live={owner:10001,origin:10001,generation:4,revision:3,flags:3,targets:4,rules:4,deniedRead:12,deniedWrite:27,deniedPower:3,uptime:120,
    events:[{uid:10122,access:2,target:0,at:100,generation:4},{uid:10121,access:1,target:1,at:50,generation:4}]};
  const state={live,owner:10001,policy,writable:true,kernel:{kmi:'android14-6.1-2',release:'6.1.90-android14-2-demo'}};
  window.ksu={
    pm:()=>({getPackagesInfo:()=>JSON.stringify(names.map((appLabel,i)=>({uid:groups[i].uid,appLabel})))}),
    exec(cmd,_,callback){
      const [,action,payload]=cmd.split(' ');
      if(action==='apply'){
        const bytes=Uint8Array.from(atob(payload.replace(/-/g,'+').replace(/_/g,'/')),c=>c.charCodeAt(0));
        const req=JSON.parse(new TextDecoder().decode(bytes));
        const p=state.policy=req.policy;
        live.revision=++p.revision;
        live.generation++;
        live.flags=p.enabled?(1+(p.harden?2:0)+(req.includeRoot?4:0)):0;
        live.targets=p.enabled?p.targets.length:0;
      }
      const result=action==='apps'?{groups,complete:true}:action==='devices'?{devices:['/dev/block/by-name/boot_a','/dev/block/by-name/boot_b']}:state;
      window[callback](0,JSON.stringify(result),'');
    }
  };
})();
