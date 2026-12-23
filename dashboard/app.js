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
const isDue = (store) => store.next_follow_up && store.next_follow_up <= today();

function table(headers, rows) {
  return el('table', {},
    el('thead', {}, el('tr', {}, ...headers.map((h) => el('th', { textContent: h })))),
    el('tbody', {}, ...rows.map((cells) => el('tr', {}, ...cells.map((c) => el('td', {}, c))))));
}

function storeTable(list) {
  return table(
    ['Toko', 'Tahap', 'Follow-up', 'Akun', 'Produk', 'Login terakhir', 'Backup terakhir', ''],
    list.map((s) => [
      s.name + (s.is_active ? '' : ' (nonaktif)'),
      s.stage,
      el('span', { textContent: date(s.next_follow_up), className: isDue(s) ? 'due' : '' }),
      String(s.users),
      String(s.products),
      date(s.last_login_at),
      date(s.last_backup_at),
      el('button', { type: 'button', textContent: 'Kelola', onclick: () => openStore(s).catch(show) }),
    ]));
}

// Saring baris tabel di tempat, tanpa memuat ulang data.
function searchable(tableNode) {
  const input = el('input', {
    type: 'search', className: 'search', placeholder: 'Cari…', ariaLabel: 'Cari',
    oninput: () => {
      const query = input.value.toLowerCase();
      for (const row of tableNode.tBodies[0].rows) row.hidden = !row.textContent.toLowerCase().includes(query);
    },
  });
  return [input, tableNode];
}

const views = {
  ringkasan() {
    const card = (label, value) => el('div', { className: 'card' }, el('b', { textContent: value }), label);
    const due = stores.filter(isDue);
    return [
      el('div', { className: 'cards' },
        card('Toko', stores.length),
        card('Toko aktif (CRM)', stores.filter((s) => s.stage === 'aktif').length),
        card('Trial', stores.filter((s) => s.stage === 'trial').length),
        card('Akun', accounts.length),
        card('Menunggu persetujuan', accounts.filter((a) => !a.is_approved && a.is_active).length)),
      el('h2', { textContent: 'Perlu di-follow-up' }),
      due.length ? storeTable(due) : el('p', { textContent: 'Tidak ada jadwal yang jatuh tempo.' }),
    ];
  },

  toko() {
    const form = el('form', { onsubmit: createStore },
      el('input', { name: 'name', placeholder: 'Nama toko baru', required: true }), ' ',
      el('button', { textContent: 'Tambah toko' }));
    return [form, ...searchable(storeTable(stores))];
  },

  akun() {
    const storeName = (id) => stores.find((s) => s.id === id)?.name ?? '–';
    const action = (account) => {
      if (account.role === 'super_admin') return '';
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
        type: 'button',
        textContent: account.is_active ? 'Nonaktifkan' : 'Aktifkan',
        onclick: () => patchAccount(account, { is_active: !account.is_active }),
      });
    };
    return searchable(table(
      ['Nama', 'Email', 'Peran', 'Toko', 'Status', 'Login terakhir', ''],
      accounts.map((a) => [
        a.full_name || '–', a.email, a.role, storeName(a.store_id),
        !a.is_active ? 'Nonaktif' : a.is_approved ? 'Aktif' : 'Menunggu',
        date(a.last_login_at),
        el('span', {}, action(a), ' ', a.role === 'super_admin' ? '' : el('span', {},
          el('button', { type: 'button', textContent: 'Ganti password', onclick: () => changePassword(a) }), ' ',
          el('button', { type: 'button', textContent: 'Hapus', onclick: () => deleteAccount(a) }))),
      ])));
  },

  terhapus() {
    if (!deleted.length) return [el('p', { textContent: 'Tidak ada data terhapus.' })];
    return searchable(table(['Jenis', 'Nama', 'Dihapus', ''], deleted.map((item) => [
      item.kind === 'stores' ? 'Toko' : 'Akun', item.name, date(item.deleted_at),
      el('button', {
        type: 'button', textContent: 'Pulihkan',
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
  $('#view').replaceChildren(...views[name]());
}

async function refresh() {
  [stores, accounts, deleted] = await Promise.all([
    api('GET', '/admin/stores'), api('GET', '/admin/accounts'), api('GET', '/admin/deleted'),
  ]);
  $('#app').hidden = false;
  $('#login').hidden = $('#register').hidden = true;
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
  const registering = location.hash === '#daftar';
  $('#register').hidden = !registering;
  $('#login').hidden = registering;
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
  const password = prompt(`Password baru untuk ${account.email} (min 8, huruf dan angka).\nSemua perangkatnya harus masuk ulang.`);
  if (!password) return;
  $('#message').textContent = '';
  api('PUT', `/admin/accounts/${account.id}/password`, { password })
    .then(() => { $('#message').textContent = `Password ${account.email} sudah diganti.`; })
    .catch(show);
}

function deleteAccount(account) {
  if (!confirm(`Hapus akun ${account.email}? Akun langsung kehilangan akses; datanya tetap tersimpan di server.`)) return;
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
  $('#plan').reset();
  $('#note').reset();
  $('#notes').replaceChildren();

  const flags = await api('GET', `/stores/${store.id}/features`);
  const plan = $('#plan').elements;
  for (const flag of flags) plan[flag.feature_key].checked = flag.enabled;
  // Server menyimpan batas eksklusif (awal hari berikutnya, WIB), sama seperti app.
  const expiry = flags.find((f) => f.expires_at)?.expires_at;
  if (expiry) plan.expires.value = new Date(Date.parse(expiry) - 1).toLocaleDateString('en-CA', { timeZone: 'Asia/Jakarta' });
  await Promise.all([loadNotes(), loadBackups()]);
  $('#detail').showModal();
}

async function loadBackups() {
  const versions = await api('GET', `/admin/stores/${current.id}/backups`);
  $('#backups').replaceChildren(...(versions.length ? versions.map((v) => el('li', {},
    `${new Date(v.created_at).toLocaleString('id-ID')}: ${v.products} produk, ${v.sales} penjualan `,
    el('button', { type: 'button', textContent: 'Jadikan aktif', onclick: () => activateBackup(v) }),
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

$('#register').onsubmit = run(async (form) => {
  const { store_name, phone, full_name, email, password, confirm } = form.elements;
  if (password.value !== confirm.value) throw new Error('Password tidak sama.');
  await api('POST', '/auth/register', {
    store_name: store_name.value, phone: phone.value,
    full_name: full_name.value, email: email.value, password: password.value,
  });
  form.reset();
  location.hash = '#masuk';
  $('#message').textContent = 'Pendaftaran berhasil. Toko Anda menunggu persetujuan; setelah disetujui, masuk lewat aplikasi Aminmart Kasir.';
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
  await api('PUT', `/stores/${current.id}/features`, ['cloud_product_sync', 'cloud_backup'].map((key) => ({
    feature_key: key, enabled: form.elements[key].checked, expires_at: expiresAt,
  })));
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
window.onhashchange = () => {
  if (token) return render();
  $('#message').textContent = '';
  showGuest();
};

if (token) refresh().catch((error) => { showGuest(); show(error); });
else showGuest();
