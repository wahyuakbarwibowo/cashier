'use strict';

const $ = (selector) => document.querySelector(selector);
let token = sessionStorage.getItem('token');
let stores = [];
let accounts = [];
let deleted = [];
let current = null; // toko yang sedang dibuka di dialog

async function api(method, path, body) {
  const response = await fetch('/v1' + path, {
    method,
    headers: token ? { Authorization: `Bearer ${token}` } : {},
    body: body && JSON.stringify(body),
  });
  if (response.status === 204) return null;
  const data = await response.json().catch(() => ({}));
  if (response.ok) return data;
  if (response.status === 401 && token) signOut();
  throw new Error(data.error || 'Server tidak bisa dihubungi.');
}

// Semua data dari server dipasang sebagai teks, tidak pernah sebagai HTML.
function el(tag, props = {}, ...children) {
  const node = Object.assign(document.createElement(tag), props);
  node.append(...children);
  return node;
}

const date = (value) => (value ? new Date(value).toLocaleDateString('id-ID', { dateStyle: 'medium' }) : '–');
const today = () => new Date().toLocaleDateString('en-CA'); // YYYY-MM-DD waktu lokal
const planLabel = (s) => s.plan + (s.plan_expires_at ? ` s.d. ${date(Date.parse(s.plan_expires_at) - 1)}` : '');
// Habis dalam 7 hari atau sudah lewat.
const isExpiring = (s) => s.plan_expires_at && Date.parse(s.plan_expires_at) < Date.now() + 7 * 86400000;
const isDue = (store) => store.next_follow_up && store.next_follow_up <= today();

const contactOf = (account) => [account.phone, account.email].filter(Boolean).join(' · ');
const badge = (text, tone = '') => el('span', { className: `badge ${tone}`, textContent: text });
const STAGE_TONE = { aktif: 'ok', trial: 'warn', berhenti: 'danger' };
const empty = (text) => el('p', { className: 'empty', textContent: text });

function table(headers, rows) {
  if (!rows.length) return empty('Belum ada data.');
  return el('div', { className: 'table' }, el('table', {},
    el('thead', {}, el('tr', {}, ...headers.map((h) => el('th', { textContent: h })))),
    el('tbody', {}, ...rows.map((cells) => el('tr', {}, ...cells.map((c) => el('td', {}, c)))))));
}

function storeTable(list) {
  return table(
    ['Toko', 'Paket', 'Tahap', 'Follow-up', 'Akun', 'Produk', 'Login terakhir', 'Backup terakhir', ''],
    list.map((s) => [
      el('span', {}, el('strong', { textContent: s.name }), ' ', s.is_active ? '' : badge('nonaktif', 'danger')),
      badge(planLabel(s), isExpiring(s) ? 'danger' : s.plan === 'warung' ? '' : 'accent'),
      badge(s.stage, STAGE_TONE[s.stage]),
      el('span', { textContent: date(s.next_follow_up), className: isDue(s) ? 'due' : '' }),
      String(s.users),
      String(s.products),
      date(s.last_login_at),
      date(s.last_backup_at),
      el('button', { type: 'button', className: 'outline', textContent: 'Kelola', onclick: () => openStore(s).catch(show) }),
    ]));
}

// Saring baris tabel di tempat, tanpa memuat ulang data.
function searchable(tableNode) {
  const body = tableNode.querySelector('tbody');
  if (!body) return [tableNode];
  const input = el('input', {
    type: 'search', className: 'search', placeholder: 'Cari…', ariaLabel: 'Cari',
    oninput: () => {
      const query = input.value.toLowerCase();
      for (const row of body.rows) row.hidden = !row.textContent.toLowerCase().includes(query);
    },
  });
  return [input, tableNode];
}

const TITLES = {
  ringkasan: ['Ringkasan', 'Kondisi semua toko hari ini.'],
  toko: ['Toko & CRM', 'Kelola paket, kontak, dan jadwal follow-up.'],
  akun: ['Akun', 'Setujui pendaftar dan atur akses.'],
  terhapus: ['Terhapus', 'Toko dan akun yang dihapus masih bisa dipulihkan.'],
};

