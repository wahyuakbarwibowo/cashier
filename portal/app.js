'use strict';

const $ = (selector) => document.querySelector(selector);
let token = sessionStorage.getItem('token');
let me = null;
let store = null;

// Batas dan fitur ditegakkan server (server/plans.go); ini hanya untuk tampilan.
const PLANS = {
  warung: {
    name: 'Warung', price: 'Gratis', maxAccounts: 2,
    items: ['Kasir, stok, hutang, dan laporan', 'Cetak struk Bluetooth', '2 akun', 'Data tersimpan di HP'],
  },
  toko: {
    name: 'Toko', price: 'Berbayar', maxAccounts: 5,
    items: ['Semua isi paket Warung', '5 akun', 'Produk dan stok sama di semua HP', 'Backup cloud'],
  },
  juragan: {
    name: 'Juragan', price: 'Berbayar', maxAccounts: Infinity,
    items: ['Semua isi paket Toko', 'Akun tanpa batas', 'Bantuan prioritas'],
  },
};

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

const say = (text) => { $('#message').textContent = text; };

// Jalankan aksi tombol/form: cegah klik ganda dan tampilkan kesalahannya.
async function act(button, action) {
  button.disabled = true;
  say('');
  try {
    await action();
  } catch (error) {
    say(error.message);
  } finally {
    button.disabled = false;
  }
}

function onSubmit(selector, action) {
  $(selector).onsubmit = (event) => {
    event.preventDefault();
    const form = event.target;
    act(form.querySelector('button'), () => action(form, Object.fromEntries(new FormData(form))));
  };
}

function planCard(key, action) {
  const plan = PLANS[key];
  return el('div', { className: 'card plan' },
    el('h3', { textContent: plan.name }), el('p', { textContent: plan.price }),
    el('ul', {}, ...plan.items.map((item) => el('li', { textContent: item }))), action);
}

function route() {
  const pages = ['beranda', 'masuk', 'daftar', 'lupa'];
  const page = token ? 'toko' : pages.find((p) => '#' + p === location.hash) || 'beranda';
  for (const id of [...pages, 'toko']) $('#' + id).hidden = id !== page;
  $('#guest-nav').hidden = Boolean(token);
  $('#logout').hidden = !token;
}

function signOut() {
  token = me = store = null;
  sessionStorage.removeItem('token');
  location.hash = '#masuk';
  route();
}

// Paket kedaluwarsa berlaku sebagai Warung, sama seperti di server.
function activePlan() {
  const expired = store.plan_expires_at && Date.parse(store.plan_expires_at) <= Date.now();
  return expired ? 'warung' : store.plan;
}

async function loadStore() {
  me = await api('GET', '/me');
  const [stores, accounts] = await Promise.all([api('GET', '/stores'), api('GET', '/profiles')]);
  if (me.role === 'super_admin' || !stores.length) {
    signOut();
    throw new Error('Portal ini untuk akun yang terhubung ke toko.');
  }
  store = stores[0];
  const key = activePlan();
  const until = key !== 'warung' && store.plan_expires_at
    // Server menyimpan batas eksklusif: awal hari berikutnya, WIB.
    ? ` sampai ${new Date(Date.parse(store.plan_expires_at) - 1).toLocaleDateString('id-ID', { dateStyle: 'long', timeZone: 'Asia/Jakarta' })}` : '';
  $('#store-name').textContent = store.name;
  $('#store-plan').textContent = `Paket ${PLANS[key].name}${until}` + (store.is_active ? '' : '. Toko sedang dinonaktifkan.');
  $('#owner').hidden = me.role !== 'admin';
  if (me.role !== 'admin') return;

  const used = accounts.filter((a) => a.is_active && a.is_approved).length;
  const max = PLANS[key].maxAccounts;
  $('#usage').textContent = max === Infinity ? `${used} akun aktif.` : `${used} dari ${max} akun aktif terpakai, termasuk akun Anda.`;
  $('#accounts').replaceChildren(...accounts.map(accountRow));
  $('#upgrade').replaceChildren(...Object.keys(PLANS).filter((k) => k !== 'warung').map((k) => {
    const button = el('button', { type: 'button', textContent: k === key ? 'Minta perpanjang' : `Minta paket ${PLANS[k].name}` });
    button.onclick = () => act(button, async () => {
      await api('POST', `/stores/${store.id}/plan-request`, { plan: k });
      say('Permintaan terkirim. Kami akan menghubungi nomor HP yang Anda daftarkan.');
    });
    const card = planCard(k, button);
    card.classList.toggle('current', k === key);
    return card;
  }));
}

