<script>
  import { Badge } from '$lib/components/ui/badge';
  import { Button } from '$lib/components/ui/button';
  import { Input } from '$lib/components/ui/input';
  import { Label } from '$lib/components/ui/label';
  import { NativeSelect } from '$lib/components/ui/native-select';
  import * as Sheet from '$lib/components/ui/sheet';
  import { Textarea } from '$lib/components/ui/textarea';
  import { api, ask, attempt, data, date, lastDay, refresh, rupiah, submit, TONE } from '$lib/data.svelte.js';

  let { id = $bindable(null) } = $props();
  const store = $derived(data.stores.find((s) => s.id === id));
  let notes = $state([]);
  let backups = $state([]);
  let ledger = $state([]);
  let topupId = crypto.randomUUID(); // tetap sama saat dicoba ulang, supaya saldo tidak terisi dua kali

  $effect(() => {
    if (id) attempt(() => load(id));
  });

  async function load(storeId) {
    notes = backups = ledger = [];
    topupId = crypto.randomUUID();
    const loaded = await Promise.all([
      api('GET', `/admin/stores/${storeId}/notes`), api('GET', `/admin/stores/${storeId}/backups`),
      api('GET', `/admin/stores/${storeId}/ppob/ledger`),
    ]);
    if (storeId === id) [notes, backups, ledger] = loaded; // toko lain mungkin sudah dibuka
  }

  const saveCrm = submit(async (crm) => {
    await api('PUT', `/admin/stores/${id}/crm`, crm);
    await refresh();
  }, 'Data CRM disimpan.');

  const savePlan = submit(async ({ plan, expires }) => {
    const expires_at = expires ? new Date(Date.parse(`${expires}T00:00:00+07:00`) + 86400000).toISOString() : null;
    await api('PUT', `/admin/stores/${id}/plan`, { plan, expires_at });
    await refresh();
  }, 'Paket disimpan.');

  const addNote = submit(async ({ body }, form) => {
    await api('POST', `/admin/stores/${id}/notes`, { body });
    form.reset();
    notes = await api('GET', `/admin/stores/${id}/notes`);
  }, 'Catatan ditambahkan.');

  const togglePpob = () => attempt(async () => {
    await api('PUT', `/admin/stores/${id}/ppob`, { enabled: !store.ppob_enabled });
    await refresh();
  }, store.ppob_enabled ? 'PPOB dimatikan.' : 'PPOB dinyalakan.');

  async function topup(event) {
    event.preventDefault();
    const form = event.currentTarget;
    const { amount, note } = Object.fromEntries(new FormData(form));
    const { name, ppob_balance } = store;
    const yes = await ask({
      title: `${amount < 0 ? 'Kurangi' : 'Isi'} saldo ${name}?`, confirm: 'Simpan',
      description: `${rupiah(Number(amount))}. Saldo menjadi ${rupiah(ppob_balance + Number(amount))}.`,
    });
    if (yes) attempt(async () => {
      await api('POST', `/admin/stores/${id}/ppob/topup`, { id: topupId, amount: Number(amount), note });
      topupId = crypto.randomUUID();
      form.reset();
      ledger = await api('GET', `/admin/stores/${id}/ppob/ledger`);
      await refresh();
    }, 'Saldo diperbarui.');
  }

  async function activate(version) {
    const yes = await ask({
      title: 'Jadikan backup aktif?', confirm: 'Jadikan aktif',
      description: 'Backup yang aktif sekarang tetap tersimpan di daftar versi lama.',
    });
    if (yes) attempt(async () => {
      await api('POST', `/admin/stores/${id}/backups/${version.id}/restore`);
      backups = await api('GET', `/admin/stores/${id}/backups`);
    }, 'Backup aktif diganti.');
  }

  async function toggle() {
    const { name, is_active } = store;
    if (is_active && !(await ask({
      title: `Nonaktifkan ${name}?`, description: 'Semua akunnya kehilangan akses cloud sampai diaktifkan lagi.',
      confirm: 'Nonaktifkan', danger: true,
    }))) return;
    attempt(async () => {
      await api('PATCH', `/stores/${id}`, { is_active: !is_active });
      await refresh();
    }, is_active ? 'Toko dinonaktifkan.' : 'Toko diaktifkan.');
  }

  async function remove() {
    const { name } = store;
    const yes = await ask({
      title: `Hapus ${name}?`, confirm: 'Hapus toko', danger: true, label: `Ketik "${name}" untuk menghapus`, match: name,
      description: 'Toko hilang dari dashboard dan kehilangan akses cloud. Datanya tetap tersimpan dan bisa dipulihkan.',
    });
    if (yes) attempt(async () => {
      await api('DELETE', `/stores/${id}`);
      id = null;
      await refresh();
    }, 'Toko dihapus.');
  }

  const inputDate = (value) => value?.toLocaleDateString('en-CA', { timeZone: 'Asia/Jakarta' }) ?? '';
</script>

