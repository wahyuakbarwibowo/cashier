<script>
  import { Button } from '$lib/components/ui/button';
  import { Input } from '$lib/components/ui/input';
  import { api, data, refresh, submit } from '$lib/data.svelte.js';
  import StoreTable from './StoreTable.svelte';

  let query = $state('');
  const found = $derived(data.stores.filter((s) =>
    [s.name, s.contact_name, s.contact_phone, s.plan, s.stage].join(' ').toLowerCase().includes(query.toLowerCase())));
  const create = submit(async ({ name }, form) => {
    await api('POST', '/stores', { name: name.trim() });
    form.reset();
    await refresh();
  }, 'Toko ditambahkan.');
</script>

<div class="flex flex-wrap justify-between gap-3">
  <Input type="search" placeholder="Cari toko, kontak, paket…" aria-label="Cari toko" class="max-w-xs" bind:value={query} />
  <form id="new-store" class="flex gap-2" onsubmit={create}>
    <Input name="name" placeholder="Nama toko baru" aria-label="Nama toko baru" required />
    <Button type="submit">Tambah toko</Button>
  </form>
</div>
<StoreTable stores={found} empty={query ? 'Tidak ada toko yang cocok.' : 'Belum ada toko.'} />