const views = {
  ringkasan() {
    const card = (label, value, hash, attention) => el('a', {
      className: `card stat ${attention && value ? 'attention' : ''}`, href: hash,
    }, label, el('b', { textContent: value }));
    const panel = (title, list, none) => el('section', { className: 'panel' },
      el('h2', { textContent: title }), list.length ? storeTable(list) : empty(none));
    const due = stores.filter(isDue);
    const expiring = stores.filter(isExpiring);
    return [
      el('div', { className: 'cards' },
        card('Toko', stores.length, '#toko'),
        card('Toko aktif (CRM)', stores.filter((s) => s.stage === 'aktif').length, '#toko'),
        card('Trial', stores.filter((s) => s.stage === 'trial').length, '#toko'),
        card('Paket berbayar', stores.filter((s) => s.plan !== 'warung').length, '#toko'),
        card('Akun', accounts.length, '#akun'),
        card('Menunggu persetujuan', accounts.filter((a) => !a.is_approved && a.is_active).length, '#akun', true)),
      panel('Perlu di-follow-up', due, 'Tidak ada jadwal yang jatuh tempo.'),
      panel('Paket segera habis', expiring, 'Tidak ada paket yang habis dalam 7 hari.'),
    ];
  },

  toko() {
    const form = el('form', { className: 'inline', onsubmit: createStore },
      el('input', { name: 'name', placeholder: 'Nama toko baru', ariaLabel: 'Nama toko baru', required: true }),
      el('button', { textContent: 'Tambah toko' }));
    return [form, ...searchable(storeTable(stores))];
  },

  akun() {
    const storeName = (id) => stores.find((s) => s.id === id)?.name ?? '–';
    const action = (account) => {
      if (!account.is_approved) {
        if (!stores.some((s) => s.id === account.store_id)) {
          // Pendaftar mandiri belum punya toko (atau tokonya dihapus); pilih toko sekaligus menyetujui.
          return el('select', {
            ariaLabel: 'Setujui ke toko',
            onchange: (e) => {
              const [store_id, role] = e.target.value.split(' ');
              patchAccount(account, { store_id, role, is_approved: true });
            },
          }, el('option', { value: '', textContent: 'Setujui sebagai…', disabled: true, selected: true }),
          ...stores.flatMap((s) => ['admin', 'kasir'].map((role) =>
            el('option', { value: `${s.id} ${role}`, textContent: `${role} di ${s.name}` }))));
        }
        return el('button', { type: 'button', textContent: 'Setujui', onclick: () => patchAccount(account, { is_approved: true }) });
      }
      return el('button', {
        type: 'button', className: 'outline',
        textContent: account.is_active ? 'Nonaktifkan' : 'Aktifkan',
        onclick: () => patchAccount(account, { is_active: !account.is_active }),
      });
    };
    return searchable(table(
      ['Akun', 'Peran', 'Toko', 'Status', 'Login terakhir', ''],
      accounts.map((a) => [
        el('div', {}, el('strong', { textContent: a.full_name || '–' }), el('div', { className: 'muted', textContent: contactOf(a) })),
        a.role, storeName(a.store_id),
        !a.is_active ? badge('Nonaktif', 'danger') : a.is_approved ? badge('Aktif', 'ok') : badge('Menunggu', 'warn'),
        date(a.last_login_at),
        a.role === 'super_admin' ? '' : el('div', { className: 'actions' }, action(a),
          el('button', { type: 'button', className: 'outline', textContent: 'Password', title: 'Ganti password', onclick: () => changePassword(a) }),
          el('button', { type: 'button', className: 'outline', textContent: 'Nomor HP', title: 'Ganti nomor HP', onclick: () => changePhone(a) }),
          el('button', { type: 'button', className: 'outline danger', textContent: 'Hapus', onclick: () => deleteAccount(a) })),
      ])));
  },

  terhapus() {
    if (!deleted.length) return [empty('Tidak ada data terhapus.')];
    return searchable(table(['Jenis', 'Nama', 'Dihapus', ''], deleted.map((item) => [
      item.kind === 'stores' ? 'Toko' : 'Akun', item.name, date(item.deleted_at),
      el('button', {
        type: 'button', className: 'outline', textContent: 'Pulihkan',
        onclick: () => api('POST', `/admin/${item.kind}/${item.id}/restore`).then(refresh).catch(show),
      }),
    ])));
  },
};

