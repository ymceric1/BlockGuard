// SPDX-License-Identifier: GPL-2.0-only
(() => {
  'use strict';
  const $ = (sel, el = document) => el.querySelector(sel);
  const sheet = $('#sheet'), ask = $('#ask'), content = $('#content');
  const paths = {
    refresh: 'M20 5v6h-6 M4 19v-6h6 M20 11a8 8 0 0 0-14-4 M4 13a8 8 0 0 0 14 4',
    settings: 'M4 7h6m4 0h6 M4 17h10m4 0h2 M10 4v6h4V4z M14 14v6h4v-6z',
    apps: 'M4 4h6v6H4z M14 4h6v6h-6z M4 14h6v6H4z M14 14h6v6h-6z',
    targets: 'M12 21a9 9 0 1 0 0-18 9 9 0 1 0 0 18 M12 16a4 4 0 1 0 0-8 4 4 0 1 0 0 8 M12 1v4 M12 19v4 M1 12h4 M19 12h4',
    templates: 'M12 3 2 8l10 5 10-5z M2 12l10 5 10-5 M2 16l10 5 10-5',
    logs: 'M3 12a9 9 0 1 1 2 6 M3 5v7h6 M12 7v5l4 2',
    search: 'M18 10.5a7.5 7.5 0 1 0-15 0 7.5 7.5 0 1 0 15 0 M16 16l5 5',
    filter: 'M3 6h18M6 12h12M10 18h4',
    right: 'm9 6 6 6-6 6',
    shield: 'M12 2 3 6v6q0 6 9 10 9-4 9-10V6z M8 12l3 3 5-6',
    lock: 'M7 10V7a5 5 0 0 1 10 0v3 M5 10h14v11H5z M12 14v3',
    folder: 'M3 18V6a2 2 0 0 1 2-2h5l2 3h7a2 2 0 0 1 2 2v9a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z M3 10h18',
    disk: 'M3 14 6 5h12l3 9v5H3z M3 14h18 M6 16.5h.2 M10 16.5h.2',
    plus: 'M5 12h14M12 5v14',
    close: 'M6 6l12 12M18 6 6 18',
    reset: 'M4 4v7h7 M4 11a8 8 0 1 1 2 6',
    info: 'M12 22a10 10 0 1 0 0-20 10 10 0 1 0 0 20 M12 11v5 M12 7v.1',
    terminal: 'M3 5h18v14H3z M7 9l3 3-3 3 M13 15h4',
    copy: 'M8 8h12v13H8z M4 16V3h12',
    group: 'M15 8a4 4 0 1 1-8 0 4 4 0 1 1 8 0 M3 20a8 7 0 0 1 16 0 M18 5a4 4 0 0 1 0 7 M20 15l2 4',
    checked: 'm5 12 4 4L19 6',
    edit: 'm15 5 4 4 M4 20l5-1L21 7l-4-4L5 15z',
  };
  const icon = (name, size = 20, cls = '') => `<svg class="${cls}" width="${size}" height="${size}" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="${paths[name]}"/></svg>`;
  const esc = s => String(s ?? '').replace(/[&<>"']/g, c => ({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
  const copy = v => JSON.parse(JSON.stringify(v));
  const chip = (text, mod = '') => `<span class="pill ${mod}"><span class="ellipsis">${esc(text)}</span></span>`;
  const small = (s, cls = '') => `<small class="${cls}">${esc(s)}</small>`;
  const arrow = icon('right', 18, 'end');
  const button = (act, label, cls = '', key = '') => `<button type="button" data-act="${act}" data-key="${esc(key)}" class="btn ${cls}">${label}</button>`;
  const toggle = (act, label, active, enabled = true) => `<button type="button" role="switch" aria-label="${label}" aria-checked="${active}" data-act="${act}" class="switch" ${enabled ? '' : 'disabled'}></button>`;
  const warn = (s, cls = '') => `<div class="banner ${cls}">${icon('info',18)}<span>${esc(s)}</span></div>`;
  const empty = (symbol, title, text) => `<div class="empty">${icon(symbol,30)}<h3>${esc(title)}</h3><p>${esc(text)}</p></div>`;
  const dismiss = () => sheet.close();
  const tabs = { apps: '应用权限', targets: '保护目标', templates: '权限模板', logs: '拦截记录' };
  const modes = ['不限制读写','拦截读取','拦截写入','拦截读写'];
  const labels = new Map();
  let state, groups = [], complete = true, appsError = '', tab = 'apps', query = '', onlySet = false;
  let count = 40, pending = false, seq = 0, timer, draft, resolveAsk;
  const p = () => state.policy;
  const live = () => state?.live;
  const enabled = () => Boolean(live()?.flags & 1);
  const session = () => Boolean(live()?.flags & 4);
  const linked = id => p().templates.find(t => t.id === (id || p().default));
  const lookup = uid => p().apps.find(a => a.uid === uid);
  const stale = uid => state.stale?.includes(uid);
  const key = () => 't' + Date.now().toString(36) + Math.random().toString(36).slice(2,7);
  const ctl = '/data/adb/modules/blockguard/bin/bgctl';
  const preview = document.documentElement.hasAttribute('data-preview');
  $('#preview').hidden = !preview;
  for (const b of document.querySelectorAll('header button')) b.innerHTML = icon(b.dataset.act, 22);

  function encode(data) {
    const bytes = new TextEncoder().encode(JSON.stringify(data));
    if (bytes.length > 61440) throw Error('配置超过 60 KiB，请减少规则。');
    let bin = '';
    for (const b of bytes) bin += String.fromCharCode(b);
    return btoa(bin).replace(/\+/g,'-').replace(/\//g,'_').replace(/=+$/,'');
  }

  // The only variable shell argument is unpadded base64url. No user-supplied
  // package name, template or path is ever interpolated into a command.
  function run(action, payload) {
    if (!window.ksu || typeof window.ksu.exec !== 'function') {
      throw Error('请在 KernelSU 管理器内打开模块的 WebUI。');
    }
    if (!['state','apps','apply','devices'].includes(action)) throw Error('未知操作');
    const cmd = ctl + ' ' + action + (action === 'apply' ? ' ' + encode(payload) : '');
    return new Promise((resolve, reject) => {
      const id = 'bg_result_' + (++seq);
      const clear = () => { delete window[id]; clearTimeout(limit); };
      const limit = setTimeout(() => {
        clear();
        reject(Error('管理器未响应，请刷新状态后重试。'));
      }, 18000);
      window[id] = (code, out, err) => {
        clear();
        if (Number(code) !== 0) return reject(Error(String(err || '控制程序执行失败').slice(0,600)));
        try { resolve(JSON.parse(out)); }
        catch { reject(Error('控制程序返回了无效数据。')); }
      };
      try { window.ksu.exec(cmd, '{}', id); }
      catch (e) { clear(); reject(e); }
    });
  }

  function toast(text, error = false) {
    const t = $('#toast');
    t.textContent = text;
    t.className = error ? 'warn' : '';
    t.hidden = false;
    clearTimeout(timer);
    timer = setTimeout(() => { t.hidden = true; }, 3200);
  }

  function confirmAction(title, detail, accept, danger = false) {
    return new Promise(resolve => {
      resolveAsk = resolve;
      ask.innerHTML = `<h2 id="ask-title">${esc(title)}</h2><p>${esc(detail)}</p><div class="actions">
        ${button('cancel','取消')}${button('accept',esc(accept),danger ? 'danger' : 'primary')}</div>`;
      ask.showModal();
      $('[data-act=cancel]',ask).focus();
    });
  }
  ask.addEventListener('close', () => { resolveAsk?.(ask.returnValue === 'yes'); resolveAsk = null; });
  ask.addEventListener('cancel', () => { ask.returnValue = 'no'; });

  function renderSummary() {
    const s = live();
    const text = !s ? '内核未连接' : !s.generation ? '等待绑定' :
      enabled() ? (s.revision === p().revision ? '保护已开启' : '保底保护中') : '保护已关闭';
    const backend = s ? (state.backend === 'bpf' ? 'BPF LSM' : '内置 LSM') : '仅配置';
    const total = s ? s.deniedRead + s.deniedWrite + s.deniedPower : '—';
    const stats = [['apps',p().apps.length,'独立规则'],['targets',p().targets.length,'保护目标'],['logs',total,'拦截计数']];
    const rings = [72,93,117,142,170].map(r => `<circle cx="225" cy="125" r="${r}" opacity=".19"/>`).join('');
    $('#summary').innerHTML = `<div class="hero ${enabled() ? '' : 'off'}">
      <svg class="art" viewBox="0 0 450 250" width="450" height="250" fill="none" stroke="currentColor" aria-hidden="true">
        ${rings}<g stroke-linejoin="round" stroke-linecap="round">
          <path d="M12 125h424M225 0v250M65 33l320 184M65 217 385 33" opacity=".18" stroke-dasharray="3 6"/>
          <circle cx="225" cy="125" r="82" opacity=".48" stroke-dasharray="1 7" stroke-width="2"/>
          <path d="M170 87l55-21 55 21v36c0 34-26 52-55 66-29-14-55-32-55-66Z" stroke-width="1.5" fill="currentColor" fill-opacity=".045"/>
          <path d="m225 77 45 17v29c0 27-19 42-45 55-26-13-45-28-45-55V94Z" opacity=".36"/>
          <path d="M202 112l23-10 23 10-23 10zM202 124l23 10 23-10M202 136l23 10 23-10" stroke-width="2.7"/>
          <circle cx="132" cy="125" r="3" fill="currentColor"/><circle cx="326" cy="66" r="3" fill="currentColor"/>
          <circle cx="348" cy="196" r="2" fill="currentColor"/>
        </g>
      </svg>
      <div class="hero-heading"><div class="flex">
        <h1><span class="light"></span>${text}</h1>
        <div class="sub">${backend}<span class="dot">/</span><span class="mono">${esc(state.kernel.kmi || state.kernel.release || '未知内核')}</span></div>
      </div>${toggle('power','总保护开关',enabled(),Boolean(s?.generation && state.writable && !state.corrupt))}</div>
      <div class="stats">${stats.map(([id,n,title])=>`<button data-act="tab" data-key="${id}"><strong>${n.toLocaleString()}</strong><span>${title}</span></button>`).join('')}</div>
    </div>`;
    $('#notice').innerHTML = (state.warning ? warn(state.warning) : '') +
      (state.corrupt ? button('repair','恢复默认配置','remove text') : '') +
      (state.stale?.length ? warn('已发现包名或共享 UID 变化。请移除标记为失效的规则，并重新应用。') : '') +
      (session() ? warn('当前还限制无应用来源的 root 进程，重启后此选项自动关闭。') : '');
  }

  function appName(a) {
    if (a.uid === 2000) return 'ADB Shell';
    if (a.packages.length > 1) return '共享 UID · ' + a.packages.length + ' 个应用';
    return labels.get(a.uid) || a.packages[0].split('.').pop();
  }

  function appRows() {
    const byUID = new Map(groups.map(g => [g.uid,g]));
    for (const a of p().apps) byUID.set(a.uid, a);
    const q = query.trim().toLowerCase();
    const selected = new Set(p().apps.map(a => a.uid));
    const list = [...byUID.values()].filter(a =>
      (!onlySet || selected.has(a.uid)) && (!q ||
      (appName(a) + ' ' + a.packages.join(' ') + ' ' + a.uid).toLowerCase().includes(q))
    ).sort((a,b) => Number(selected.has(b.uid)) - Number(selected.has(a.uid)) ||
      Number(b.uid===2000) - Number(a.uid===2000) || appName(a).localeCompare(appName(b),'zh-CN'));
    $('#app-list').innerHTML = list.length ? list.slice(0,count).map(a => {
      const rule = lookup(a.uid);
      const name = appName(a), user = Math.floor(a.uid/100000);
      const role = stale(a.uid) ? '已失效' : !rule ? '默认' :
        (Object.keys(rule.rules).length > 0 ? '自定义' : linked(rule.template).name);
      const av = a.uid===2000 ? icon('terminal') : a.packages.length>1 ? icon('group') : esc([...name][0].toUpperCase());
      return `<button class="row" data-act="app" data-key="${a.uid}">
        <span class="avatar a${a.uid%6}">${av}</span>
        <span class="flex"><span class="title ellipsis">${esc(name)}${user ? ' · 用户 '+user : ''}</span>
          <span class="meta"><span class="ellipsis">${esc(a.packages[0])}</span><span class="uid">UID ${a.uid}</span></span></span>
        ${chip(role,stale(a.uid)?'warn':rule?'':'muted')}${arrow}
      </button>`;
    }).join('') + (list.length>count ? `<button class="more" data-act="more">显示更多 · 剩余 ${list.length-count} 项</button>` : '') :
      empty('apps',onlySet && !q ? '尚无独立规则' : '没有找到应用',onlySet ? '切换到全部应用，点选应用后设置权限。' : '试试应用名、包名或 UID。');
    $('#filter').setAttribute('aria-pressed',String(onlySet));
  }

  function renderApps() {
    content.innerHTML = `<div class="panel">
      <button class="row" data-act="default"><span class="avatar">${icon('shield',22)}</span>
        <span class="flex"><span class="title">默认权限</span>${small('用于未单独配置的应用和 ADB Shell')}</span>
        ${chip(linked().name)}${arrow}
      </button></div>
      <div class="tools"><label class="search">${icon('search',18)}
        <input aria-label="搜索应用" id="query" type="search" autocomplete="off" placeholder="应用名、包名或 UID" value="${esc(query)}">
      </label><button id="filter" class="filter" data-act="filter">${icon('filter',17)}已配置 ${p().apps.length}</button></div>
      ${appsError ? warn(appsError) : !complete ? warn('工作资料查询不可用，当前仅列出主用户和已保存的规则。') : ''}
      <div class="panel" id="app-list"></div>
      <p class="footnote">权限按来源 UID 执行，应用调用 su 后仍沿用原规则。共享 UID 的应用合并配置。KernelSU 管理器不受限制。</p>`;
    $('#query').addEventListener('input',e=>{query=e.target.value;count=40;appRows();});
    appRows();
  }

  const titleBar = (title,desc,act,label) => `<div class="section-title">
    <div><h2>${esc(title)}</h2><p class="description">${esc(desc)}</p></div>
    ${button(act,icon('plus',17)+label,'primary')}</div>`;

  function renderTargets() {
    content.innerHTML = titleBar('保护目标','规则命中多个目标时，任一拦截都生效。','target','添加目标') +
      `<div class="panel">${p().targets.map(t => `<button class="row" data-act="target" data-key="${esc(t.id)}">
        <span class="avatar">${icon(t.kind==='path'?'folder':'disk',22)}</span>
        <span class="flex"><span class="title">${esc(t.name)}</span>${small(t.kind==='all'?'匹配所有块设备，含别名和整盘':t.path,'mono')}</span>
        ${chip(t.kind==='path'?'路径':'块设备','muted')}${arrow}</button>`).join('')}</div>
        <p class="footnote">单独的块设备按主次设备号识别。目录覆盖其子项，符号链接在应用时解析。这里定义范围，读写权限在应用或模板中调整。</p>`;
  }

  function renderTemplates() {
    content.innerHTML = titleBar('权限模板','修改模板会同步到引用它的应用。','template','新建模板') +
      `<div class="tiles">${p().templates.map(t => {
        const used = p().apps.filter(a=>a.template===t.id).length;
        const overrides = Object.keys(t.rules).length;
        return `<button class="tile" data-act="template" data-key="${esc(t.id)}">
          <span class="line"><span class="avatar">${icon('templates',22)}</span>
            <span class="flex"><h3>${esc(t.name)}</h3></span>${t.id===p().default?chip('默认'):''}</span>
          <span class="desc">${modes[t.base]}${overrides ? ' · '+overrides+' 个目标单独设置' : ' · 所有目标'}</span>
          <span class="bottom">${small(used+' 个应用直接绑定')}${icon('edit',17)}</span></button>`;
      }).join('')}</div><p class="footnote">“不限制”仅表示本模块不额外拦截，系统权限和 SELinux 仍然有效。模块自身的配置写入单独保护。</p>`;
  }

  function renderLogs() {
    const s=live();
    if (!s) {content.innerHTML=`<div class="panel">${empty('logs','无法读取记录','未连接内核后端。')}</div>`;return;}
    const stats = [['拦截读取',s.deniedRead],['拦截写入',s.deniedWrite],['增强限制',s.deniedPower]];
    content.innerHTML = `<div class="counters">${stats.map(([k,v])=>`<div class="panel counter"><strong>${v.toLocaleString()}</strong>${small(k)}</div>`).join('')}</div>
      <div class="panel">${s.events?.length ? s.events.map(e=>{
        const g = groups.find(a=>a.uid===e.uid);
        const src = e.uid===0 ? '未归属 root' : g ? appName(g) : '来源 UID '+e.uid;
        const target = e.target===32 ? '模块自身' : e.target===33 ? '敏感系统能力' :
          e.generation!==s.generation || s.revision!==p().revision ? '旧策略目标 '+(e.target+1) : p().targets[e.target]?.name || '未知目标';
        const delta = Math.max(0,s.uptime-e.at);
        const ago = delta<60 ? delta+' 秒前' : delta<3600 ? Math.floor(delta/60)+' 分钟前' : Math.floor(delta/3600)+' 小时前';
        return `<div class="row"><span class="avatar">${icon('lock')}</span><span class="flex">
          <span class="title">${esc(src)} · ${esc(target)}</span>${small('UID '+e.uid+' · '+ago)}</span>
          ${chip(e.access===4?'增强限制':modes[e.access])}</div>`;
      }).join('') : empty('shield','本次启动暂无拦截','发生拒绝时，这里会显示来源和目标。')}</div>
      <p class="footnote">仅在内核中保留最近 12 条记录。读写分别计数，一次操作可能产生多次检查。刷新可查看最新记录。</p>`;
  }

  function render() {
    renderSummary();
    $('#tabs').innerHTML = Object.entries(tabs).map(([id,label])=>
      `<button data-act="tab" data-key="${id}" ${tab===id?'aria-current="page"':''}>${icon(id,18)}${label}</button>`).join('');
    ({apps:renderApps,targets:renderTargets,templates:renderTemplates,logs:renderLogs})[tab]();
  }

  function dialog(title, html, actions, data) {
    draft = data;
    sheet.innerHTML = `<div class="d-head"><h2 id="sheet-title">${esc(title)}</h2>
      <button class="icon" data-act="dismiss" aria-label="关闭对话框">${icon('close')}</button></div>
      <div class="d-body">${html}<p id="form-error" role="alert" class="err" hidden></p></div>
      <div class="actions">${actions}</div>`;
    if (!sheet.open) sheet.showModal();
    $('.d-body',sheet).scrollTop=0;
    $('[data-act=dismiss]',sheet).focus({preventScroll:true});
  }

  function fail(message) {
    if (sheet.open) {
      const target=$('#form-error');
      target.textContent=message;
      target.hidden=false;
      target.scrollIntoView({block:'nearest'});
    } else {
      $('#notice').innerHTML = warn(message);
      $('#notice').scrollIntoView({block:'nearest'});
    }
  }

  const options = (list, value) => list.map(([id,label]) =>
    `<option value="${esc(id)}" ${id===value?'selected':''}>${esc(label)}</option>`).join('');
  const select = (id,title,list,value) => `<label class="field">${title}<select id="${id}">${options(list,value)}</select></label>`;
  const input = (id,title,hint,value,max=40) => `<label class="field">${title}<input id="${id}" autocomplete="off" maxlength="${max}" placeholder="${esc(hint)}" value="${esc(value)}"></label>`;
  const endActions = (act,label,extra='') => extra+button('dismiss','取消') + button(act,label,'primary');
  const templateList = () => p().templates.map(t=>[t.id,t.name]);

  function defaultEditor() {
    dialog('默认权限',select('tpl','选择默认模板',templateList(),p().default)+
      '<p>所有未单独配置的应用和 ADB Shell 都会使用此模板。明确绑定其他模板的应用保持不变。</p>',
      endActions('save-default','保存默认权限'),{kind:'default'});
  }

  function settingsEditor() {
    const s = live(), detail=(k,v)=>`<dl class="detail"><dt>${k}</dt><dd>${esc(v)}</dd></dl>`;
    const settings=[
      ['harden','增强限制','限制应用及其 root 脚本挂载文件系统、加载内核模块、跨进程调试和使用部分高权限能力。即使目标读写放行，此项也单独生效。'],
      ['root','同时限制无应用来源的 root','仅本次开机有效。系统服务和启动脚本也可能受影响。默认不选，应用提权后的脚本无需开启此项。'],
    ];
    const data={kind:'settings',harden:p().harden,root:session()};
    dialog('保护设置',settings.map(([id,title,text])=>`<div class="setting"><div class="flex"><h3>${title}</h3>
      <p>${text}</p></div>${toggle(id,title,data[id],id!=='root'||enabled())}</div>`).join('')+
      `<div class="panel">${detail('当前内核',state.kernel.release)}${detail('后端',s ? state.backend==='bpf'?'BPF LSM':'内置 LSM':'未连接')}
        ${detail('管理器 UID',state.owner)}${detail('请求来源',s?.origin ?? '未知')}
        ${detail('已保存版本',p().revision)}${detail('内核策略版本',s?.revision??'未知')}
        ${detail('内核已加载目标',s?.targets??0)}</div>
      <p>仅管理器可提交策略。关闭保护后读写规则和增强限制暂停，模块自身文件仍有写入保护。重启进入 KernelSU 安全模式可跳过本模块。</p>`,
      endActions('save-settings','保存设置'),data);
  }

  function targetEditor(id) {
    const original=p().targets.find(t=>t.id===id);
    const item=original || {id:key(),name:'',kind:'device',path:''};
    const data={kind:'target',original,item};
    dialog(original?'编辑目标':'添加保护目标',
      input('name','显示名称','例如 启动分区',item.name)+
      select('kind','目标类型',[['device','指定块设备'],['path','文件或目录'],['all','全部块设备']],item.kind)+
      `<div id="device-list"></div>${input('path','绝对路径','/dev/block/by-name/boot_a',item.path,384)}
      <p id="help"></p>`,
      endActions('save-target',original?'保存目标':'添加目标',original?button('remove-target','移除','remove push text'):''),data);
    async function changeKind() {
      const type=$('#kind').value, path=$('#path');
      $('#device-list').innerHTML='';
      path.parentElement.hidden=type==='all';
      if(type!==item.kind) path.value='';
      path.placeholder=type==='path'?'/data/local/example':'/dev/block/by-name/boot_a';
      $('#help').textContent=type==='all'?'匹配所有块设备。若同时配置了单个分区，任何匹配规则中的拦截都会生效。':
        type==='path'?'输入设备上已存在的完整路径。目录包含子项，目标需在开机加载策略时可访问。':
          '按当前设备的主次设备号匹配。只保护某个分区时，其所属整盘和映射设备需要另外保护。';
      if(type!=='device')return;
      try {
        const {devices}=await run('devices');
        if(!devices.length || draft!==data || $('#kind').value!=='device')return;
        $('#device-list').innerHTML=select('devices','发现的分区',[['','手动输入路径'],...devices.map(path=>[path,path.split('/').pop()])],devices.includes(path.value)?path.value:'');
        $('#devices').onchange=e=>{
          path.value=e.target.value;
          if(!$('#name').value)$('#name').value=path.value.split('/').pop();
        };
      } catch { /* Manual paths also work on devices without a by-name directory. */ }
    }
    $('#kind').onchange=changeKind;
    changeKind();
  }

  const templateMode=()=>draft.kind==='template';
  const inherit = t => templateMode() ? draft.item.base : (linked(draft.item.template).rules[t.id] ?? linked(draft.item.template).base);
  function matrix() {
    const rules=draft.item.rules;
    $('#matrix').innerHTML=`<div class="perm head"><span>保护目标</span><span>禁止读</span><span>禁止写</span><span></span></div>`+
      p().targets.map(t=>{
        const own=Object.hasOwn(rules,t.id), mask=own ? rules[t.id] : inherit(t);
        return `<div class="perm"><span class="flex"><span class="title">${esc(t.name)}</span>
          ${small(own?'单独设置':templateMode()?'使用基础权限':'跟随模板')}</span>
          ${[1,2].map(bit=>`<label class="check"><input type="checkbox" data-target="${esc(t.id)}" data-bit="${bit}"
            aria-label="${esc(t.name)} 禁止${bit===1?'读':'写'}" ${mask&bit?'checked':''}></label>`).join('')}
          <button type="button" class="icon" data-act="reset" data-key="${esc(t.id)}" ${own?'':'disabled'}
            aria-label="${esc(t.name)} 恢复继承" title="恢复继承">${icon('reset',16)}</button>
        </div>`;
      }).join('');
  }
  function setupMatrix() {
    matrix();
    $('#matrix').onchange=e=>{
      const {target,bit}=e.target.dataset;
      if(!target)return;
      const t=p().targets.find(t=>t.id===target);
      const r=draft.item.rules;
      r[target]=(r[target]??inherit(t)) ^ Number(bit);
      matrix();
      $('input[data-target="'+target+'"][data-bit="'+bit+'"]',sheet).focus({preventScroll:true});
    };
  }

  function appEditor(uid) {
    const original=lookup(uid), g=original || groups.find(a=>a.uid===uid);
    if (!g) return;
    const item=copy(original || {uid,packages:g.packages,template:'',rules:{}});
    const info=`<div><h3>${esc(appName(g))}</h3><p class="mono">${esc(g.packages.join(' · '))}</p>
      ${small('UID '+uid+' · 用户 '+Math.floor(uid/100000))}</div>`;
    if(stale(uid)) {
      dialog('应用绑定已失效',info+warn('此 UID 对应的包名或共享成员发生变化。请移除旧绑定，再为当前应用配置权限。'),
        endActions('remove-app','移除旧绑定'),{kind:'app',item,original});
      return;
    }
    dialog('应用权限',info+(g.packages.length>1?warn('共享 UID 的所有应用都会采用此规则。'):'')+
      select('tpl','使用模板',[['','跟随默认 · '+linked().name],...templateList()],item.template)+
      '<div id="matrix" class="matrix"></div><p>勾选表示拦截。单独设置优先于模板，点击右侧还原图标可重新跟随。</p>'+
      button('save-as',icon('copy',17)+'另存为新模板','text'),
      endActions('save-app','保存规则',original?button('remove-app','移除规则','remove push text'):''),
      {kind:'app',item,original});
    $('#tpl').onchange=e=>{item.template=e.target.value;matrix();};
    setupMatrix();
  }

  function templateEditor(id, fromApp) {
    const original=p().templates.find(t=>t.id===id);
    const base=fromApp ? linked(fromApp.template) : null;
    const item=copy(original || {id:key(),name:'',base:base?.base??3,rules:{...base?.rules,...fromApp?.rules}});
    const count=p().apps.filter(a=>a.template===item.id).length;
    const impactsDefault=p().default===item.id;
    dialog(original?'编辑模板':'新建模板',
      input('name','模板名称','例如 备份工具',item.name)+
      select('base','基础权限',modes.map((m,i)=>[i,m]),item.base)+
      '<div id="matrix" class="matrix"></div><p>新增目标会沿用基础权限。勾选表示拦截，还原后使用基础权限。</p>'+
      (fromApp?warn('保存后将为当前应用绑定新模板。','note'):'')+
      (impactsDefault || count?warn('将同步修改'+(impactsDefault?'使用默认权限的应用和':'')+count+' 个直接绑定的应用。'):''),
      endActions('save-template','保存模板',original?button('remove-template','删除模板','remove push text'):''),
      {kind:'template',item,original,fromApp});
    $('#base').onchange=e=>{item.base=Number(e.target.value);matrix();};
    setupMatrix();
  }

  async function save(next, root=session(), repair=false) {
    if (!state.writable) throw Error('管理器未绑定，请先重启并刷新。');
    if (state.corrupt && !repair) throw Error('请先恢复损坏的配置。');
    if (!live()) next.enabled=false;
    pending=true;
    try {
      const result=await run('apply',{generation:live()?.generation||0,policy:next,includeRoot:next.enabled && root,repair});
      state=result;
      if(sheet.open)dismiss();
      render();
      toast(!live()?'已保存离线配置':enabled()?'内核已应用策略':'配置已保存，保护已关闭');
    } finally {pending=false;}
  }

  function replace(list, item, field='id') {
    const i=list.findIndex(v=>v[field]===item[field]);
    if(i<0)list.push(item);
    else list[i]=item;
  }

  async function act(action,k,el) {
    if(action==='accept'||action==='cancel')return ask.close(action==='accept'?'yes':'no');
    if(pending)return;
    if(action==='refresh')return refresh();
    if(!state)return;
    const next=copy(p()), item=draft?.item;
    switch(action) {
      case 'tab': tab=k;render();return;
      case 'filter': onlySet=!onlySet;count=40;appRows();return;
      case 'more': count+=40;appRows();return;
      case 'power':
        if(!live())return;
        next.enabled=!enabled();
        if(await confirmAction(next.enabled?'开启保护？':'关闭保护？',next.enabled?
          '将对应用及其 root 子进程和 ADB Shell 执行读写规则。请先确认默认模板和保护范围。':
          '所有应用的目标读写限制和增强限制都会暂停，重启后保持关闭。已保存的规则将保留。',next.enabled?'开启保护':'关闭保护',!next.enabled)) await save(next,false);
        return;
      case 'repair':
        if(await confirmAction('恢复默认配置？','将覆盖损坏的配置，并关闭保护。','恢复默认',true))await save(next,false,true);
        return;
      case 'default':return defaultEditor();
      case 'settings':return settingsEditor();
      case 'app':return appEditor(Number(k));
      case 'target':return targetEditor(k);
      case 'template':return templateEditor(k);
      case 'dismiss':return dismiss();
      case 'harden':
      case 'root':
        draft[action]=!draft[action];
        el.setAttribute('aria-checked',String(draft[action]));
        return;
      case 'reset': delete item.rules[k];matrix();return;
      case 'save-as':return templateEditor('',copy(item));
      case 'save-default':next.default=$('#tpl').value;break;
      case 'save-settings':
        if(draft.root&&!session()&&!await confirmAction('限制无应用来源的 root？','这可能干扰系统服务和设备维护。仅本次开机有效。','确认限制',true))return;
        next.harden=draft.harden;
        return save(next,draft.root);
      case 'save-app':replace(next.apps,item,'uid');break;
      case 'remove-app':
        if(!await confirmAction('移除独立规则？','该 UID 将恢复使用默认模板。','移除',true))return;
        next.apps=next.apps.filter(a=>a.uid!==item.uid);
        break;
      case 'save-template':
        item.name=$('#name').value.trim();
        if(!item.name||next.templates.some(t=>t.id!==item.id && t.name===item.name))throw Error('请输入不重复的模板名称。');
        replace(next.templates,item);
        if(draft.fromApp)replace(next.apps,{...draft.fromApp,template:item.id,rules:{}},'uid');
        break;
      case 'remove-template':
        if(next.default===item.id||next.apps.some(a=>a.template===item.id))throw Error('请先更换引用此模板的默认权限或应用规则。');
        if(!await confirmAction('删除模板？',item.name,'删除',true))return;
        next.templates=next.templates.filter(t=>t.id!==item.id);
        break;
      case 'save-target': {
        const name=$('#name').value.trim(),kind=$('#kind').value;
        const path=kind==='all'?'*':$('#path').value.trim();
        if(!name || (kind!=='all' && (!path.startsWith('/') || path==='/' || path.endsWith('/') || /\/(\.{1,2})(\/|$)|\/\//.test(path))))throw Error('请填写名称和规范的绝对路径。');
        if(next.targets.some(t=>t.id!==item.id && t.path===path))throw Error('已有相同的保护目标。');
        replace(next.targets,{id:item.id,name,kind,path});
        break;
      }
      case 'remove-target':
        if(next.targets.length===1)throw Error('至少保留一个保护目标。');
        if(!await confirmAction('移除保护目标？','同步删除所有应用和模板中此目标的权限。','移除',true))return;
        next.targets=next.targets.filter(t=>t.id!==item.id);
        for(const r of [...next.apps,...next.templates])delete r.rules[item.id];
        break;
      default:return;
    }
    await save(next);
  }

  async function refresh() {
    pending=true;
    try {
      state=await run('state');
      appsError='';
      try {
        const result=await run('apps');
        groups=result.groups;
        complete=result.complete;
        labels.clear();
        const pm=window.ksu.pm?.()||window.ksu;
        if(pm.getPackagesInfo) {
          const names=[...new Set(groups.flatMap(g=>g.packages))];
          for(let i=0;i<names.length;i+=50) {
            try {
              const info=JSON.parse(pm.getPackagesInfo(JSON.stringify(names.slice(i,i+50))));
              for(const a of info)if(a.appLabel)labels.set(a.uid,a.appLabel);
            } catch {break;}
          }
        }
      } catch(e){groups=[];appsError='读取应用列表失败。'+e.message;}
      render();
    } catch(e) {
      state=null;
      $('#summary').innerHTML=`<div class="panel">${empty('info','无法连接控制程序',e.message)}</div>`;
      $('#notice').innerHTML=$('#tabs').innerHTML=content.innerHTML='';
    } finally {pending=false;}
  }
  document.addEventListener('click',e=>{
    const el=e.target.closest('button[data-act]');
    if(el&&!el.disabled)act(el.dataset.act,el.dataset.key||'',el).catch(e=>fail(e.message));
  });
  $('#summary').innerHTML=empty('shield','正在读取保护状态','');
  refresh();
})();