{#snippet field(label, name, value, type = 'text')}
  <div class="grid gap-2">
    <Label for="store-{name}">{label}</Label>
    <Input id="store-{name}" {name} {type} {value} />
  </div>
{/snippet}

<Sheet.Root bind:open={() => Boolean(store), (open) => { if (!open) id = null; }}>
  <Sheet.Content class="w-full gap-0 overflow-y-auto data-[side=right]:w-full data-[side=right]:sm:max-w-xl">
    {#if store}
      <Sheet.Header class="border-b">
        <Sheet.Title class="pr-8 text-lg">{store.name}</Sheet.Title>
        <Sheet.Description>{store.users} akun · {store.products} produk · backup terakhir {date(store.last_backup_at)}</Sheet.Description>
      </Sheet.Header>
      <div class="grid divide-y px-4 [&>*]:grid [&>*]:gap-4 [&>*]:py-5">
        <form id="crm" onsubmit={saveCrm}>
          <h3 class="font-semibold">Kontak dan tahap</h3>
          <div class="grid gap-4 sm:grid-cols-2">
            <div class="grid gap-2">
              <Label for="store-stage">Tahap</Label>
              <NativeSelect id="store-stage" name="stage" value={store.stage} class="w-full">
                {#each ['prospek', 'trial', 'aktif', 'berhenti'] as stage (stage)}
                  <option value={stage}>{stage[0].toUpperCase() + stage.slice(1)}</option>
                {/each}
              </NativeSelect>
            </div>
            {@render field('Nama kontak', 'contact_name', store.contact_name)}
            {@render field('No. HP', 'contact_phone', store.contact_phone, 'tel')}
            {@render field('Follow-up berikutnya', 'next_follow_up', store.next_follow_up ?? '', 'date')}
          </div>
          <Button type="submit" class="justify-self-start">Simpan CRM</Button>
        </form>

        <form id="plan" onsubmit={savePlan}>
          <h3 class="font-semibold">Paket</h3>
          <div class="grid gap-4 sm:grid-cols-2">
            <div class="grid gap-2">
              <Label for="store-plan">Paket</Label>
              <NativeSelect id="store-plan" name="plan" value={store.plan} class="w-full">
                <option value="warung">Warung (gratis, 2 akun)</option>
                <option value="toko">Toko (cloud, 5 akun)</option>
                <option value="juragan">Juragan (cloud, akun tanpa batas)</option>
              </NativeSelect>
            </div>
            {@render field('Berlaku sampai (kosong = tanpa batas)', 'expires', inputDate(lastDay(store)), 'date')}
          </div>
          <Button type="submit" class="justify-self-start">Simpan paket</Button>
        </form>

        <section id="ppob">
          <div class="flex flex-wrap items-center justify-between gap-2">
            <h3 class="font-semibold">
              PPOB online <Badge class={store.ppob_enabled ? TONE.ok : TONE.warn}>{store.ppob_enabled ? 'Aktif' : 'Mati'}</Badge>
            </h3>
            <Button variant="outline" size="sm" onclick={togglePpob}>{store.ppob_enabled ? 'Matikan PPOB' : 'Nyalakan PPOB'}</Button>
          </div>
          <p>Saldo toko: <strong class="tabular-nums">{rupiah(store.ppob_balance)}</strong></p>
          <form id="topup" class="grid gap-3 sm:grid-cols-[1fr_1fr_auto]" onsubmit={topup}>
            <Input name="amount" type="number" step="1" required placeholder="Nominal, mis. 100000" aria-label="Nominal isi saldo" />
            <Input name="note" placeholder="Catatan, mis. transfer BCA" aria-label="Catatan isi saldo" />
            <Button type="submit">Isi saldo</Button>
          </form>
          <ul id="ledger" class="grid gap-2 text-sm">
            {#each ledger as entry (entry.id)}
              <li class="flex justify-between gap-3">
                <span class="min-w-0 break-words">
                  {{ topup: 'Isi saldo', purchase: 'Pembelian', refund: 'Pengembalian' }[entry.kind]}
                  <span class="text-muted-foreground block text-xs">{new Date(entry.created_at).toLocaleString('id-ID')} · {entry.note}</span>
                </span>
                <span class="text-right tabular-nums">
                  {rupiah(entry.amount)}
                  <span class="text-muted-foreground block text-xs">sisa {rupiah(entry.balance_after)}</span>
                </span>
              </li>
            {:else}
              <li class="text-muted-foreground">Belum ada mutasi saldo.</li>
            {/each}
          </ul>
        </section>

        <section>
          <h3 class="font-semibold">Riwayat follow-up</h3>
          <form id="note" class="grid gap-3" onsubmit={addNote}>
            <Textarea name="body" rows={3} required aria-label="Catatan baru" placeholder="Tulis hasil follow-up…" />
            <Button type="submit" class="justify-self-start">Tambah catatan</Button>
          </form>
          <ul id="notes" class="grid gap-2 text-sm">
            {#each notes as note, i (i)}
              <li class="bg-muted rounded-lg px-3 py-2">
                <span class="text-muted-foreground block text-xs">{date(note.created_at)}</span>
                <span class="break-words whitespace-pre-wrap">{note.body}</span>
              </li>
            {/each}
          </ul>
        </section>

        <section>
          <h3 class="font-semibold">Versi backup lama</h3>
          <ul id="backups" class="grid gap-2 text-sm">
            {#each backups as version (version.id)}
              <li class="flex flex-wrap items-center justify-between gap-2">
                {new Date(version.created_at).toLocaleString('id-ID')}: {version.products} produk, {version.sales} penjualan
                <Button variant="outline" size="sm" onclick={() => activate(version)}>Jadikan aktif</Button>
              </li>
            {:else}
              <li class="text-muted-foreground">Belum ada.</li>
            {/each}
          </ul>
        </section>

        <section>
          <h3 class="font-semibold">Akses toko</h3>
          <div class="flex flex-wrap gap-2">
            <Button variant="outline" onclick={toggle}>{store.is_active ? 'Nonaktifkan toko' : 'Aktifkan toko'}</Button>
            <Button variant="destructive" onclick={remove}>Hapus toko</Button>
          </div>
        </section>
      </div>
    {/if}
  </Sheet.Content>
</Sheet.Root>