function render() {
  const name = location.hash.slice(1) in views ? location.hash.slice(1) : 'ringkasan';
  for (const link of document.querySelectorAll('nav a')) {
    link.toggleAttribute('aria-current', link.hash === '#' + name);
  }
  const [title, description] = TITLES[name];
  $('#message').textContent = '';
  $('#view').replaceChildren(
    el('div', {}, el('h1', { textContent: title }), el('p', { className: 'muted', textContent: description })),
    ...views[name]());
}

async function refresh() {
  [stores, accounts, deleted] = await Promise.all([
    api('GET', '/admin/stores'), api('GET', '/admin/accounts'), api('GET', '/admin/deleted'),
  ]);
  $('#app').hidden = false;
  $('#login').hidden = true;
  render();
}

function show(error) {
  const target = $('#detail').open ? $('#detail-error') : $('#message');
  target.textContent = error.message;
}

function signOut() {
  token = null;
  sessionStorage.removeItem('token');
  $('#detail').close();
  $('#view').replaceChildren();
  $('#app').hidden = true;
  showGuest();
}

function showGuest() {
  $('#login').hidden = false;
}

// Bungkus handler form/tombol: cegah kirim ganda dan tampilkan error.
function run(action) {
  return async (event) => {
    event.preventDefault();
    $('#message').textContent = $('#detail-error').textContent = '';
    const button = event.submitter;
    if (button) button.disabled = true;
    try {
      await action(event.target);
    } catch (error) {
      show(error);
    } finally {
      if (button) button.disabled = false;
    }
  };
}

const createStore = run(async (form) => {
  await api('POST', '/stores', { name: form.elements.name.value.trim() });
  await refresh();
});

function patchAccount(account, changes) {
  api('PATCH', `/profiles/${account.id}`, changes).then(refresh).catch(show);
}

function changePassword(account) {
  const password = prompt(`Password baru untuk ${contactOf(account)} (min 8, huruf dan angka).\nSemua perangkatnya harus masuk ulang.`);
  if (!password) return;
  $('#message').textContent = '';
  api('PUT', `/profiles/${account.id}/password`, { password })
    .then(() => { $('#message').textContent = `Password ${contactOf(account)} sudah diganti.`; })
    .catch(show);
}

function changePhone(account) {
  const phone = prompt(`Nomor HP baru untuk ${account.full_name || contactOf(account)}. Nomor ini dipakai untuk masuk.`, account.phone);
  if (phone) patchAccount(account, { phone });
}

function deleteAccount(account) {
  if (!confirm(`Hapus akun ${contactOf(account)}? Akun langsung kehilangan akses; datanya tetap tersimpan di server.`)) return;
  api('DELETE', `/profiles/${account.id}`).then(refresh).catch(show);
}

async function openStore(store) {
  current = store;
  $('#detail-name').textContent = store.name;
  $('#detail-error').textContent = '';
  const crm = $('#crm').elements;
  for (const field of ['stage', 'contact_name', 'contact_phone', 'next_follow_up']) {
    crm[field].value = store[field] ?? '';
  }
  $('#toggle-store').textContent = store.is_active ? 'Nonaktifkan toko' : 'Aktifkan toko';
  const plan = $('#plan').elements;
  plan.plan.value = store.plan;
  // Server menyimpan batas eksklusif: awal hari berikutnya, WIB.
  plan.expires.value = store.plan_expires_at
    ? new Date(Date.parse(store.plan_expires_at) - 1).toLocaleDateString('en-CA', { timeZone: 'Asia/Jakarta' }) : '';
  $('#note').reset();
  $('#notes').replaceChildren();

  await Promise.all([loadNotes(), loadBackups()]);
  $('#detail').showModal();
}

