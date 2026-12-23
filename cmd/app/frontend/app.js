'use strict';
const $ = id => document.getElementById(id);
const api = () => window.go.main.App;
const STATUS = {
  exists: 'уже перенесена', deleted: 'удалена в новой', no_transcript: 'нет переписки', unknown: 'незнакомый формат',
};
let places = [], cards = [], trial = '', chosen = new Set(), running = false, busy = false, planNo = 0;

const el = (tag, cls, text) => {
  const e = document.createElement(tag);
  if (cls) e.className = cls;
  if (text !== undefined) e.textContent = text;
  return e;
};
const date = v => {
  const d = new Date(v);
  return d.getFullYear() < 2000 ? '' : d.toLocaleString('ru-RU', { dateStyle: 'short', timeStyle: 'short' });
};
// Sessions started without a project live in a folder Claude made for them.
const folder = cwd => /[\\/]scratch-workspaces[\\/]/.test(cwd) ? 'без папки' : cwd;
const plural = (n, one, few, many) => {
  const a = n % 10, b = n % 100;
  return n + ' ' + (a === 1 && b !== 11 ? one : a >= 2 && a <= 4 && (b < 12 || b > 14) ? few : many);
};
const sessions = n => plural(n, 'сессия', 'сессии', 'сессий');

function say(text, kind = '') {
  $('message').textContent = text;
  $('message').className = 'note ' + kind;
  $('message').hidden = !text;
  if (text) $('message').scrollIntoView({ block: 'nearest' });
}

function ask(title, text, yes) {
  $('askTitle').textContent = title;
  $('askText').textContent = text;
  $('askYes').textContent = yes;
  const d = $('ask');
  d.returnValue = 'no';
  d.showModal();
  return new Promise(done => d.addEventListener('close', () => done(d.returnValue === 'yes'), { once: true }));
}

function lock() {
  const ready = cards.some(c => c.status === 'ready');
  $('go').disabled = busy || running || chosen.size === 0;
  $('trial').disabled = busy || running || !trial;
  $('all').disabled = busy || !ready;
  $('from').disabled = $('to').disabled = busy;
  for (const b of document.querySelectorAll('#cards input')) b.disabled = busy;
  for (const b of document.querySelectorAll('#runs button')) b.disabled = busy || running;
}

async function checkRunning() {
  if (busy) return;
  try { running = await api().Running(); } catch (e) { running = true; say(String(e), 'bad'); }
  $('running').hidden = !running;
  lock();
}

function info(list, path) {
  const p = places.find(x => x.path === path);
  list.replaceChildren(...(p ? p.recent : []).map(t => el('li', '', t)));
}

function drawCards() {
  const q = $('search').value.trim().toLowerCase();
  const shown = cards.filter(c => (c.title + ' ' + c.cwd).toLowerCase().includes(q));
  $('cards').replaceChildren(...shown.map(c => {
    const li = el('li'), row = el(c.status === 'ready' ? 'label' : 'div', 'row'), body = el('div');
    if (c.status === 'ready') {
      const box = el('input');
      box.type = 'checkbox';
      box.checked = chosen.has(c.name);
      box.addEventListener('change', () => { box.checked ? chosen.add(c.name) : chosen.delete(c.name); counts(); });
      row.append(box);
    }
    body.append(el('div', 'title', c.title || 'Без названия'), el('div', 'sub', date(c.lastActivity) + (c.cwd ? ' · ' + folder(c.cwd) : '')));
    row.append(body, el('span', 'tag', STATUS[c.status] || (c.archived ? 'в архиве' : c.scheduled ? 'по расписанию' : '')));
    li.append(row);
    return li;
  }));
  if (!shown.length) $('cards').append(el('li', 'none', q ? 'Ничего не найдено.' : 'Сессий нет.'));
  counts();
}

function counts() {
  const ready = cards.filter(c => c.status === 'ready').length;
  $('count').textContent = `Выбрано ${chosen.size} из ${ready}`;
  $('all').checked = ready > 0 && chosen.size === ready;
  $('all').indeterminate = chosen.size > 0 && chosen.size < ready;
  lock();
}

