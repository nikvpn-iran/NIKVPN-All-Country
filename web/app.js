'use strict';

const $ = selector => document.querySelector(selector);
const numbers = new Intl.NumberFormat('fa-IR');
const regions = new Intl.DisplayNames('fa', { type: 'region' });
const number = n => numbers.format(n);
const nameOf = c => /^[A-Z]{2}$/.test(c) ? regions.of(c) : 'نامشخص';
const flag = c => Array.from(c, ch => String.fromCodePoint(ch.charCodeAt(0) + 127397)).join('');
const labels = { idle: 'آمادهٔ شروع', starting: 'در حال اتصال', running: 'در حال اجرا', disabled: 'غیرفعال', error: 'خطا' };
const services = { tor: 'Tor', psiphon: 'Psiphon' };
const rows = new Map();
const testing = new Set();
let token = '';
let state;
let revision = 0;
let poll, notice;

function message(element, text) {
  element.textContent = text;
  element.hidden = !text;
}

function toast(text, error = false) {
  clearTimeout(notice);
  $('#notice').classList.toggle('danger', error);
  message($('#notice'), text);
  notice = setTimeout(() => { $('#notice').hidden = true; }, error ? 8500 : 3200);
}

async function api(action, body) {
  const options = {
    headers: { Authorization: 'Bearer ' + token },
    credentials: 'omit', cache: 'no-store', redirect: 'error',
  };
  if (body) {
    options.method = 'POST';
    options.headers['Content-Type'] = 'application/json';
    options.body = JSON.stringify(body);
  }
  const controller = new AbortController();
  options.signal = controller.signal;
  const timer = setTimeout(() => controller.abort(), action === 'test' ? 180000 : 15000);
  try {
    const res = await fetch('/api/' + action, options);
    if (res.status === 401 || res.status === 403) {
      if (state) location.reload();
      throw new Error('کلید مدیریت پذیرفته نشد. کلید را بررسی کنید.');
    }
    const data = await res.json();
    if (!res.ok || data.ok === false) throw new Error(data.error || 'درخواست انجام نشد.');
    return data;
  } catch (err) {
    if (err.name === 'AbortError') throw new Error('زمان انتظار به پایان رسید. دوباره تلاش کنید.');
    if (err instanceof TypeError || err instanceof SyntaxError) throw new Error('ارتباط با پنل برقرار نشد. اتصال به سرور را بررسی کنید.');
    throw err;
  } finally {
    clearTimeout(timer);
  }
}

async function copy(text) {
  try {
    await navigator.clipboard.writeText(text);
    toast('لینک کپی شد.');
  } catch {
    window.prompt('لینک را دستی کپی کنید.', text);
  }
}

function showLink(visible) {
  $('#subscription').type = visible ? 'text' : 'password';
  $('#reveal').setAttribute('aria-pressed', String(visible));
  $('#reveal').textContent = visible ? 'پنهان کردن لینک' : 'نمایش لینک';
}

function countries() {
  const service = $('#service').value;
  const used = new Set(state.exits.filter(e => e.service === service).map(e => e.country));
  const choices = (state.countries[service] || []).filter(c => !used.has(c));
  choices.sort((a, b) => nameOf(a).localeCompare(nameOf(b), 'fa'));
  const select = $('#country');
  const key = service + choices.join();
  if (select.dataset.key === key) return;
  select.dataset.key = key;
  const last = select.value;
  select.replaceChildren(...choices.map(c => new Option(flag(c) + '  ' + nameOf(c) + '  (' + c + ')', c)));
  if (choices.includes(last)) select.value = last;
  if (!choices.length) select.add(new Option(used.size ? 'همهٔ کشورها اضافه شده‌اند' : 'سرویس در دسترس نیست', ''));
  select.disabled = $('#add button').disabled = !choices.length;
}

