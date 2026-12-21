// SPDX-License-Identifier: GPL-3.0-only

package main

const pageHTML = `<!DOCTYPE html>
<html lang="zh-CN">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>VLESS 管理</title>
<style>
  :root { --bg:#f5f7fb; --card:#fff; --line:#e2e8f0; --text:#0f172a; --muted:#64748b; --accent:#2563eb; --ok:#16a34a; --bad:#dc2626; }
  * { box-sizing: border-box; }
  body { margin:0; background:var(--bg); color:var(--text); font: 15px/1.55 -apple-system, "Segoe UI", "Microsoft YaHei", sans-serif; }
  .wrap { max-width: 860px; margin: 0 auto; padding: 20px 14px 48px; }
  header { display:flex; align-items:center; gap:10px; margin: 6px 0 16px; flex-wrap: wrap; }
  h1 { font-size: 21px; margin: 0; font-weight: 650; }
  .pill { font-size: 12px; padding: 3px 10px; border-radius: 999px; background:#e2e8f0; color:var(--muted); }
  .pill.ok { background:#dcfce7; color:#166534; }
  .pill.bad { background:#fee2e2; color:#991b1b; }
  .card { background:var(--card); border:1px solid var(--line); border-radius: 12px; padding: 16px; margin-bottom: 14px; }
  .card h2 { font-size: 15px; margin: 0 0 10px; font-weight: 650; }
  .hint { color: var(--muted); font-size: 12.5px; margin: 0 0 10px; }
  table { width: 100%; border-collapse: collapse; }
  th, td { text-align:left; padding: 7px 8px; border-bottom: 1px solid var(--line); vertical-align: middle; font-size: 14px; }
  th { color: var(--muted); font-weight: 500; font-size: 12.5px; }
  td.mono, .mono { font-family: ui-monospace, Consolas, monospace; font-size: 13px; word-break: break-all; }
  .row { display:flex; gap: 10px; flex-wrap: wrap; align-items: flex-end; }
  .field { display:flex; flex-direction: column; gap: 4px; flex: 1 1 160px; }
  .field label { font-size: 12.5px; color: var(--muted); }
  input[type=text], input[type=number] { width:100%; padding: 8px 10px; border:1px solid var(--line); border-radius: 8px; font-size: 14px; background:#fff; color:var(--text); }
  input:focus { outline: 2px solid #bfdbfe; border-color: var(--accent); }
  button { border: 0; border-radius: 8px; padding: 8px 14px; font-size: 14px; cursor: pointer; background: var(--accent); color: #fff; }
  button.ghost { background: #fff; color: var(--text); border: 1px solid var(--line); }
  button.danger { background: #fff; color: var(--bad); border: 1px solid #fecaca; }
  button.small { padding: 4px 10px; font-size: 12.5px; }
  button:disabled { opacity: .55; cursor: default; }
  .msg { min-height: 20px; margin: 0 0 12px; font-size: 13.5px; }
  .msg.ok { color: var(--ok); } .msg.err { color: var(--bad); }
  .actions { display:flex; gap: 8px; flex-wrap: wrap; }
  .copy { cursor: pointer; color: var(--accent); font-size: 12px; margin-left: 6px; user-select: none; }
  .empty { color: var(--muted); font-size: 13px; padding: 8px 0; }
  .stale-hint { color:#b45309; }
  .import-item { display:flex; gap:14px; align-items:flex-start; padding:12px 0; border-top:1px solid var(--line); }
  .import-item:first-child { border-top:0; padding-top:2px; }
  .qr { flex:0 0 148px; width:148px; height:148px; padding:4px; background:#fff; border:1px solid var(--line); border-radius:8px; display:flex; align-items:center; justify-content:center; }
  .qr svg { display:block; width:100%; height:100%; }
  .qr .empty { padding:6px; text-align:center; line-height:1.4; }
  .subhead { font-size:13.5px; font-weight:650; margin:16px 0 8px; padding-top:12px; border-top:1px solid var(--line); }
  .import-body { flex:1 1 260px; min-width:0; display:flex; flex-direction:column; gap:8px; }
  .import-name { font-weight:600; font-size:14px; }
  .import-link { background:#f8fafc; border:1px solid var(--line); border-radius:8px; padding:8px 10px; user-select:text; line-height:1.45; }
  @media (max-width: 520px) {
    .import-item { flex-direction:column; }
    .qr { flex-basis:auto; width:168px; height:168px; }
  }
</style>
</head>
<body>
<div class="wrap">
  <header>
    <h1>VLESS 管理</h1>
    <span id="pill" class="pill">读取中…</span>
  </header>

  <div id="msg" class="msg"></div>

  <div class="card">
    <h2>客户端参数</h2>
    <p class="hint">客户端填写参数时使用下面的值；WebVPN 域名与内网主机 IP 可在此修改并保存，保存后立即更新所有账号与分组的二维码和导入链接。</p>
    <div class="row">
      <div class="field">
        <label for="c-vpnhost">WebVPN 域名</label>
        <input id="c-vpnhost" type="text" placeholder="webvpn.example.edu.cn" autocomplete="off">
      </div>
      <div class="field">
        <label for="c-ip">内网主机 IP</label>
        <input id="c-ip" type="text" placeholder="10.0.0.10" autocomplete="off">
      </div>
      <button id="btn-save-settings">保存</button>
    </div>
    <p class="hint" id="addr-hint" style="margin:8px 0 0"></p>
    <table style="margin-top:10px">
      <tbody>
        <tr><th style="width:130px">WS 端口</th><td class="mono" id="c-port">-</td></tr>
        <tr><th>WS 路径</th><td class="mono" id="c-path">-</td></tr>
        <tr><th>VLESS UUID</th><td class="mono" id="c-uuid">-</td></tr>
      </tbody>
    </table>
  </div>

  <div class="card">
    <h2>账号管理</h2>
    <p class="hint">页面「导入到 App」：每个账号对应一个名称、一个 UUID、一张二维码和一条导入链接，用手机扫码，或复制导入链接后在 App 内粘贴。至少保留 1 个账号，修改后点击「保存账号并重启」生效。</p>
    <div id="imports"></div>
    <div class="actions" style="margin-top:12px">
      <button class="ghost small" id="btn-add-user">+ 添加账号</button>
      <button id="btn-save-users">保存账号并重启</button>
    </div>
    <h3 class="subhead">分享全部账号</h3>
    <p class="hint">按分组格式把这批账号一次分享给 App；填写分组名称后点击生成，名称留空时使用「全部设备」。</p>
    <div class="row">
      <div class="field" style="flex:0 1 240px">
        <label for="group-name">分组名称</label>
        <input id="group-name" type="text" value="全部设备" maxlength="32" autocomplete="off">
      </div>
      <button class="ghost" id="btn-group-link">生成分组二维码</button>
    </div>
    <div id="group-result" style="margin-top:10px"></div>
  </div>

  <div class="card">
    <h2>服务端配置</h2>
    <p class="hint">修改监听端口或 WebSocket 路径后会自动重启服务；端口、路径和 UUID 变更后请重新保存或复制客户端的导入链接与二维码。</p>
    <div class="row">
      <div class="field" style="flex:0 1 150px">
        <label for="f-port">WS 端口 (1024–65535)</label>
        <input id="f-port" type="number" min="1024" max="65535">
      </div>
      <div class="field">
        <label for="f-path">WS 路径（以 / 开头）</label>
        <input id="f-path" type="text" placeholder="/tunnel">
      </div>
      <button id="btn-config">保存并重启</button>
    </div>
  </div>

  <div class="card">
    <h2>服务控制</h2>
    <div class="actions">
      <button class="ghost" id="btn-start">启动</button>
      <button class="ghost" id="btn-restart">重启</button>
      <button class="danger" id="btn-stop">停止</button>
    </div>
  </div>
</div>

<script>
let state = { running:false, port:0, path:'', users:[], addresses:[], imports:[], group_import:null, webvpn_host:'', target_ip:'' };
const $ = id => document.getElementById(id);
const msg = (text, ok) => { const m = $('msg'); m.textContent = text || ''; m.className = 'msg ' + (ok ? 'ok' : 'err'); };

// QR encoder core (byte mode, ECC level M).
// Standards: ISO/IEC 18004. Reed-Solomon and module layout follow
// Project Nayuki QR Code generator (MIT License), adapted for this page.
const QR_ECC_M = [10,16,26,18,24,16,18,22,22,26,30,22,22,24,24,28,28,26,26,26,26,28,28,28,28,28,28,28,28,28,28,28,28,28,28,28,28,28,28,28];
const QR_BLOCKS_M = [1,1,1,2,2,4,4,4,5,5,5,8,9,9,10,10,11,13,14,16,17,17,18,20,21,23,25,26,28,29,31,33,35,37,38,40,43,45,47,49];
const QR_GF_EXP = new Uint8Array(512);
const QR_GF_LOG = new Uint8Array(256);
(function () {
  let x = 1;
  for (let i = 0; i < 255; i++) {
    QR_GF_EXP[i] = x;
    QR_GF_LOG[x] = i;
    x <<= 1;
    if (x & 0x100) x ^= 0x11d;
  }
  for (let i = 255; i < 512; i++) QR_GF_EXP[i] = QR_GF_EXP[i - 255];
})();

function qrMul(a, b) {
  if (!a || !b) return 0;
  return QR_GF_EXP[QR_GF_LOG[a] + QR_GF_LOG[b]];
}

function qrRsDivisor(deg) {
  const result = new Array(deg).fill(0);
  result[deg - 1] = 1;
  let root = 1;
  for (let i = 0; i < deg; i++) {
    for (let j = 0; j < deg; j++) {
      result[j] = qrMul(result[j], root);
      if (j + 1 < deg) result[j] ^= result[j + 1];
    }
    root = qrMul(root, 2);
  }
  return result;
}

function qrRsRemainder(data, divisor) {
  const result = new Array(divisor.length).fill(0);
  for (const b of data) {
    const factor = b ^ result.shift();
    result.push(0);
    for (let i = 0; i < divisor.length; i++) result[i] ^= qrMul(divisor[i], factor);
  }
  return result;
}

function qrRawModules(ver) {
  let result = (16 * ver + 128) * ver + 64;
  if (ver >= 2) {
    const numAlign = Math.floor(ver / 7) + 2;
    result -= (25 * numAlign - 10) * numAlign - 55;
    if (ver >= 7) result -= 36;
  }
  return result;
}

function qrTotalCodewords(ver) {
  return Math.floor(qrRawModules(ver) / 8);
}

function qrDataCodewords(ver) {
  return qrTotalCodewords(ver) - QR_ECC_M[ver - 1] * QR_BLOCKS_M[ver - 1];
}

function qrAlignPositions(ver) {
  if (ver === 1) return [];
  const size = ver * 4 + 17;
  const numAlign = Math.floor(ver / 7) + 2;
  const step = ver === 32 ? 26 : Math.ceil((size - 13) / (numAlign * 2 - 2)) * 2;
  const result = [6];
  for (let pos = size - 7; result.length < numAlign; pos -= step) result.splice(1, 0, pos);
  return result;
}

function qrEncode(text) {
  const bytes = new TextEncoder().encode(text);
  let ver = 0;
  for (let v = 1; v <= 40; v++) {
    const cap = qrDataCodewords(v) * 8 - 4 - (v <= 9 ? 8 : 16);
    if (cap >= bytes.length * 8) { ver = v; break; }
  }
  if (!ver) throw new Error('data too long');

  const bits = [];
  const push = (val, len) => {
    for (let i = len - 1; i >= 0; i--) bits.push((val >>> i) & 1);
  };
  push(4, 4);
  push(bytes.length, ver <= 9 ? 8 : 16);
  for (const b of bytes) push(b, 8);

  const capBits = qrDataCodewords(ver) * 8;
  for (let i = 0; i < 4 && bits.length < capBits; i++) bits.push(0);
  while (bits.length % 8) bits.push(0);
  const data = [];
  for (let i = 0; i < bits.length; i += 8) {
    let v = 0;
    for (let j = 0; j < 8; j++) v = (v << 1) | bits[i + j];
    data.push(v);
  }
  for (let pad = 0xec; data.length < qrDataCodewords(ver); pad ^= 0xec ^ 0x11) data.push(pad);

  const numBlocks = QR_BLOCKS_M[ver - 1];
  const blockEcc = QR_ECC_M[ver - 1];
  const totalCw = qrTotalCodewords(ver);
  const numShortBlocks = numBlocks - (totalCw % numBlocks);
  const shortBlockLen = Math.floor(totalCw / numBlocks);
  const divisor = qrRsDivisor(blockEcc);
  const blocks = [];
  let k = 0;
  for (let i = 0; i < numBlocks; i++) {
    const datLen = shortBlockLen - blockEcc + (i < numShortBlocks ? 0 : 1);
    const dat = data.slice(k, k + datLen);
    k += datLen;
    const ecc = qrRsRemainder(dat, divisor);
    if (i < numShortBlocks) dat.push(0);
    blocks.push(dat.concat(ecc));
  }
  const codewords = [];
  for (let i = 0; i < blocks[0].length; i++) {
    for (let j = 0; j < numBlocks; j++) {
      if (i !== shortBlockLen - blockEcc || j >= numShortBlocks) codewords.push(blocks[j][i]);
    }
  }

  const size = ver * 4 + 17;
  const modules = [];
  const isFunction = [];
  for (let y = 0; y < size; y++) {
    modules.push(new Array(size).fill(false));
    isFunction.push(new Array(size).fill(false));
  }
  const setFn = (x, y, dark) => {
    if (x < 0 || y < 0 || x >= size || y >= size) return;
    modules[y][x] = dark;
    isFunction[y][x] = true;
  };

  for (let i = 0; i < size; i++) {
    setFn(6, i, i % 2 === 0);
    setFn(i, 6, i % 2 === 0);
  }
  const drawFinder = (cx, cy) => {
    for (let dy = -4; dy <= 4; dy++) {
      for (let dx = -4; dx <= 4; dx++) {
        const dist = Math.max(Math.abs(dx), Math.abs(dy));
        setFn(cx + dx, cy + dy, dist !== 2 && dist !== 4);
      }
    }
  };
  drawFinder(3, 3);
  drawFinder(size - 4, 3);
  drawFinder(3, size - 4);
  const align = qrAlignPositions(ver);
  for (let i = 0; i < align.length; i++) {
    for (let j = 0; j < align.length; j++) {
      if ((i === 0 && j === 0) || (i === 0 && j === align.length - 1) || (i === align.length - 1 && j === 0)) continue;
      for (let dy = -2; dy <= 2; dy++) {
        for (let dx = -2; dx <= 2; dx++) {
          setFn(align[j] + dx, align[i] + dy, Math.max(Math.abs(dx), Math.abs(dy)) !== 1);
        }
      }
    }
  }
  const formatBits = (mask) => {
    const dataBits = (0 << 3) | mask;
    let rem = dataBits;
    for (let i = 0; i < 10; i++) rem = (rem << 1) ^ ((rem >>> 9) * 0x537);
    return ((dataBits << 10) | rem) ^ 0x5412;
  };
  const setFormat = (mat, bitsVal) => {
    const getBit = (v, i) => ((v >>> i) & 1) !== 0;
    for (let i = 0; i <= 5; i++) mat[i][8] = getBit(bitsVal, i);
    mat[7][8] = getBit(bitsVal, 6);
    mat[8][8] = getBit(bitsVal, 7);
    mat[8][7] = getBit(bitsVal, 8);
    for (let i = 9; i < 15; i++) mat[8][14 - i] = getBit(bitsVal, i);
    for (let i = 0; i < 8; i++) mat[8][size - 1 - i] = getBit(bitsVal, i);
    for (let i = 8; i < 15; i++) mat[size - 15 + i][8] = getBit(bitsVal, i);
    mat[size - 8][8] = true;
  };
  for (let i = 0; i <= 5; i++) setFn(8, i, false);
  setFn(8, 7, false);
  setFn(8, 8, false);
  setFn(7, 8, false);
  for (let i = 9; i < 15; i++) setFn(14 - i, 8, false);
  for (let i = 0; i < 8; i++) setFn(size - 1 - i, 8, false);
  for (let i = 8; i < 15; i++) setFn(8, size - 15 + i, false);
  setFn(8, size - 8, true);
  if (ver >= 7) {
    let rem = ver;
    for (let i = 0; i < 12; i++) rem = (rem << 1) ^ ((rem >>> 11) * 0x1f25);
    const bitsVal = (ver << 12) | rem;
    for (let i = 0; i < 18; i++) {
      const bit = ((bitsVal >>> i) & 1) !== 0;
      const a = size - 11 + (i % 3);
      const b = Math.floor(i / 3);
      setFn(a, b, bit);
      setFn(b, a, bit);
    }
  }

  let idx = 0;
  for (let right = size - 1; right >= 1; right -= 2) {
    if (right === 6) right = 5;
    for (let vert = 0; vert < size; vert++) {
      for (let j = 0; j < 2; j++) {
        const x = right - j;
        const upward = ((right + 1) & 2) === 0;
        const y = upward ? size - 1 - vert : vert;
        if (!isFunction[y][x] && idx < codewords.length * 8) {
          modules[y][x] = ((codewords[idx >>> 3] >>> (7 - (idx & 7))) & 1) !== 0;
          idx++;
        }
      }
    }
  }

  const maskFn = (mask, x, y) => {
    switch (mask) {
      case 0: return (x + y) % 2 === 0;
      case 1: return y % 2 === 0;
      case 2: return x % 3 === 0;
      case 3: return (x + y) % 3 === 0;
      case 4: return (Math.floor(x / 3) + Math.floor(y / 2)) % 2 === 0;
      case 5: return ((x * y) % 2) + ((x * y) % 3) === 0;
      case 6: return (((x * y) % 2) + ((x * y) % 3)) % 2 === 0;
      default: return (((x + y) % 2) + ((x * y) % 3)) % 2 === 0;
    }
  };
  const finderAddHistory = (runLen, hist) => {
    if (hist[0] === 0) runLen += size;
    hist.pop();
    hist.unshift(runLen);
  };
  const finderCount = (hist) => {
    const n = hist[1];
    const core = n > 0 && hist[2] === n && hist[3] === n * 3 && hist[4] === n && hist[5] === n;
    return (core && hist[0] >= n * 4 && hist[6] >= n ? 1 : 0) +
      (core && hist[6] >= n * 4 && hist[0] >= n ? 1 : 0);
  };
  const finderTerminate = (color, runLen, hist) => {
    if (color) {
      finderAddHistory(runLen, hist);
      runLen = 0;
    }
    runLen += size;
    finderAddHistory(runLen, hist);
    return finderCount(hist);
  };
  const penalty = (mat) => {
    let result = 0;
    for (let y = 0; y < size; y++) {
      let color = false;
      let run = 0;
      const hist = [0, 0, 0, 0, 0, 0, 0];
      for (let x = 0; x < size; x++) {
        if (mat[y][x] === color) {
          run++;
          if (run === 5) result += 3;
          else if (run > 5) result++;
        } else {
          finderAddHistory(run, hist);
          if (!color) result += finderCount(hist) * 40;
          color = mat[y][x];
          run = 1;
        }
      }
      result += finderTerminate(color, run, hist) * 40;
    }
    for (let x = 0; x < size; x++) {
      let color = false;
      let run = 0;
      const hist = [0, 0, 0, 0, 0, 0, 0];
      for (let y = 0; y < size; y++) {
        if (mat[y][x] === color) {
          run++;
          if (run === 5) result += 3;
          else if (run > 5) result++;
        } else {
          finderAddHistory(run, hist);
          if (!color) result += finderCount(hist) * 40;
          color = mat[y][x];
          run = 1;
        }
      }
      result += finderTerminate(color, run, hist) * 40;
    }
    let dark = 0;
    for (let y = 0; y < size; y++) {
      for (let x = 0; x < size; x++) {
        if (mat[y][x]) dark++;
        if (x + 1 < size && y + 1 < size) {
          const c = mat[y][x];
          if (c === mat[y][x + 1] && c === mat[y + 1][x] && c === mat[y + 1][x + 1]) result += 3;
        }
      }
    }
    const total = size * size;
    result += Math.max(0, Math.ceil(Math.abs(dark * 20 - total * 10) / total) - 1) * 10;
    return result;
  };

  let bestPenalty = Infinity;
  let bestMatrix = null;
  for (let mask = 0; mask < 8; mask++) {
    const mat = modules.map(row => row.slice());
    for (let y = 0; y < size; y++) {
      for (let x = 0; x < size; x++) {
        if (!isFunction[y][x] && maskFn(mask, x, y)) mat[y][x] = !mat[y][x];
      }
    }
    setFormat(mat, formatBits(mask));
    const p = penalty(mat);
    if (p < bestPenalty) {
      bestPenalty = p;
      bestMatrix = mat;
    }
  }
  return { version: ver, size, modules: bestMatrix };
}

function qrSvg(text) {
  const q = qrEncode(text);
  const n = q.size;
  const border = 4;
  const dim = n + border * 2;
  let path = '';
  for (let y = 0; y < n; y++) {
    for (let x = 0; x < n; x++) {
      if (q.modules[y][x]) path += 'M' + (x + border) + ' ' + (y + border) + 'h1v1h-1z';
    }
  }
  return '<svg viewBox="0 0 ' + dim + ' ' + dim + '" shape-rendering="crispEdges" role="img" aria-label="导入二维码">' +
    '<rect width="' + dim + '" height="' + dim + '" fill="#ffffff"></rect>' +
    '<path d="' + path + '" fill="#000000"></path></svg>';
}

function uuid4() {
  if (crypto.randomUUID) return crypto.randomUUID();
  const b = crypto.getRandomValues(new Uint8Array(16));
  b[6] = (b[6] & 0x0f) | 0x40; b[8] = (b[8] & 0x3f) | 0x80;
  const h = [...b].map(x => x.toString(16).padStart(2, '0')).join('');
  return h.slice(0,8)+'-'+h.slice(8,12)+'-'+h.slice(12,16)+'-'+h.slice(16,20)+'-'+h.slice(20);
}

function esc(s) { return String(s).replace(/[&<>"']/g, c => ({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c])); }

async function api(path, body) {
  const opt = body === undefined ? {} : {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', 'X-Requested-With': 'vless-admin' },
    body: JSON.stringify(body)
  };
  const res = await fetch(path, opt);
  const data = await res.json().catch(() => ({ ok: false, error: 'HTTP ' + res.status }));
  return data;
}

let lastImportSig = null;
function findSavedImport(u) {
  if (!u) return null;
  const uuid = u.uuid || '';
  const name = u.name || '';
  const imports = state.imports || [];
  for (const imp of imports) {
    if (imp && imp.uuid === uuid && imp.name === name) return imp;
  }
  return null;
}

function importsMatchUsers() {
  const users = state.users || [];
  const imports = state.imports || [];
  if (!users.length || users.length !== imports.length) return false;
  const used = imports.map(() => false);
  for (let i = 0; i < users.length; i++) {
    const u = users[i];
    const uuid = u.uuid || '';
    const name = u.name || '';
    let found = -1;
    for (let j = 0; j < imports.length; j++) {
      if (used[j]) continue;
      const imp = imports[j];
      if (imp && imp.uuid === uuid && imp.name === name) { found = j; break; }
    }
    if (found < 0) return false;
    used[found] = true;
  }
  return true;
}

function groupImportStale() {
  const gi = state.group_import || null;
  if (!gi) return false;
  const users = state.users || [];
  if (gi.count !== users.length) return true;
  return !importsMatchUsers();
}

function importHintText(hasImports) {
  return hasImports ? '保存后更新：保存账号并重启后生成导入链接' : '保存并配置客户端参数后生成导入链接';
}

function syncImportPreview() {
  const users = state.users || [];
  const hasImports = (state.imports || []).length > 0;
  users.forEach((u, i) => {
    const imp = findSavedImport(u);
    const link = imp && imp.link ? imp.link : '';
    const qrEl = $('qr-' + i);
    if (qrEl) {
      if (link) {
        if (qrEl.dataset.link !== link) {
          try {
            qrEl.innerHTML = qrSvg(link);
            qrEl.dataset.link = link;
          } catch (err) {
            qrEl.innerHTML = '<span class="empty">二维码生成失败，请复制链接</span>';
          }
        }
      } else {
        delete qrEl.dataset.link;
        qrEl.innerHTML = '<span class="empty stale-hint">' + (hasImports ? '保存后更新' : '暂无二维码') + '</span>';
      }
    }
    const linkEl = $('link-' + i);
    if (linkEl) {
      linkEl.innerHTML = link ? esc(link) : '<span class="empty' + (hasImports ? ' stale-hint' : '') + '">' + importHintText(hasImports) + '</span>';
    }
    const btn = $('copy-import-' + i);
    if (btn) btn.disabled = !link;
  });
}

function renderImports() {
  const box = $('imports');
  const users = state.users || [];
  const imports = state.imports || [];
  const hasImports = imports.length > 0;
  const sig = JSON.stringify({ users: users, imports: imports });
  if (sig === lastImportSig) return;
  lastImportSig = sig;
  let html = '';
  if (!hasImports) {
    html += '<p class="empty">未配置 WebVPN 域名或内网主机地址（可在上方「客户端参数」中填写并保存），当前不生成二维码与导入链接。</p>';
  }
  if (!users.length) {
    html += '<p class="empty">暂无账号，请点击下方「+ 添加账号」。</p>';
  } else {
    html += users.map((u, i) => {
      const imp = findSavedImport(u);
      const link = imp && imp.link ? imp.link : '';
      const qrHint = hasImports ? '保存后更新' : '暂无二维码';
      const hint = importHintText(hasImports);
      return '<div class="import-item">' +
        '<div class="qr" id="qr-' + i + '">' + (link ? '' : '<span class="empty' + (hasImports ? ' stale-hint' : '') + '">' + qrHint + '</span>') + '</div>' +
        '<div class="import-body">' +
          '<div class="row">' +
            '<div class="field"><label for="name-' + i + '">名称</label>' +
              '<input id="name-' + i + '" type="text" data-i="' + i + '" data-k="name" value="' + esc(u.name || '') + '" maxlength="32"></div>' +
            '<div class="field"><label for="uuid-' + i + '">UUID</label>' +
              '<input id="uuid-' + i + '" class="mono" type="text" data-i="' + i + '" data-k="uuid" value="' + esc(u.uuid || '') + '" maxlength="36"></div>' +
          '</div>' +
          '<div class="actions">' +
            '<button class="ghost small" data-regen="' + i + '">重新生成 UUID</button>' +
            '<button class="ghost small" data-copy-uuid="' + i + '">复制 UUID</button>' +
            '<button class="ghost small" id="copy-import-' + i + '" data-copy="' + i + '" title="复制链接"' + (link ? '' : ' disabled') + '>复制导入链接</button>' +
            (users.length > 1 ? '<button class="danger small" data-del="' + i + '">删除</button>' : '') +
          '</div>' +
          '<div class="mono import-link" id="link-' + i + '">' + (link ? esc(link) : '<span class="empty' + (hasImports ? ' stale-hint' : '') + '">' + hint + '</span>') + '</div>' +
        '</div>' +
      '</div>';
    }).join('');
  }
  box.innerHTML = html;
  users.forEach((u, i) => {
    const imp = findSavedImport(u);
    if (!imp || !imp.link) return;
    const el = $('qr-' + i);
    if (!el) return;
    try {
      el.innerHTML = qrSvg(imp.link);
      el.dataset.link = imp.link;
    } catch (err) {
      el.innerHTML = '<span class="empty">二维码生成失败，请复制链接</span>';
    }
  });
}

let lastGroupSig = null;
function renderGroup() {
  const gi = state.group_import || null;
  const input = $('group-name');
  if (input && document.activeElement !== input) {
    input.value = (gi && gi.name) ? gi.name : '全部设备';
  }
  const box = $('group-result');
  const stale = groupImportStale();
  const sig = gi ? JSON.stringify([gi.name, gi.link, gi.count, stale]) : 'null';
  if (sig === lastGroupSig) return;
  lastGroupSig = sig;
  if (!gi || !gi.link) {
    box.innerHTML = '<p class="empty">缺少 WebVPN 域名或内网主机地址，或暂无账号，无法生成分组二维码与分组链接。</p>';
    return;
  }
  if (stale) {
    box.innerHTML = '<div class="import-item stale">' +
      '<div class="import-body">' +
        '<p class="empty stale-hint">账号有未保存修改，保存后更新：保存并重启后更新分组二维码与链接</p>' +
      '</div>' +
    '</div>';
    return;
  }
  box.innerHTML = '<div class="import-item">' +
    '<div class="qr" id="group-qr"><span class="empty">生成中…</span></div>' +
    '<div class="import-body">' +
      '<div class="import-name">' + esc(gi.name || '全部设备') + ' · 共 ' + (gi.count || 0) + ' 个账号</div>' +
      '<div class="mono import-link" id="group-link">' + esc(gi.link) + '</div>' +
      '<div class="actions"><button class="ghost small" data-copy-group="1">复制分组链接</button></div>' +
    '</div>' +
  '</div>';
  try {
    $('group-qr').innerHTML = qrSvg(gi.link);
  } catch (err) {
    $('group-qr').innerHTML = '<span class="empty">二维码生成失败（内容过长），请复制分组链接</span>';
  }
}

async function copyText(text, okMsg, selectElId, fallbackLabel) {
  let ok = false;
  try {
    if (navigator.clipboard && navigator.clipboard.writeText) {
      await navigator.clipboard.writeText(text);
      ok = true;
    }
  } catch (err) {
    ok = false;
  }
  if (!ok) {
    const ta = document.createElement('textarea');
    ta.value = text;
    ta.style.position = 'fixed';
    ta.style.opacity = '0';
    document.body.appendChild(ta);
    ta.select();
    try { ok = document.execCommand('copy'); } catch (err) { ok = false; }
    document.body.removeChild(ta);
  }
  if (ok) {
    msg(okMsg, true);
    return;
  }
  const el = selectElId ? $(selectElId) : null;
  if (el) {
    if (el.select && typeof el.select === 'function' && el.tagName === 'INPUT') {
      el.focus();
      el.select();
    } else {
      const range = document.createRange();
      range.selectNodeContents(el);
      const sel = window.getSelection();
      if (sel) { sel.removeAllRanges(); sel.addRange(range); }
    }
  }
  msg('自动复制不可用，已选中' + (fallbackLabel || '内容') + '，请手动复制', false);
}

function copyImportLink(i) {
  const u = (state.users || [])[i];
  const item = findSavedImport(u);
  if (!item || !item.link) {
    msg((state.imports || []).length ? '该账号有未保存修改，保存并重启后可复制导入链接' : '暂无可复制的导入链接', false);
    return;
  }
  copyText(item.link, '已复制 ' + (item.name || '该账号') + ' 的导入链接', 'link-' + i, '导入链接');
}

function copyUuid(i) {
  const u = (state.users || [])[i];
  if (!u || !u.uuid) { msg('暂无可复制的 UUID', false); return; }
  copyText(u.uuid, '已复制 ' + (u.name || '该账号') + ' 的 UUID', 'uuid-' + i, 'UUID');
}

function copyGroupLink() {
  const gi = state.group_import;
  if (!gi || !gi.link) { msg('暂无可复制的分组链接', false); return; }
  if (groupImportStale()) { msg('账号有未保存修改，保存并重启后可复制分组链接', false); return; }
  copyText(gi.link, '已复制分组链接', 'group-link', '分组链接');
}

function render() {
  const pill = $('pill');
  pill.textContent = state.running ? '运行中' : '已停止';
  pill.className = 'pill ' + (state.running ? 'ok' : 'bad');

  const hostEl = $('c-vpnhost');
  if (hostEl && document.activeElement !== hostEl) hostEl.value = state.webvpn_host || '';
  const ipEl = $('c-ip');
  if (ipEl && document.activeElement !== ipEl) ipEl.value = state.target_ip || '';
  const addrHint = $('addr-hint');
  if (addrHint) {
    const addrs = (state.addresses || []).map(a => a.ip + ' (' + a.iface + ')').join(' / ');
    if (state.target_ip) addrHint.textContent = '当前内网主机 IP：' + state.target_ip;
    else if (addrs) addrHint.textContent = '未设置内网主机 IP 时自动使用检测到的地址：' + addrs;
    else addrHint.textContent = '尚未检测到可用的内网主机 IPv4 地址，请填写后保存。';
  }
  $('c-port').textContent = state.port || '-';
  $('c-path').textContent = state.path || '-';
  $('c-uuid').textContent = (state.users[0] && state.users[0].uuid) || '-';

  if (document.activeElement !== $('f-port')) $('f-port').value = state.port || '';
  if (document.activeElement !== $('f-path')) $('f-path').value = state.path || '';

  renderImports();
  renderGroup();
}

async function refresh(showMsg) {
  const data = await api('/api/status');
  if (!data.ok) { msg(data.error || '读取配置失败', false); return; }
  state = data;
  render();
  if (showMsg) msg(showMsg, true);
}

document.addEventListener('input', (e) => {
  const t = e.target;
  if (t.dataset && t.dataset.i !== undefined) {
    state.users[+t.dataset.i][t.dataset.k] = t.value;
    syncImportPreview();
    renderGroup();
  }
});

document.addEventListener('click', (e) => {
  const t = e.target;
  if (!t || !t.dataset) return;
  if (t.dataset.del !== undefined) {
    const i = +t.dataset.del;
    if (state.users.length <= 1) { msg('至少保留 1 个账号', false); return; }
    state.users.splice(i, 1);
    render();
    msg('已删除账号，保存后生效', true);
    return;
  }
  if (t.dataset.regen !== undefined) {
    const u = state.users[+t.dataset.regen];
    if (!u) return;
    u.uuid = uuid4();
    render();
    msg('已重新生成 UUID，保存账号并重启后生效', true);
    return;
  }
  if (t.dataset.copyUuid !== undefined) {
    copyUuid(+t.dataset.copyUuid);
    return;
  }
  if (t.dataset.copy !== undefined) {
    copyImportLink(+t.dataset.copy);
    return;
  }
  if (t.dataset.copyGroup !== undefined) {
    copyGroupLink();
    return;
  }
});

$('btn-save-settings').onclick = async () => {
  const webvpn_host = $('c-vpnhost').value.trim();
  const target_ip = $('c-ip').value.trim();
  if (!webvpn_host) { msg('请填写 WebVPN 域名', false); return; }
  if (!target_ip) { msg('请填写内网主机 IP', false); return; }
  const d = await api('/api/settings', { webvpn_host, target_ip });
  if (d.ok) {
    state = d;
    render();
    msg('客户端参数已保存，二维码与导入链接已更新', true);
  } else {
    msg(d.error || '保存失败', false);
  }
};

$('btn-config').onclick = async () => {
  const port = parseInt($('f-port').value, 10);
  const path = $('f-path').value.trim();
  if (!port || !path) { msg('请填写端口和路径', false); return; }
  const d = await api('/api/config', { port, path });
  if (d.ok) { state = d; render(); msg('已保存并重启，监听端口 ' + d.port, true); }
  else { msg(d.error || '保存失败', false); if (d.port) { state = d; render(); } }
};

$('btn-add-user').onclick = () => {
  const names = new Set((state.users || []).map(u => (u.name || '').trim()));
  let n = (state.users || []).length + 1;
  while (names.has('user' + n)) n++;
  state.users.push({ name: 'user' + n, uuid: uuid4() });
  render();
};

$('btn-save-users').onclick = async () => {
  const users = state.users.map(u => ({ name: (u.name || '').trim(), uuid: (u.uuid || '').trim() }));
  const d = await api('/api/users', { users });
  if (d.ok) { state = d; render(); msg('账号已保存并重启', true); }
  else { msg(d.error || '保存失败', false); }
};

$('btn-group-link').onclick = async () => {
  if (groupImportStale()) {
    msg('账号有未保存修改，请先保存并重启后再生成分组二维码', false);
    return;
  }
  const name = $('group-name').value.trim();
  const d = await api('/api/status?group_name=' + encodeURIComponent(name));
  if (!d.ok) { msg(d.error || '生成分组链接失败', false); return; }
  state.group_import = d.group_import || null;
  renderGroup();
  if (!state.group_import) {
    msg('缺少 WebVPN 域名或内网主机地址，或暂无账号，无法生成分组二维码', false);
    return;
  }
  const input = $('group-name');
  if (input && document.activeElement !== input) input.value = state.group_import.name;
  msg('已生成「' + state.group_import.name + '」分组二维码与链接', true);
};

async function svc(action) {
  const d = await api('/api/service', { action });
  if (d.ok) { state = d; render(); msg('服务已' + ({start:'启动',restart:'重启',stop:'停止'}[action] || action), true); }
  else { msg(d.error || '操作失败', false); }
}
$('btn-start').onclick = () => svc('start');
$('btn-restart').onclick = () => svc('restart');
$('btn-stop').onclick = () => svc('stop');

refresh();
</script>
</body>
</html>
`
