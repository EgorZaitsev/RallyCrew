import {buildPages, visiblePages, unitStarts} from "./reader-pages.mjs";

const $ = id => document.getElementById(id);
const query = new URLSearchParams(location.search);
const room = query.get("room") || "";
const storageKey = "rallycrew:" + room;
let seat = query.get("seat"), key = query.get("key");
if (!seat || !key) {
  try {
    const saved = JSON.parse(localStorage.getItem(storageKey) || "{}");
    seat = saved.seat;
    key = saved.key;
  } catch { /* Storage can be disabled. Spectators can still read. */ }
}
function remember() {
  if (seat === "b" && key) {
    try { localStorage.setItem(storageKey, JSON.stringify({seat,key})); } catch {}
  }
}
remember();

const viewKey = "rallycrew.reader.mode", nextKey = "rallycrew.reader.next", countKey = "rallycrew.reader.count";
const packKey = "rallycrew.reader.signPack", packSelect = $("signPack");
const layoutKey = "rallycrew.reader.signLayout", layoutSelect = $("signLayout");
const leadKey = "rallycrew.reader.lead";
function showLead() {
  const value = Number($("lead").value);
  $("leadOut").textContent = (value > 0 ? "+" : "") + value.toLocaleString("ru-RU") + " с";
}
let readerMode = "text";
try {
  const savedMode = localStorage.getItem(viewKey);
  if (["text","signs","hybrid"].includes(savedMode)) readerMode = savedMode;
  const saved = localStorage.getItem(nextKey);
  if (["hidden","muted","full"].includes(saved)) $("nextStyle").value = saved;
  const count = localStorage.getItem(countKey);
  if (["0","1","2","3"].includes(count)) $("commandCount").value = count;
  const pack = localStorage.getItem(packKey);
  if (Array.from(packSelect.options).some(option => option.value === pack)) packSelect.value = pack;
  if (localStorage.getItem(layoutKey) === "ribbon") layoutSelect.value = "ribbon";
  const lead = Number(localStorage.getItem(leadKey));
  if (Number.isFinite(lead)) $("lead").value = String(Math.round(lead * 2) / 2);
  showLead();
} catch { /* The controls still work when storage is disabled. */ }
function applyReaderOptions() {
  const signsVisible = readerMode === "signs";
  $("textMode").setAttribute("aria-pressed", String(readerMode === "text"));
  $("signMode").setAttribute("aria-pressed", String(signsVisible));
  $("mixedMode").setAttribute("aria-pressed", String(readerMode === "hybrid"));
  const next = document.querySelector(".next");
  next.hidden = signsVisible || $("nextStyle").value === "hidden";
  next.dataset.style = $("nextStyle").value;
  $("textCall").hidden = signsVisible;
  $("textCall").dataset.mode = readerMode;
  $("signHud").hidden = !signsVisible;
  $("signHud").dataset.style = $("nextStyle").value;
  $("signHud").dataset.layout = layoutSelect.value;
  layoutSelect.closest("label").hidden = !signsVisible;
}
function setMode(mode) {
  readerMode = mode;
  try { localStorage.setItem(viewKey, mode); } catch {}
  applyReaderOptions();
  render();
}
$("textMode").onclick = () => setMode("text");
$("signMode").onclick = () => setMode("signs");
$("mixedMode").onclick = () => setMode("hybrid");
packSelect.onchange = () => {
  try { localStorage.setItem(packKey, packSelect.value); } catch {}
  render();
};
$("commandCount").onchange = () => {
  try { localStorage.setItem(countKey, $("commandCount").value); } catch {}
  render();
};
$("nextStyle").onchange = () => {
  try { localStorage.setItem(nextKey, $("nextStyle").value); } catch {}
  applyReaderOptions();
  render();
};
applyReaderOptions();