function newRow(exit) {
  const row = $('#route').content.firstElementChild.cloneNode(true);
  row.dataset.id = exit.id;
  const name = nameOf(exit.country);
  row.querySelector('.flag').textContent = flag(exit.country);
  row.querySelector('.name').textContent = name;
  row.querySelector('.meta').textContent = services[exit.service] + ' · ' + exit.country;
  row.querySelector('.toggle').setAttribute('aria-label', 'فعال بودن خروجی ' + name + ' با ' + services[exit.service]);
  rows.set(exit.id, row);
  $('#list').append(row);
  return row;
}

function updateRow(exit) {
  const row = rows.get(exit.id) || newRow(exit);
  const busy = testing.has(exit.id);
  row.dataset.status = exit.status;
  row.querySelector('.status').textContent = labels[exit.status] || exit.status;
  row.querySelector('.connections').textContent = number(exit.connections) + ' اتصال';
  const toggle = row.querySelector('.toggle');
  toggle.setAttribute('aria-checked', String(exit.enabled));
  toggle.title = exit.enabled ? 'غیرفعال کردن' : 'فعال کردن';
  toggle.disabled = row.querySelector('.remove').disabled = busy;
  row.querySelector('.copy').disabled = !exit.enabled || !exit.link;
  row.querySelector('.test').disabled = !exit.enabled || busy;
  row.querySelector('.test span').textContent = busy ? 'تست…' : 'تست';
  message(row.querySelector('.error'), exit.error || '');
  if (!exit.enabled) row.querySelector('.result').hidden = true;
}

function render() {
  const { exits, maxRunning, idleMinutes } = state;
  const included = exits.filter(x => x.enabled).length;
  const running = exits.filter(x => ['running', 'starting'].includes(x.status)).length;
  $('#endpoint').textContent = state.domain + ':' + state.port;
  $('#mode').textContent = state.mode === 'proxy' ? 'پشت پروکسی' : 'TLS مستقیم';
  $('#included').textContent = included
    ? number(included) + ' کانفیگ فعال دارید. پس از هر تغییر، اشتراک را در برنامهٔ خود به‌روز کنید.'
    : 'برای دریافت کانفیگ، یک خروجی فعال کنید.';
  if ($('#subscription').value !== state.subscription) {
    showLink(false);
    $('#subscription').value = state.subscription;
  }
  $('#copy-sub').disabled = !state.subscription;
  $('#in-use').textContent = number(running) + ' از ' + number(maxRunning);
  $('#capacity').max = maxRunning;
  $('#capacity').value = running;
  $('#policy').textContent = 'هر خروجی با اتصال یا تست شروع می‌شود و پس از ' + number(idleMinutes) + ' دقیقه بیکاری متوقف می‌شود.';
  $('#template-summary').textContent = state.template || 'پیش‌فرض';
  $('#clear-template').hidden = !state.template;
  $('#count').textContent = number(exits.length);
  $('#empty').hidden = !!exits.length;
  countries();
  for (const [id, row] of rows) {
    if (!exits.some(e => e.id === id)) {
      row.remove();
      rows.delete(id);
    }
  }
  exits.forEach(updateRow);
}

// An older poll must never overwrite state returned after an edit.
async function refresh() {
  const current = ++revision;
  clearTimeout(poll);
  try {
    const data = await api('state');
    if (current !== revision) return;
    state = { ...data, exits: data.exits || [] };
    render();
    $('#offline').hidden = true;
    $('#gate').hidden = true;
    $('#dashboard').hidden = $('#signout').hidden = false;
  } catch (err) {
    if (current !== revision) return;
    if (!state) throw err;
    message($('#offline'), 'وضعیت به‌روز نیست. ' + err.message);
  } finally {
    if (current === revision && state && !document.hidden) {
      poll = setTimeout(refresh, testing.size ? 3000 : 15000);
    }
  }
}

async function edit(action, body, success) {
  const panel = $('#dashboard');
  if (panel.inert) return;
  panel.inert = true;
  try {
    await api(action, body);
    if (action === 'rotate') {
      showLink(false);
      $('#subscription').value = '';
      $('#copy-sub').disabled = true;
      for (const row of rows.values()) row.querySelector('.copy').disabled = true;
    }
    if (action === 'template') {
      $('#uri').value = '';
      $('#template').open = false;
    }
    toast(success);
  } catch (err) {
    toast(err.message, true);
  } finally {
    await refresh();
    panel.inert = false;
  }
}