async function loadBackups() {
  const versions = await api('GET', `/admin/stores/${current.id}/backups`);
  $('#backups').replaceChildren(...(versions.length ? versions.map((v) => el('li', {},
    `${new Date(v.created_at).toLocaleString('id-ID')}: ${v.products} produk, ${v.sales} penjualan `,
    el('button', { type: 'button', className: 'outline', textContent: 'Jadikan aktif', onclick: () => activateBackup(v) }),
  )) : [el('li', { textContent: 'Belum ada.' })]));
}

async function activateBackup(version) {
  if (!confirm('Jadikan versi ini backup aktif? Backup yang aktif sekarang tetap tersimpan di daftar ini.')) return;
  try {
    await api('POST', `/admin/stores/${current.id}/backups/${version.id}/restore`);
    await loadBackups();
  } catch (error) {
    show(error);
  }
}

async function loadNotes() {
  const notes = await api('GET', `/admin/stores/${current.id}/notes`);
  $('#notes').replaceChildren(...notes.map((n) => el('li', { textContent: `${date(n.created_at)} — ${n.body}` })));
}

$('#login').onsubmit = run(async (form) => {
  const { email, password } = form.elements;
  const session = await api('POST', '/auth/login', { email: email.value, password: password.value });
  token = session.token;
  if (session.profile.role !== 'super_admin') {
    await api('POST', '/auth/logout').catch(() => {});
    token = null;
    throw new Error('Dashboard ini hanya untuk super admin.');
  }
  sessionStorage.setItem('token', token);
  form.reset();
  await refresh();
});

$('#logout').onclick = async () => {
  await api('POST', '/auth/logout').catch(() => {});
  signOut();
};

$('#crm').onsubmit = run(async (form) => {
  await api('PUT', `/admin/stores/${current.id}/crm`, Object.fromEntries(new FormData(form)));
  await refresh();
});

$('#plan').onsubmit = run(async (form) => {
  const { expires } = form.elements;
  const expiresAt = expires.value
    ? new Date(Date.parse(`${expires.value}T00:00:00+07:00`) + 86400000).toISOString()
    : null;
  await api('PUT', `/admin/stores/${current.id}/plan`, { plan: form.elements.plan.value, expires_at: expiresAt });
  await refresh();
});

$('#toggle-store').onclick = async () => {
  if (current.is_active && !confirm(`Nonaktifkan ${current.name}? Semua akunnya kehilangan akses cloud.`)) return;
  try {
    await api('PATCH', `/stores/${current.id}`, { is_active: !current.is_active });
    $('#detail').close();
    await refresh();
  } catch (error) {
    show(error);
  }
};

$('#delete-store').onclick = async () => {
  const typed = prompt(`${current.name} hilang dari dashboard dan kehilangan akses cloud. Datanya tetap tersimpan di server.\n\nKetik nama toko untuk menghapus:`);
  if (typed === null) return;
  if (typed.trim() !== current.name.trim()) return show(new Error('Nama toko tidak cocok. Toko tidak dihapus.'));
  try {
    await api('DELETE', `/stores/${current.id}`);
    $('#detail').close();
    await refresh();
  } catch (error) {
    show(error);
  }
};

$('#note').onsubmit = run(async (form) => {
  await api('POST', `/admin/stores/${current.id}/notes`, { body: form.elements.body.value });
  form.reset();
  await loadNotes();
});

$('#close').onclick = () => $('#detail').close();
window.onhashchange = () => token && render();

if (token) refresh().catch((error) => { showGuest(); show(error); });
else showGuest();
