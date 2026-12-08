import './style.css';

import * as App from '../wailsjs/go/main/App';
import {EventsOn} from '../wailsjs/runtime/runtime';

const $ = (id) => document.getElementById(id);

const els = {
    version: $('version'),
    refresh: $('btn-refresh'),
    info: $('btn-config'),
    dialog: $('info-dialog'),
    infoClose: $('info-close'),
    infoBody: $('info-body'),

    dot: $('device-dot'),
    title: $('device-title'),
    battery: $('st-battery'),
    free: $('st-free'),
    clock: $('st-clock'),
    wifi: $('st-wifi'),
    fw: $('st-fw'),
    count: $('st-count'),
    syncMsg: $('sync-msg'),

    btnSync: $('btn-sync'),
    btnDry: $('btn-dryrun'),

    tabs: document.querySelectorAll('.tab'),
    panelPen: $('panel-pen'),
    panelLocal: $('panel-local'),
    panelLog: $('panel-log'),

    penEmpty: $('pen-empty'),
    penEmptyText: $('pen-empty-text'),
    penTable: $('pen-table'),
    penBody: $('pen-body'),

    localEmpty: $('local-empty'),
    localEmptyText: $('local-empty-text'),
    localTable: $('local-table'),
    localBody: $('local-body'),

    logBox: $('log-box'),
    foot: $('foot-hint'),
};

// 记录已经下载到本地的路径（recordID -> {wav, mp3}）
const localPaths = new Map();

/* ---------- 格式化 ---------- */

