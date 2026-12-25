'use strict';

// Dimuat di <head> supaya pilihan gelap terpasang sebelum halaman tampil. Bawaannya terang.
const root = document.documentElement;
// Penyimpanan bisa diblokir browser; tombol tetap berfungsi, hanya tidak diingat.
try { root.classList.toggle('dark', localStorage.getItem('theme') === 'dark'); } catch {}

document.addEventListener('DOMContentLoaded', () => {
  const button = document.getElementById('theme');
  const sync = () => button.setAttribute('aria-pressed', root.classList.contains('dark'));
  button.addEventListener('click', () => {
    const dark = root.classList.toggle('dark');
    sync();
    try { localStorage.setItem('theme', dark ? 'dark' : 'light'); } catch {}
  });
  sync();
});
