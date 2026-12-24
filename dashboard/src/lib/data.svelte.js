import { toast } from 'svelte-sonner';

export const data = $state({
  token: sessionStorage.getItem('token'),
  loaded: false,
  stores: [],
  accounts: [],
  deleted: [],
});

export async function api(method, path, body) {
  const response = await fetch('/v1' + path, {
    method,
    headers: data.token ? { Authorization: `Bearer ${data.token}` } : {},
    body: body && JSON.stringify(body),
  });
  if (response.status === 204) return null;
  const result = await response.json().catch(() => ({}));
  if (response.ok) return result;
  if (response.status === 401 && data.token) signOut();
  throw new Error(result.error || 'Server tidak bisa dihubungi.');
}

export async function refresh() {
  const [stores, accounts, deleted] = await Promise.all([
    api('GET', '/admin/stores'), api('GET', '/admin/accounts'), api('GET', '/admin/deleted'),
  ]);
  Object.assign(data, { stores, accounts, deleted, loaded: true });
}

export async function signIn(email, password) {
  const session = await api('POST', '/auth/login', { email, password });
  data.token = session.token;
  if (session.profile.role !== 'super_admin') {
    await api('POST', '/auth/logout').catch(() => {});
    data.token = null;
    throw new Error('Dashboard ini hanya untuk super admin.');
  }
  sessionStorage.setItem('token', data.token);
  await refresh();
}

export function signOut() {
  sessionStorage.removeItem('token');
  Object.assign(data, { token: null, loaded: false, stores: [], accounts: [], deleted: [] });
}

/** Jalankan aksi dan laporkan hasilnya. */
export async function attempt(action, success) {
  try {
    await action();
    if (success) toast.success(success);
  } catch (error) {
    toast.error(error.message);
  }
}

/** Handler form: cegah kirim ganda, lalu berikan isi form ke [action]. */
export const submit = (action, success) => async (event) => {
  event.preventDefault();
  const form = event.currentTarget;
  const button = event.submitter;
  if (button) button.disabled = true;
  await attempt(() => action(Object.fromEntries(new FormData(form)), form), success);
  if (button) button.disabled = false;
};

/** Dialog konfirmasi/isian; hasilnya null bila dibatalkan. Dirender sekali oleh Ask.svelte. */
export const dialog = $state({ current: null });
export const ask = (options) => new Promise((resolve) => { dialog.current = { ...options, resolve }; });

export const date = (value) => (value ? new Date(value).toLocaleDateString('id-ID', { dateStyle: 'medium' }) : '–');
export const rupiah = (value) => new Intl.NumberFormat('id-ID', { style: 'currency', currency: 'IDR', maximumFractionDigits: 0 }).format(value ?? 0);
export const contactOf = (account) => [account.phone, account.email].filter(Boolean).join(' · ');
// Server menyimpan batas eksklusif: awal hari berikutnya, WIB.
export const lastDay = (store) => (store.plan_expires_at ? new Date(Date.parse(store.plan_expires_at) - 1) : null);
/** Habis dalam 7 hari atau sudah lewat. */
export const isExpiring = (store) => Boolean(store.plan_expires_at) && Date.parse(store.plan_expires_at) < Date.now() + 7 * 86400000;
export const isDue = (store) => Boolean(store.next_follow_up) && store.next_follow_up <= new Date().toLocaleDateString('en-CA');

export const TONE = {
  ok: 'border-transparent bg-emerald-500/15 text-emerald-700 dark:text-emerald-400',
  warn: 'border-transparent bg-amber-500/15 text-amber-800 dark:text-amber-400',
  bad: 'border-transparent bg-destructive/15 text-destructive',
  paid: 'border-transparent bg-sky-500/15 text-sky-700 dark:text-sky-400',
};
export const STAGE_TONE = { aktif: TONE.ok, trial: TONE.warn, berhenti: TONE.bad };