function fmtTime(v) {
    if (v == null) return '';
    let d;
    if (typeof v === 'string' || typeof v === 'number') {
        d = new Date(v);
    } else if (typeof v === 'object' && v.second !== undefined) {
        d = new Date(v.second * 1000 + Math.floor((v.nano || 0) / 1e6));
    } else {
        d = new Date(v);
    }
    if (isNaN(d.getTime())) return '';
    const p = (n) => String(n).padStart(2, '0');
    return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}`;
}

function fmtDur(sec) {
    if (sec == null || isNaN(sec)) return '—';
    const s = Math.round(sec);
    const h = Math.floor(s / 3600);
    const m = Math.floor((s % 3600) / 60);
    const ss = s % 60;
    const p = (n) => String(n).padStart(2, '0');
    return h > 0 ? `${h}:${p(m)}:${p(ss)}` : `${m}:${p(ss)}`;
}

function fmtBytes(b) {
    if (b == null || isNaN(b)) return '—';
    if (b < 1024) return b + ' B';
    if (b < 1024 * 1024) return (b / 1024).toFixed(1) + ' KB';
    if (b < 1024 * 1024 * 1024) return (b / (1024 * 1024)).toFixed(1) + ' MB';
    return (b / (1024 * 1024 * 1024)).toFixed(1) + ' GB';
}

function typeName(t) {
    if (!t) return '录音';
    if (t === 'memo' || t === '备忘') return '备忘';
    if (t === 'call' || t === '电话') return '电话';
    if (t === 'meeting' || t === '会议') return '会议';
    return t;
}

function esc(s) {
    return String(s ?? '').replace(/[&<>"']/g, (c) => ({
        '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;',
    }[c]));
}

function stat(text) {
    return `<span class="chip">${esc(text)}</span>`;
}

/* ---------- 界面渲染 ---------- */

function setConnected(ok, detail) {
    els.dot.className = 'status-dot ' + (ok ? 'on' : 'off');
    els.title.textContent = ok ? '搜狗 E1 已连接' : (detail || '未连接');
    if (!ok) {
        for (const id of ['battery', 'free', 'clock', 'wifi', 'fw', 'count']) {
            els[id].textContent = '—';
        }
    }
}

function renderDevice(st) {
    if (!st || !st.device) return;
    const d = st.device;
    setConnected(true, `${d.model || '搜狗E1'} · ${d.serial}`);
    els.battery.textContent = d.battery != null ? `${d.battery}% ${d.charging ? '充电中' : ''}` : '未知电量';
    els.free.textContent = fmtBytes(d.freeBytes) + ' 可用';
    els.clock.textContent = clockName(d.clock);
    els.wifi.textContent = d.ssid || '未连WiFi';
    els.fw.textContent = d.firmware || '—';
    els.count.textContent = st.recordingCount != null
        ? `已同步 ${st.recordingCount} 条`
        : (d.uploader ? '接通' : '通');
}

function clockName(c) {
    switch (c) {
        case 'synced': return '时钟已同步';
        case 'rtc_ok': return '时钟正常';
        case 'estimated': return '时间估计';
        default: return '时钟未知';
    }
}

function buildPenRow(r) {
    const title = r.title || '未命名';
    const id = r.id || (r.recordId + '');
    if (localPaths.has(id)) return buildPenRowDone(r, id);
    return ` <tr>
        <td class="c-title"><div class="tit">${esc(title)}</div><div class="sub">${fmtTime(r.created)}</div></td>
        <td class="c-dur">${fmtDur(r.durationSec)}</td>
        <td class="c-type">${typeName(r.type)}</td>
        <td class="c-ops">
            <button class="btn small primary" data-act="download" data-id="${esc(id)}">下载</button>
        </td>
    </tr>`;
}

function buildPenRowDone(r, id) {
    const title = r.title || '未命名';
    const p = localPaths.get(id) || {};
    return ` <tr>
        <td class="c-title"><div class="tit">${esc(title)}</div><div class="sub">${fmtTime(r.created)}</div></td>
        <td class="c-dur">${fmtDur(r.durationSec)}</td>
        <td class="c-type">${typeName(r.type)}</td>
        <td class="c-ops">
            <button class="btn small" data-act="play" data-path="${esc(p.wav || '')}">播放</button>
            <button class="btn small ghost" data-act="reveal" data-path="${esc(p.wav || '')}">所在目录</button>
        </td>
    </tr>`;
}

function renderPen(recs) {
    if (!recs || recs.length === 0) {
        els.penEmpty.hidden = false;
        els.penEmptyText.textContent = '录音笔上没有发现录音';
        els.penTable.hidden = true;
        els.penBody.innerHTML = '';
        return;
    }
    els.penEmpty.hidden = true;
    els.penTable.hidden = false;
    els.penBody.innerHTML = recs.map(buildPenRow).join('');
}

function renderLocal(recs) {
    const rows = (recs || []).filter((r) => r.localPath);
    if (rows.length === 0) {
        els.localEmpty.hidden = false;
        els.localEmptyText.textContent = '还没有下载过录音';
        els.localTable.hidden = true;
        els.localBody.innerHTML = '';
        return;
    }
    els.localEmpty.hidden = true;
    els.localTable.hidden = false;
    els.localBody.innerHTML = rows.map((r) => {
        const st = r.status === 'copied' ? '已下载' : (r.status === 'failed' ? '失败' : '等待中');
        const cls = r.status === 'copied' ? 'ok' : (r.status === 'failed' ? 'bad' : 'wait');
        return ` <tr>
            <td class="c-title"><div class="tit">${esc(r.title || '未命名')}</div><div class="sub">${fmtTime(r.created)}</div></td>
            <td class="c-dur">${fmtDur(r.durationSec)}</td>
            <td class="c-state"><span class="chip ${cls}">${esc(st)}</span></td>
            <td class="c-ops">
                <button class="btn small" data-act="play" data-path="${esc(r.localPath)}">播放</button>
                <button class="btn small ghost" data-act="reveal" data-path="${esc(r.localPath)}">所在目录</button>
            </td>
        </tr>`;
    }).join('');
}

function addLog(kind, text) {
    const pre = document.createElement('div');
    pre.className = 'log-line ' + kind;
    pre.textContent = text;
    els.logBox.appendChild(pre);
    while (els.logBox.childNodes.length > 200) els.logBox.removeChild(els.logBox.firstChild);
    els.logBox.scrollTop = els.logBox.scrollHeight;
}

function syncMsg(text, isErr) {
    if (!text) {
        els.syncMsg.hidden = true;
        els.syncMsg.textContent = '';
        return;
    }
    els.syncMsg.hidden = false;
    els.syncMsg.textContent = text;
    els.syncMsg.classList.toggle('error', !!isErr);
}

/* ---------- 数据加载 ---------- */

// Go 的 omitempty 会让空切片不出现在 JSON 里，取长度前统一兜底
const arr = (v) => (Array.isArray(v) ? v : []);

function summaryText(sum, dryRun) {
    const parts = [];
    if (dryRun) {
        parts.push(`将复制 ${sum.copied + sum.added} 条`);
    } else {
        parts.push(`新增 ${sum.added} 条，复制 ${sum.copied} 条`);
    }
    if (sum.before) parts.push(`跳过 ${sum.before} 条历史录音（可逐条点「下载」取回）`);
    if (sum.stillRecording) parts.push(`${sum.stillRecording} 条仍在录制`);
    if (sum.tooShort) parts.push(`${sum.tooShort} 条过短`);
    const failed = arr(sum.failed);
    if (failed.length) parts.push(`失败 ${failed.length} 条`);
    return (dryRun ? '试运行完成：' : '同步完成：') + parts.join('，');
}

async function loadAll() {
    let st = null, recs = null, locals = null;
    try { st = await App.Status(); } catch (err) { console.error('Status', err); }
    try { recs = await App.Recordings(); } catch (err) { console.error('Recordings', err); }
    try { locals = await App.LocalRecordings(); } catch (err) { console.error('LocalRecordings', err); }
    if (Array.isArray(recs)) {
        penCache.clear();
        recs.forEach((r) => penCache.set(r.id || (r.recordId + ''), r));
    }

    if (st && st.device) {
        renderDevice(st);
    } else {
        setConnected(false);
    }
    if (recs) renderPen(recs);
    if (locals) {
        locals.forEach((r) => r.localPath && localPaths.set(r.id, {wav: r.localPath}));
        renderLocal(locals);
    }
    els.foot.textContent = st && st.device
        ? `可点击「立即同步」将所有新录音下载到本机`
        : '未找到录音笔，请检查 USB 连接，然后点击「刷新」';
}

async function runSync(dryRun) {
    els.btnSync.disabled = true;
    els.btnDry.disabled = true;
    syncMsg(dryRun ? '试运行中…' : '同步中…');
    try {
        const sum = await App.Sync(dryRun);
        const text = summaryText(sum, dryRun);
        syncMsg(text, arr(sum.failed).length > 0);
        addLog('done', text);
    } catch (err) {
        syncMsg('同步失败：' + err, true);
        addLog('error', '同步失败: ' + err);
    } finally {
        els.btnSync.disabled = false;
        els.btnDry.disabled = false;
        await loadAll();
    }
}

/* ---------- 事件 ---------- */

EventsOn('sync', (e) => {
    if (!e || !e.kind) return;
    const kinds = {
        detecting: '正在探测设备…',
        listing: '正在读取录音列表…',
        copying: '正在复制录音…',
        skipped: '跳过（已存在或未完成）',
        clock: '正在校准笔端时钟…',
        done: '同步完成',
        failed: '同步失败',
    };
    let msg = kinds[e.kind] || e.kind;
    if (e.fields) {
        if (e.fields.file) msg += ' ' + e.fields.file;
        if (e.fields.count != null) msg += `（${e.fields.count}/${e.fields.total}）`;
        if (e.fields.error) msg += ' ' + e.fields.error;
    }
    addLog(e.kind, `[${fmtTime(new Date())}] ${msg}`);
    if (e.fields && e.fields.summary) {
        syncMsg(summaryText(e.fields.summary, false), e.kind === 'failed');
    }
});

/* ---------- 交互 ---------- */

els.refresh.addEventListener('click', async () => {
    syncMsg('正在刷新…');
    await loadAll();
    syncMsg('');
});

els.btnSync.addEventListener('click', () => runSync(false));
els.btnDry.addEventListener('click', () => runSync(true));

els.tabs.forEach((t) => {
    t.addEventListener('click', () => {
        els.tabs.forEach((x) => x.classList.toggle('active', x === t));
        const tab = t.dataset.tab;
        els.panelPen.hidden = tab !== 'pen';
        els.panelLocal.hidden = tab !== 'local';
        els.panelLog.hidden = tab !== 'log';
    });
});

els.info.addEventListener('click', async () => {
    try {
        const info = await App.AppInfo();
        els.infoBody.innerHTML = `
            <div class="kv"><span>版本</span><b>${esc(info.version)}</b></div>
            <div class="kv"><span>adb</span><b>${esc(info.adbPath)}</b></div>
            <div class="kv"><span>录音目录</span><b>${esc(info.audioDir)}</b></div>
            <div class="kv"><span>状态库</span><b>${esc(info.storePath)}</b></div>
            <div class="kv"><span>时区</span><b>${esc(info.timezone)}</b></div>
            <div class="kv"><span>笔端序列号</span><b>${esc(info.device || '（自动选择）')}</b></div>`;
    } catch (err) {
        els.infoBody.textContent = '读取失败：' + err;
    }
    els.dialog.showModal();
});
els.infoClose.addEventListener('click', () => els.dialog.close());
els.dialog.addEventListener('click', (e) => {
    if (e.target === els.dialog) els.dialog.close();
});

// 表格操作代理
document.addEventListener('click', async (ev) => {
    const btn = ev.target.closest('button[data-act]');
    if (!btn) return;
    const act = btn.dataset.act;

    if (act === 'download') {
        const id = btn.dataset.id;
        // 从当前渲染的记录里找回完整对象（需要设备列表数据源）
        const rec = penCache.get(id);
        if (!rec) return;
        btn.disabled = true;
        syncMsg('正在下载…');
        try {
            const res = await App.Pull(rec);
            localPaths.set(id, {wav: res.wavPath, mp3: res.mp3Path || ''});
            syncMsg('下载完成：' + (res.wavPath || ''));
            addLog('copying', '下载完成: ' + (res.wavPath || ''));
            await loadAll();
        } catch (err) {
            syncMsg('下载失败：' + err, true);
            addLog('error', '下载失败: ' + err);
        } finally {
            btn.disabled = false;
        }
        return;
    }

    if (act === 'play') {
        try { await App.OpenFile(btn.dataset.path); } catch (err) { console.error(err); }
        return;
    }
    if (act === 'reveal') {
        try { await App.Reveal(btn.dataset.path); } catch (err) { console.error(err); }
    }
});

/* ---------- 启动 ---------- */

const penCache = new Map();

async function init() {
    try {
        const info = await App.AppInfo();
        els.version.textContent = 'v' + info.version;
    } catch (err) { /* ignore */ }
    await loadAll();
}

init();