let state, socket, connected = false, retry = 300, pending = false, failedConnect = false;
let manual = null, lastBook, lastAttempt, lastCrew, noticeTimer;
let readerPages = [], pageLimit;
let finishID = "", historyVersion = 0, chartVersion = 0, results = [], plotted = [];
const statuses = {idle:"Ожидает старта", running:"На дистанции", finished:"Финиш", interrupted:"Попытка прервана", restart:"Рестарт"};
const nf = new Intl.NumberFormat("ru-RU", {maximumFractionDigits:0});
function stamp(seconds) {
  if (!Number.isFinite(seconds)) return "—";
  const ms = Math.round(Math.max(0, seconds) * 1000);
  return Math.floor(ms/60000) + ":" + String(Math.floor(ms/1000)%60).padStart(2,"0") + "," + String(ms%1000).padStart(3,"0");
}
function notify(text) {
  $("notice").textContent = text;
  $("notice").hidden = false;
  clearTimeout(noticeTimer);
  noticeTimer = setTimeout(() => { $("notice").hidden = true; }, 8000);
}
function endpoint(path, extra = {}) {
  const url = new URL(path, location.origin);
  url.searchParams.set("room", room);
  if (seat && key) {
    url.searchParams.set("seat", seat);
    url.searchParams.set("key", key);
  }
  for (const [k,v] of Object.entries(extra)) url.searchParams.set(k,v);
  return url;
}
async function request(path, init, extra) {
  const res = await fetch(endpoint(path, extra), init);
  const text = await res.text();
  if (!res.ok) {
    let message = text;
    try { message = JSON.parse(text).error || text; } catch {}
    throw new Error(message.trim() || ("Ошибка HTTP " + res.status));
  }
  return text;
}
function json(body) {
  return {method:"POST", headers:{"Content-Type":"application/json"}, body:JSON.stringify(body)};
}
function act(action, extra = {}) {
  return request("/api/action", json({action, attempt:state?.attempt?.id || "", ...extra}));
}
async function execute(work) {
  if (pending) return;
  pending = true;
  render();
  try { await work(); }
  catch (err) { notify(err.message); }
  finally { pending = false; render(); }
}
function connect() {
  const url = endpoint("/ws", {heartbeat:"1"});
  url.protocol = location.protocol === "https:" ? "wss:" : "ws:";
  const opened = new WebSocket(url);
  socket = opened;
  let watchdog;
  let lastAck = -Infinity;
  function reconnect() {
    clearTimeout(watchdog);
    if (socket !== opened) return;
    socket = null;
    connected = false;
    failedConnect = true;
    render();
    opened.close();
    setTimeout(connect, retry);
    retry = Math.min(5000, retry * 2);
  }
  function watch() {
    clearTimeout(watchdog);
    watchdog = setTimeout(reconnect, 4000);
  }
  watch();
  opened.onmessage = event => {
    if (socket !== opened) return;
    try {
      const snapshot = JSON.parse(event.data);
      if (!snapshot.members) return;
      const now = performance.now();
      if (snapshot.heartbeat && now - lastAck >= 1000) {
        opened.send("seen");
        lastAck = now;
      }
      watch();
      state = snapshot;
      connected = true;
      failedConnect = false;
      retry = 300;
      render();
    } catch { notify("Не удалось прочитать состояние комнаты."); }
  };
  opened.onclose = reconnect;
}
function carIndex(groups, distance) {
  let lo = 0, hi = groups.length;
  while (lo < hi) {
    const mid = Math.floor((lo + hi) / 2);
    if (groups[mid].distance <= distance) lo = mid + 1;
    else hi = mid;
  }
  return Math.max(0, lo - 1);
}
function currentIndex() {
  if (manual !== null) return manual;
  const s = state?.attempt?.sample;
  return carIndex(readerPages, (s?.distance || 0) + (s?.speed || 0) * Number($("lead").value));
}
const viewport = $("signViewport"), rail = $("signRail");
let stripKey = "", stripIndex = -1, stripAttempt, stripBook, slide, slideTimer;
function symbolTile(token) {
  const tile = document.createElement("span"), img = new Image();
  const id = typeof token?.id === "string" && /^[a-z0-9-]+$/.test(token.id) ? token.id : "unknown";
  tile.className = token?.role === "modifier" ? "symbol modifier" : "symbol";
  tile.dataset.id = id;
  tile.setAttribute("aria-hidden", "true");
  img.alt = "";
  const base = "/signs/" + id + ".png";
  img.onerror = () => {
    const path = img.getAttribute("src");
    if (path !== base && path !== "/signs/unknown.png") img.src = base;
    else if (path !== "/signs/unknown.png") img.src = "/signs/unknown.png";
    else { img.remove(); tile.classList.add("missing"); }
  };
  img.src = packSelect.value === "rallycrew" ? base : "/signs/" + packSelect.value + "/" + id + ".png";
  tile.append(img);
  if (/^\d+(?:[.,]\d+)?$/.test(token?.value) && !id.endsWith("-" + token.value)) {
    const number = document.createElement("span");
    number.className = id === "continues" ? "distanceBadge" : "symbolValue";
    number.textContent = id === "continues" ? token.value + " м" : token.value;
    tile.append(number);
  }
  return tile;
}
function phraseTokens(group,i) {
  if (group.symbols?.[i]?.length) return group.symbols[i];
  const extras = group.extras?.[i];
  const primary = group.signs?.[i] || "unknown";
  const tokens = [{id:primary}, ...(Array.isArray(extras) ? extras : []).map(id => ({id, role:"modifier"}))];
  const metres = group.commands[i].match(/^\s*(\d+)\s*м(?:\s|[—–.,-]|$)/u);
  if (metres) {
    if (primary === "distance") tokens[0].value = metres[1];
    else tokens.unshift({id:"distance",value:metres[1]});
  }
  return tokens;
}
function commandUnits(group) {
  const starts = group.units || unitStarts(group);
  return starts.map((from,i) => {
    const commands = group.commands.slice(from,starts[i+1] ?? group.commands.length);
    const tokens = commands.flatMap((_,j) => phraseTokens(group,from+j));
    const distances = [], signs = [];
    for (const token of tokens) {
      if (token?.id === "distance" && /^\d+(?:[.,]\d+)?$/.test(token.value)) distances.push(token.value + " м");
      else signs.push(token);
    }
    const mainIndex = signs.findIndex(t => t && t.role !== "modifier");
    const [main] = signs.splice(Math.max(0,mainIndex),1);
    return {text:commands.join(" · "),main,qualifiers:signs,distance:distances.join(" · ")};
  });
}
function signGroup(group, first) {
  const row = document.createElement("div");
  row.className = "signGroup" + (first ? " active" : "");
  row.setAttribute("role","group");
  row.setAttribute("aria-label", (first ? "Текущая отметка, " : "Следующая отметка, ") + nf.format(group.distance) + " м");
  for (const unit of commandUnits(group)) {
    const card = document.createElement("div");
    card.className = "signUnit";
    card.setAttribute("role","img");
    card.setAttribute("aria-label",unit.text);
    const main = unit.main ? symbolTile(unit.main) : document.createElement("span");
    if (!unit.main) main.className = "symbol distanceOnly";
    main.classList.add("unitMain");
    if (unit.distance) {
      const badge = document.createElement("span");
      badge.className = "distanceBadge";
      badge.textContent = unit.distance;
      main.append(badge);
    }
    card.append(main);
    if (unit.qualifiers.length) {
      const strip = document.createElement("span");
      strip.className = "qualifiers";
      // Fill rows in spoken order. Long calls extend sideways, retaining every sign.
      strip.style.setProperty("--columns",String(Math.ceil(unit.qualifiers.length/2)));
      for (const token of unit.qualifiers) {
        const tile = symbolTile(token);
        tile.classList.add("modifier");
        strip.append(tile);
      }
      card.append(strip);
    }
    row.append(card);
  }
  const anchor = row.querySelector(".unitMain:not(.modifier):not(.distanceOnly)") || row.querySelector(".unitMain");
  if (anchor) {
    anchor.classList.add("anchor");
    anchor.parentElement.classList.add("focusedUnit");
  }
  return row;
}
function centerTile(tile) {
  if (tile) viewport.scrollLeft = tile.offsetLeft + tile.offsetWidth/2 - viewport.clientWidth/2;
}
layoutSelect.onchange = () => {
  try { localStorage.setItem(layoutKey, layoutSelect.value); } catch {}
  finishSlide();
  // Keep the sign the reader has scrolled to in place as the row changes shape.
  const middle = viewport.scrollLeft + viewport.clientWidth/2;
  let nearest, distance = Infinity;
  for (const tile of rail.querySelectorAll(".symbol")) {
    const gap = Math.abs(tile.offsetLeft + tile.offsetWidth/2 - middle);
    if (gap < distance) { nearest = tile; distance = gap; }
  }
  const before = nearest && nearest.offsetLeft + nearest.offsetWidth/2;
  $("signHud").dataset.layout = layoutSelect.value;
  if (nearest) viewport.scrollLeft += nearest.offsetLeft + nearest.offsetWidth/2 - before;
};
function finishSlide() {
  if (!slide) return;
  clearTimeout(slideTimer);
  slide.cancel();
  slide = null;
  rail.querySelector(".departing")?.remove();
  centerTile(rail.querySelector(".active .anchor"));
}
function renderStrip(shown, idx) {
  const key = JSON.stringify([idx, shown, lastAttempt, packSelect.value]);
  if (key === stripKey) return;
  const outgoing = rail.querySelector(".active"), oldAnchor = outgoing?.querySelector(".anchor");
  const oldX = oldAnchor?.getBoundingClientRect().left;
  const advance = oldAnchor && idx > stripIndex && stripBook === readerPages && stripAttempt === lastAttempt
    && !matchMedia("(prefers-reduced-motion: reduce)").matches;
  finishSlide();
  stripKey = key; stripIndex = idx; stripAttempt = lastAttempt; stripBook = readerPages;
  rail.replaceChildren(...shown.map((g,i) => signGroup(g,i === 0)));
  if (advance) {
    rail.querySelector(".active")?.classList.add("arriving");
    outgoing.className = "signGroup departing";
    outgoing.setAttribute("aria-hidden","true");
    rail.prepend(outgoing);
  }
  centerTile(rail.querySelector(".active .anchor"));
  if (advance) {
    const dx = Math.min(viewport.clientWidth * 1.3, Math.max(0,oldX - oldAnchor.getBoundingClientRect().left));
    slide = rail.animate([{transform:"translateX(" + dx + "px)"},{transform:"translateX(0)"}],
      {duration:360, easing:"cubic-bezier(.22,.72,.24,1)"});
    slideTimer = setTimeout(finishSlide,360);
  }
}
for (const event of ["pointerdown","wheel","keydown"]) viewport.addEventListener(event,finishSlide,{passive:true});
let stripWidth = 0;
new ResizeObserver(() => {
  if (readerMode !== "signs" || stripWidth === viewport.clientWidth) return;
  stripWidth = viewport.clientWidth;
  finishSlide();
  centerTile(rail.querySelector(".active .anchor"));
}).observe(viewport);
const phraseKeys = new WeakMap();
function renderWords(target, group) {
  const key = JSON.stringify([readerMode,group,packSelect.value]);
  if (phraseKeys.get(target) === key) return;
  phraseKeys.set(target,key);
  if (readerMode !== "hybrid" || !group) {
    target.textContent = group ? group.commands.join("\n") : "Стенограмма не загружена";
    return;
  }
  const rows = commandUnits(group).map(unit => {
    const row = document.createElement("span"), words = document.createElement("span");
    row.className = "hybridPhrase";
    words.textContent = unit.text;
    row.append(symbolTile(unit.main || {id:"distance"}),words);
    return row;
  });
  target.replaceChildren(...rows);
}
function renderReader(sample) {
  const idx = currentIndex();
  const shown = visiblePages(readerPages,idx,pageLimit,$("nextStyle").value !== "hidden");
  const current = shown[0];
  $("at").textContent = current ? nf.format(current.distance) + " м" : "";
  const call = $("current");
  renderWords(call,current);
  call.classList.toggle("phrases", (current?.commands.length || 0) > 1);
  $("follow").textContent = manual === null ? "У машины" : "Ручное листание";
  const gap = current && sample ? current.distance - sample.distance : null;
  $("gap").textContent = gap === null ? "" : Math.abs(gap) < 0.5 ? "На отметке" :
    gap > 0 ? nf.format(gap) + " м до отметки" : "Отметка пройдена · " + nf.format(-gap) + " м";
  document.querySelectorAll(".next li").forEach((li,i) => {
    const group = shown[i+1];
    li.hidden = !group;
    if (group) {
      li.children[0].textContent = nf.format(group.distance) + " м";
      renderWords(li.children[1],group);
    }
  });
  if (readerMode === "signs") renderStrip(shown,idx);
  else { finishSlide(); stripKey = ""; stripIndex = -1; }
  $("prev").disabled = !current || idx <= 0;
  $("next").disabled = !current || idx >= readerPages.length - 1;
  $("auto").disabled = manual === null;
}
function renderCrew(members) {
  const signature = JSON.stringify([members,seat,state.pilot,state.sourceErrors]);
  if (signature === lastCrew) return;
  lastCrew = signature;
  $("crew").replaceChildren();
  for (const id of ["a","b"]) {
    const member = members[id] || {};
    const card = document.createElement("div"), head = document.createElement("div");
    const name = document.createElement("b"), role = document.createElement("span"), detail = document.createElement("small");
    card.className = "member";
    head.className = "memberHead";
    name.textContent = (member.name || "Свободное место") + (seat === id ? " · вы" : "");
    role.textContent = state.pilot === id ? "Пилот" : "Штурман";
    detail.textContent = [member.online ? "В комнате" : "Вне комнаты", member.sender ? "EXE подключён" : "Нет EXE", member.signal ? "Есть данные" : "Нет данных"].join(" · ");
    head.append(name,role);
    card.append(head,detail);
    if (state.sourceErrors?.[id]) {
      const error = document.createElement("small");
      error.className = "sourceError";
      error.textContent = "Источник телеметрии: " + state.sourceErrors[id];
      card.append(error);
    }
    $("crew").append(card);
  }
}
function render() {
  $("network").textContent = connected ? "● В комнате" : state ? "Связь потеряна · переподключение…" : failedConnect ? "Комната недоступна · проверьте ссылку и сеть" : "Подключение…";
  $("network").dataset.ok = String(connected);
  if (!state) return;
  const members = state.members || {}, attempt = state.attempt || {}, s = attempt.sample;
  const groups = state.groups || [];
  const book = JSON.stringify([state.route,state.direction,groups]);
  if (lastBook !== book || lastAttempt !== attempt.id) manual = null;
  const limit = Number($("commandCount").value);
  if (lastBook !== book || pageLimit !== limit) {
    const position = manual === null ? null : readerPages[manual]?.distance;
    readerPages = buildPages(groups,limit);
    pageLimit = limit;
    if (position != null) manual = carIndex(readerPages,position);
  }
  lastBook = book;
  lastAttempt = attempt.id;
  const available = connected && !pending;
  const running = attempt.status === "running", pilot = state.pilot === seat;
  $("mode").textContent = state.demo ? "Демо" : "Комната";
  $("route").textContent = state.route || "Спецучасток";
  $("direction").textContent = state.direction || "";
  $("distance").textContent = s ? nf.format(s.distance) : "—";
  $("speed").textContent = s ? nf.format(s.speed * 3.6) : "—";
  $("elapsed").textContent = stamp(s?.time);
  if ($("finishDialog").open && attempt.id === finishID) {
    $("rawResult").textContent = "Время телеметрии · " + stamp(s?.time);
  }
  $("attemptStatus").textContent = (attempt.paused ? "Пауза · время СУ остановилось" : statuses[attempt.status] || "Ожидает старта") +
    (running && !members[state.pilot]?.signal ? " · Ожидаем телеметрию, позиция сохранена" : "");
  renderReader(s);
  renderCrew(members);
  $("invite").disabled = !state.invite;
  $("personal").hidden = !(seat === "b" && key);
  $("identify").textContent = seat ? "Сменить имя" : "Занять место";
  $("identify").disabled = !available;
  $("name").placeholder = members[seat]?.name || "Имя участника";
  $("start").disabled = !available || !pilot || running || !members[seat]?.sender || !groups.length;
  for (const id of ["finish","abort","restart"]) $(id).disabled = !available || !pilot || !running;
  $("abort").disabled = !available || !(pilot || seat === "a") || !running;
  $("restart").hidden = !state.demo;
  const nextPilot = state.pilot === "a" ? "b" : "a";
  const votes = state.swap || {};
  $("swap").disabled = !available || !seat || running || !!votes[seat] || !members[nextPilot]?.sender;
  $("swap").textContent = votes[seat === "a" ? "b" : "a"] ? "Подтвердить смену ролей" : "Предложить смену ролей";
  $("swapStatus").textContent = seat && votes[seat] ? "Ожидаем подтверждения напарника." : "";
  $("bookBox").hidden = seat !== "a";
  $("book").querySelector("button").disabled = running || !available;
}
function step(n) {
  const idx = currentIndex() + n;
  if (idx >= 0 && idx < readerPages.length) { manual = idx; render(); }
}
$("prev").onclick = () => step(-1);
$("next").onclick = () => step(1);
$("auto").onclick = () => { manual = null; render(); };
$("lead").oninput = () => {
  showLead();
  try { localStorage.setItem(leadKey, $("lead").value); } catch {}
  render();
};
document.addEventListener("keydown", event => {
  if ($("live").hidden || $("finishDialog").open || event.target.closest("input,textarea,select,button,summary,#signViewport")) return;
  if (event.key === "ArrowRight" || event.key === "ArrowLeft") {
    event.preventDefault();
    step(event.key === "ArrowRight" ? 1 : -1);
  }
});
$("identity").onsubmit = event => {
  event.preventDefault();
  const name = $("name").value.trim();
  if (!name) return;
  execute(async () => {
    if (seat) await act("name", {name});
    else {
      const joined = JSON.parse(await request("/api/join", json({name})));
      seat = joined.seat; key = joined.key;
      remember();
      const previous = socket;
      socket = null;
      previous?.close();
      connected = false;
      connect();
    }
    $("name").value = "";
  });
};
async function copyLink(personal) {
  const url = new URL(state.invite || location.href,location.href);
  url.searchParams.delete("key");
  url.searchParams.delete("seat");
  if (personal) {
    url.searchParams.set("seat",seat);
    url.searchParams.set("key",key);
  }
  try {
    if (!navigator.clipboard) throw new Error();
    await navigator.clipboard.writeText(url.href);
  } catch {
    // HTTP on a VPN address may lack the async clipboard API.
    window.prompt("Скопируйте ссылку",url.href);
    return;
  }
  notify(personal ? "Личная ссылка скопирована. Вставьте её в своём EXE." : "Приглашение скопировано.");
}
$("invite").onclick = () => copyLink(false);
$("personal").onclick = () => copyLink(true);
$("swap").onclick = () => execute(() => act("swap",{pilot:state.pilot}));
$("start").onclick = () => execute(() => act("start"));
$("restart").onclick = () => execute(() => act("restart"));
$("abort").onclick = () => {
  if (confirm("Прервать эту попытку? Она останется в истории без финиша.")) execute(() => act("abort"));
};
$("finish").onclick = () => {
  finishID = state.attempt.id;
  $("rawResult").textContent = "Время телеметрии · " + stamp(state.attempt.sample?.time);
  $("result").value = "";
  $("finishDialog").showModal();
};
$("cancel").onclick = () => $("finishDialog").close();
$("finishForm").onsubmit = event => {
  event.preventDefault();
  execute(async () => {
    const extra = {attempt:finishID};
    if ($("result").value) extra.result = $("result").valueAsNumber;
    await act("finish",extra);
    $("finishDialog").close();
    showHistory();
  });
};
$("book").onsubmit = event => {
  event.preventDefault();
  execute(async () => {
    const file = $("file").files[0];
    await request("/api/book", {method:"POST",headers:{"Content-Type":"application/octet-stream"},body:file},
      {track:$("track").value.trim(),direction:$("way").value.trim()});
    $("bookBox").open = false;
    notify("Стенограмма загружена.");
  });
};
function tab(history) {
  $("history").hidden = !history;
  $("live").hidden = history;
  $("historyTab").setAttribute("aria-pressed",String(history));
  $("liveTab").setAttribute("aria-pressed",String(!history));
}
function labelRun(r) {
  return [r.pilotName || r.pilot, stamp(r.time), r.route, r.direction, r.id.slice(-6)].join(" · ");
}
function fillSelect(select, runs, prompt) {
  const prior = select.value;
  select.replaceChildren();
  if (prompt) select.add(new Option(prompt,""));
  for (const run of runs) select.add(new Option(labelRun(run),run.id));
  if (runs.some(r => r.id === prior)) select.value = prior;
}
function drawChart() {
  const canvas = $("chart");
  if (!$("history").offsetWidth || !canvas.offsetWidth) return;
  const w = canvas.clientWidth, h = canvas.clientHeight, dpi = window.devicePixelRatio || 1;
  canvas.width = Math.round(w*dpi);
  canvas.height = Math.round(h*dpi);
  const ctx = canvas.getContext("2d");
  ctx.scale(dpi,dpi);
  const left = 43, top = 32, bottom = h-35, right = w-10;
  let maxX = 1, maxY = 10;
  for (const r of plotted) for (const p of r.points || []) {
    maxX = Math.max(maxX,p.distance);
    maxY = Math.max(maxY,p.speed * 3.6);
  }
  maxY = Math.ceil(maxY/20) * 20;
  ctx.lineWidth = 1;
  ctx.font = "12px Segoe UI, sans-serif";
  ctx.fillStyle = "#b3bcb9";
  ctx.fillText("км/ч",4,15);
  for (let i=0;i<=4;i++) {
    const y = bottom - (bottom-top)*i/4;
    ctx.strokeStyle = "#414846"; ctx.beginPath(); ctx.moveTo(left,y); ctx.lineTo(right,y); ctx.stroke();
    ctx.fillText(nf.format(maxY*i/4),4,y+4);
  }
  for (let i=0;i<=2;i++) {
    ctx.textAlign = i === 2 ? "right" : i === 1 ? "center" : "left";
    ctx.fillText(nf.format(maxX*i/2)+" м",left+(right-left)*i/2,h-8);
  }
  ctx.textAlign = "left";
  plotted.forEach((r,i) => {
    ctx.strokeStyle = i ? "#ffab73" : "#d8f56c";
    ctx.setLineDash(i ? [7,3] : []);
    ctx.lineWidth = 2.5;
    ctx.beginPath();
    (r.points || []).forEach((p,index) => {
      const x = left + Math.max(0,p.distance)/maxX*(right-left);
      const y = bottom - Math.max(0,p.speed*3.6)/maxY*(bottom-top);
      if (!index) ctx.moveTo(x,y); else ctx.lineTo(x,y);
    });
    ctx.stroke();
  });
}
async function loadGraph() {
  const version = ++chartVersion;
  const ids = [$("first").value,$("second").value].filter(Boolean);
  plotted = [];
  drawChart();
  $("chartLegend").textContent = "Загружаем отсчёты…";
  try {
    const runs = await Promise.all(ids.map(async id => JSON.parse(await request("/api/run",undefined,{id}))));
    if (version !== chartVersion) return;
    plotted = runs;
    const legend = runs.map((r,i) => (i ? "Пунктир · " : "Сплошная · ") + (r.pilotName || r.pilot) + " · " + stamp(r.time));
    if (!runs.some(r => r.points?.length)) legend.push("У этих заездов нет отсчётов скорости.");
    $("chartLegend").textContent = legend.join("   /   ");
    drawChart();
  } catch (err) {
    if (version === chartVersion) $("chartLegend").textContent = err.message;
  }
}
function selectPair() {
  const r = results.find(item => item.id === $("first").value);
  if (!r) return;
  const matches = results.filter(other => other.id !== r.id && other.route === r.route && other.direction === r.direction);
  fillSelect($("second"),matches,matches.length ? "" : "Пока нет второго финиша");
  $("second").disabled = matches.length === 0;
  loadGraph();
}
async function showHistory() {
  tab(true);
  const version = ++historyVersion;
  $("historyInfo").textContent = "Загружаем результаты…";
  try {
    const stored = JSON.parse(await request("/api/history")) || [];
    if (version !== historyVersion) return;
    const activeID = state?.attempt?.status === "running" ? state.attempt.id : "";
    const runs = stored.filter(r => !(r.status === "interrupted" && r.id === activeID));
    results = runs.filter(r => r.status === "finished");
    $("compare").hidden = !results.length;
    $("historyInfo").textContent = !runs.length ? "Пока нет сохранённых попыток." : "Сохранено попыток: " + runs.length + ". Завершено: " + results.length + ".";
    $("records").replaceChildren();
    for (const r of runs) {
      const row = document.createElement("div"), who = document.createElement("div"), time = document.createElement("strong");
      row.className = "record";
      const names = document.createElement("b"), detail = document.createElement("p");
      names.textContent = (r.pilotName || r.pilot) + " · штурман " + (r.navigatorName || r.navigator || "—");
      detail.className = "muted";
      const source = r.source === "telemetry" ? "Телеметрия" : "Время с экрана DR2 · телеметрия " + stamp(r.rawTime);
      detail.textContent = [r.route,r.direction,r.status === "finished" ? source : (statuses[r.status] || r.status)].join(" / ");
      time.textContent = r.status === "finished" ? stamp(r.time) : "—";
      who.append(names,detail); row.append(who,time); $("records").append(row);
    }
    if (results.length) { fillSelect($("first"),results); selectPair(); }
  } catch (err) { if (version === historyVersion) $("historyInfo").textContent = err.message; }
}
$("historyTab").onclick = $("refresh").onclick = showHistory;
$("liveTab").onclick = () => tab(false);
$("first").onchange = selectPair;
$("second").onchange = loadGraph;
window.addEventListener("resize",drawChart);
connect();