function accountRow(account) {
  const contact = [account.phone, account.email].filter(Boolean).join(' · ');
  const badge = (text, tone = '') => el('span', { className: `badge ${tone}`, textContent: text });
  const status = !account.is_approved ? badge('menunggu persetujuan', 'warn') : account.is_active ? '' : badge('nonaktif', 'danger');
  const row = el('li', {}, el('div', { className: 'who' },
    el('span', {}, el('strong', { textContent: account.full_name || contact }), badge(account.role), status),
    el('small', { textContent: contact })));
  if (account.id === me.id) return row;
  const actions = el('div', { className: 'actions' });
  row.append(actions);
  const button = (label, action, tone = '') => {
    const node = el('button', { type: 'button', className: `outline ${tone}`, textContent: label });
    node.onclick = () => act(node, action);
    actions.append(node);
  };
  button(account.is_active ? 'Nonaktifkan' : 'Aktifkan', async () => {
    await api('PATCH', `/profiles/${account.id}`, { is_active: !account.is_active });
    await loadStore();
  });
  button('Ganti password', async () => {
    const password = prompt(`Password baru untuk ${contact} (min 8, huruf dan angka).`);
    if (!password) return;
    await api('PUT', `/profiles/${account.id}/password`, { password });
    say('Password diganti. Akun itu harus masuk ulang di semua HP.');
  });
  button('Ganti nomor HP', async () => {
    const phone = prompt(`Nomor HP baru untuk ${account.full_name || contact}. Nomor ini dipakai untuk masuk.`, account.phone);
    if (!phone) return;
    await api('PATCH', `/profiles/${account.id}`, { phone });
    await loadStore();
    say('Nomor HP diganti. Pakai nomor baru untuk masuk.');
  });
  button('Hapus', async () => {
    if (!confirm(`Hapus akun ${contact}?`)) return;
    await api('DELETE', `/profiles/${account.id}`);
    await loadStore();
  }, 'danger');
  return row;
}

onSubmit('#masuk', async (form, input) => {
  token = (await api('POST', '/auth/login', input)).token;
  sessionStorage.setItem('token', token);
  form.reset();
  await loadStore();
  route();
});

onSubmit('#daftar', async (form, { confirm: repeat, ...input }) => {
  if (input.password !== repeat) throw new Error('Password tidak sama.');
  await api('POST', '/auth/register', input);
  form.reset();
  location.hash = '#masuk';
  say('Pendaftaran berhasil. Toko Anda menunggu persetujuan; setelah disetujui, masuk di sini atau lewat aplikasi.');
});

onSubmit('#lupa', async (form, input) => {
  await api('POST', '/auth/forgot', input);
  form.reset();
  say('Jika email terdaftar, link reset sudah dikirim.');
});

onSubmit('#add-cashier', async (form, { contact, ...input }) => {
  await api('POST', '/profiles', { ...input, [contact.includes('@') ? 'email' : 'phone']: contact, role: 'kasir', store_id: store.id });
  form.reset();
  await loadStore();
  say('Kasir ditambahkan dan bisa langsung masuk di aplikasi.');
});

$('#logout').onclick = async () => {
  await api('POST', '/auth/logout').catch(() => {});
  if (token) signOut();
};

$('#plans').replaceChildren(...Object.keys(PLANS).map((key) =>
  planCard(key, el('a', { className: 'button', href: '#daftar', textContent: key === 'warung' ? 'Mulai gratis' : 'Daftar dulu' }))));
window.onhashchange = route;
if (token) loadStore().catch((error) => say(error.message));
route();