async function plan() {
  const from = $('from').value, to = $('to').value, no = ++planNo;
  info($('fromInfo'), from); info($('toInfo'), to);
  const a = places.find(p => p.path === from), b = places.find(p => p.path === to);
  $('orgs').hidden = from === to || a.org === b.org;
  cards = []; trial = ''; chosen = new Set();
  if (from === to) { say('Выберите две разные учётные записи.', 'warn'); drawCards(); return; }
  try {
    const r = await api().Plan(from, to);
    if (no !== planNo) return; // a later choice is already loading
    cards = r.cards; trial = r.trial;
    chosen = new Set(cards.filter(c => c.status === 'ready').map(c => c.name));
  } catch (e) { if (no === planNo) say(String(e), 'bad'); }
  drawCards();
}

function drawRuns(runs) {
  $('history').hidden = !runs.length;
  $('runs').replaceChildren(...runs.map(r => {
    const li = el('li'), row = el('div', 'row'), body = el('div');
    body.append(el('div', 'title', date(r.created) + ' · ' + sessions(r.files.length)));
    row.append(body);
    if (r.undoneAt) row.append(el('span', 'tag', 'отменён'));
    else {
      const b = el('button', '', 'Отменить перенос');
      b.addEventListener('click', () => undo(r));
      row.append(b);
    }
    li.append(row);
    return li;
  }));
}

async function load(keep) {
  const s = await api().Load();
  const old = keep && { from: $('from').value, to: $('to').value };
  places = s.places;
  $('test').hidden = !s.test;
  drawRuns(s.runs);
  $('empty').hidden = places.length > 1;
  $('work').hidden = places.length < 2;
  if (places.length < 2) return;
  for (const id of ['from', 'to']) {
    $(id).replaceChildren(...places.map(p => {
      const o = el('option', '', [p.account.slice(0, 8), p.active ? 'текущая' : p.inUse ? '' : 'старая папка', sessions(p.count), date(p.lastActivity)].filter(Boolean).join(' · '));
      o.value = p.path;
      return o;
    }));
  }
  if (old && places.some(p => p.path === old.from) && places.some(p => p.path === old.to)) {
    $('from').value = old.from; $('to').value = old.to;
  } else {
    // Sessions go to the account in use now, most likely from the fullest other one.
    const active = places.find(p => p.active);
    const from = places.filter(p => p !== active).reduce((a, b) => b.count > a.count ? b : a);
    $('from').value = from.path;
    $('to').value = (active || places.find(p => p !== from)).path;
  }
  await plan();
}

async function work(action) {
  busy = true; lock();
  let result;
  try { result = await action(); } catch (e) { result = [String(e), 'bad']; }
  try { await load(true); } catch (e) { result = [String(e), 'bad']; }
  busy = false;
  say(...result);
  await checkRunning();
}

async function move(names) {
  const from = $('from').value, to = $('to').value;
  const title = names.length === 1 ? 'Перенести одну сессию?' : `Перенести ${sessions(names.length)}?`;
  const one = names.length === 1 ? `«${cards.find(c => c.name === names[0]).title || 'Без названия'}». ` : '';
  if (!await ask(title, one + 'Сначала будет сделана резервная копия. Переписка у обеих учётных записей общая: если удалить перенесённую сессию в Claude, она может пропасть и в прежней.', 'Перенести')) return;
  await work(async () => {
    say('Делаю резервную копию и переношу…');
    const r = await api().Migrate(from, to, names);
    return [`Готово, перенесено: ${sessions(r.files.length)}. Запустите Claude и проверьте список.`];
  });
}

async function undo(r) {
  if (!await ask('Отменить перенос?', `Карточки (${r.files.length}) будут убраны из новой учётной записи в резервную копию. Переписка останется на месте.`, 'Отменить перенос')) return;
  await work(async () => [`Перенос отменён, убрано карточек: ${await api().Undo(r.id)}.`]);
}

$('from').addEventListener('change', () => { say(''); plan(); });
$('to').addEventListener('change', () => { say(''); plan(); });
$('search').addEventListener('input', drawCards);
$('all').addEventListener('change', () => {
  chosen = new Set($('all').checked ? cards.filter(c => c.status === 'ready').map(c => c.name) : []);
  drawCards();
});
$('go').addEventListener('click', () => move([...chosen]));
$('trial').addEventListener('click', () => move([trial]));
$('reload').addEventListener('click', () => load().catch(e => say(String(e), 'bad')));

window.addEventListener('load', async () => {
  try { await load(); } catch (e) { say(String(e), 'bad'); }
  await checkRunning();
  setInterval(checkRunning, 3000);
});