async function test(exit) {
  const result = rows.get(exit.id).querySelector('.result');
  testing.add(exit.id);
  updateRow(exit);
  result.className = 'result';
  message(result, 'در حال بررسی آی‌پی خروجی… اولین اتصال ممکن است کمی طول بکشد.');
  refresh();
  try {
    const data = await api('test', { id: exit.id });
    const country = (data.country || '').toUpperCase();
    const matches = country === exit.country;
    result.classList.add(matches ? 'success' : 'warning');
    const info = document.createElement('bdi');
    info.dir = 'ltr';
    info.textContent = data.ip + '  ·  ' + data.ms + ' ms';
    const note = matches ? 'کشور تأیید شد' : country ? 'کشور خروجی با انتخاب شما متفاوت است' : 'کشور خروجی مشخص نشد';
    result.replaceChildren(note + '  ·  ' + nameOf(country) + '  ·  ', info);
  } catch (err) {
    result.classList.add('danger');
    message(result, 'تست ناموفق بود. ' + err.message);
  } finally {
    testing.delete(exit.id);
    if (rows.has(exit.id)) updateRow(state.exits.find(e => e.id === exit.id));
    refresh();
  }
}

$('#login').onsubmit = async event => {
  event.preventDefault();
  const button = $('#login button');
  token = $('#key').value.trim();
  $('#key').value = '';
  $('#login-error').hidden = true;
  button.disabled = true;
  try {
    await refresh();
  } catch (err) {
    token = '';
    message($('#login-error'), err.message);
    $('#key').focus();
  } finally {
    button.disabled = false;
  }
};
$('#signout').onclick = () => location.reload();
$('#reload').onclick = async () => {
  $('#reload').disabled = true;
  await refresh();
  $('#reload').disabled = false;
  if ($('#offline').hidden) toast('وضعیت به‌روز شد.');
};
document.addEventListener('visibilitychange', () => {
  clearTimeout(poll);
  if (!document.hidden && state) refresh();
});
$('#copy-sub').onclick = () => copy(state.subscription);
$('#reveal').onclick = () => showLink($('#subscription').type === 'password');
$('#subscription').onclick = event => event.target.select();
$('#rotate').onclick = () => {
  if (confirm('لینک اشتراک و شناسهٔ همهٔ کانفیگ‌ها عوض می‌شوند. برای اتصال مجدد باید لینک جدید را وارد کنید. ادامه می‌دهید؟')) {
    edit('rotate', {}, 'کلیدها عوض شدند. لینک جدید را کپی کنید.');
  }
};
$('#set-template').onsubmit = event => {
  event.preventDefault();
  const link = $('#uri').value.trim();
  if (!link.startsWith('vless://')) return toast('یک لینک VLESS وارد کنید.', true);
  edit('template', { link }, 'الگو ذخیره شد. اشتراک را به‌روز کنید.');
};
$('#clear-template').onclick = () => edit('template', { link: '' }, 'تنظیمات پیش‌فرض اعمال شد.');
$('#service').onchange = countries;
$('#add').onsubmit = event => {
  event.preventDefault();
  edit('add', { service: $('#service').value, country: $('#country').value }, 'خروجی اضافه شد. برای بررسی اتصال، تست را بزنید.');
};
$('#list').onclick = event => {
  const button = event.target.closest('button');
  if (!button || button.disabled) return;
  const id = button.closest('li').dataset.id;
  const exit = state.exits.find(e => e.id === id);
  if (button.matches('.copy')) copy(exit.link);
  if (button.matches('.test')) test(exit);
  if (button.matches('.toggle')) edit('toggle', { id, enabled: !exit.enabled }, exit.enabled ? 'خروجی غیرفعال شد.' : 'خروجی فعال شد.');
  if (button.matches('.remove') && confirm('خروجی ' + nameOf(exit.country) + ' (' + services[exit.service] + ') حذف شود؟')) {
    edit('remove', { id }, 'خروجی حذف شد.');
  }
};
