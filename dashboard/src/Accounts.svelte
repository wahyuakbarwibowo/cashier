<script>
  import Ellipsis from '@lucide/svelte/icons/ellipsis';
  import { Badge } from '$lib/components/ui/badge';
  import { Button } from '$lib/components/ui/button';
  import * as Menu from '$lib/components/ui/dropdown-menu';
  import { Input } from '$lib/components/ui/input';
  import { NativeSelect } from '$lib/components/ui/native-select';
  import * as Table from '$lib/components/ui/table';
  import { api, ask, attempt, contactOf, data, date, refresh, TONE } from '$lib/data.svelte.js';
  import Empty from './Empty.svelte';

  let query = $state('');
  const storeName = (id) => data.stores.find((s) => s.id === id)?.name;
  const found = $derived(data.accounts.filter((a) =>
    [a.full_name, contactOf(a), a.role, storeName(a.store_id)].join(' ').toLowerCase().includes(query.toLowerCase())));
  const nameOf = (account) => account.full_name || contactOf(account);

  const patch = (account, changes, success) => attempt(async () => {
    await api('PATCH', `/profiles/${account.id}`, changes);
    await refresh();
  }, success);

  async function changePassword(account) {
    const password = await ask({
      title: 'Ganti password', confirm: 'Ganti password', label: 'Password baru (min 8, huruf dan angka)',
      description: `${nameOf(account)} harus masuk ulang di semua perangkatnya.`,
    });
    if (password) attempt(() => api('PUT', `/profiles/${account.id}/password`, { password }), 'Password diganti.');
  }

  async function changePhone(account) {
    const phone = await ask({
      title: 'Ganti nomor HP', confirm: 'Simpan', label: 'Nomor HP baru', type: 'tel', value: account.phone,
      description: `Nomor ini dipakai ${nameOf(account)} untuk masuk.`,
    });
    if (phone) patch(account, { phone }, 'Nomor HP diganti.');
  }

  async function remove(account) {
    const yes = await ask({
      title: `Hapus akun ${nameOf(account)}?`, confirm: 'Hapus', danger: true,
      description: 'Akun langsung kehilangan akses. Datanya tetap tersimpan dan bisa dipulihkan.',
    });
    if (yes) attempt(async () => {
      await api('DELETE', `/profiles/${account.id}`);
      await refresh();
    }, 'Akun dihapus.');
  }

  function approveInto(account, choice) {
    const [store_id, role] = choice.split(' ');
    patch(account, { store_id, role, is_approved: true }, 'Akun disetujui.');
  }
</script>

<Input type="search" placeholder="Cari nama, nomor HP, toko…" aria-label="Cari akun" class="max-w-xs" bind:value={query} />
{#if found.length}
  <div class="overflow-hidden rounded-xl border">
    <Table.Root>
      <Table.Header>
        <Table.Row>
          {#each ['Akun', 'Peran', 'Toko', 'Status', 'Login terakhir'] as head (head)}<Table.Head>{head}</Table.Head>{/each}
          <Table.Head><span class="sr-only">Aksi</span></Table.Head>
        </Table.Row>
      </Table.Header>
      <Table.Body>
        {#each found as account (account.id)}
          <Table.Row>
            <Table.Cell>
              <div class="font-medium">{account.full_name || '–'}</div>
              <div class="text-muted-foreground text-xs">{contactOf(account)}</div>
            </Table.Cell>
            <Table.Cell class="capitalize">{account.role.replace('_', ' ')}</Table.Cell>
            <Table.Cell>{storeName(account.store_id) ?? '–'}</Table.Cell>
            <Table.Cell>
              {#if !account.is_active}<Badge class={TONE.bad}>Nonaktif</Badge>
              {:else if account.is_approved}<Badge class={TONE.ok}>Aktif</Badge>
              {:else}<Badge class={TONE.warn}>Menunggu</Badge>{/if}
            </Table.Cell>
            <Table.Cell>{date(account.last_login_at)}</Table.Cell>
            <Table.Cell class="bg-background sticky right-0">
              {#if account.role !== 'super_admin'}
                <div class="flex items-center justify-end gap-2">
                  {#if !account.is_approved && storeName(account.store_id)}
                    <Button size="sm" onclick={() => patch(account, { is_approved: true }, 'Akun disetujui.')}>Setujui</Button>
                  {:else if !account.is_approved}
                    <!-- Pendaftar mandiri belum punya toko (atau tokonya dihapus); pilih toko sekaligus menyetujui. -->
                    <NativeSelect size="sm" aria-label="Setujui ke toko" value="" onchange={(event) => approveInto(account, event.currentTarget.value)}>
                      <option value="" disabled>Setujui sebagai…</option>
                      {#each data.stores as store (store.id)}
                        <option value="{store.id} admin">admin di {store.name}</option>
                        <option value="{store.id} kasir">kasir di {store.name}</option>
                      {/each}
                    </NativeSelect>
                  {/if}
                  <Menu.Root>
                    <Menu.Trigger>
                      {#snippet child({ props })}
                        <Button variant="ghost" size="icon-sm" aria-label="Aksi untuk {nameOf(account)}" {...props}><Ellipsis /></Button>
                      {/snippet}
                    </Menu.Trigger>
                    <Menu.Content align="end" class="w-44">
                      <Menu.Item onSelect={() => changePassword(account)}>Ganti password</Menu.Item>
                      <Menu.Item onSelect={() => changePhone(account)}>Ganti nomor HP</Menu.Item>
                      <Menu.Item onSelect={() => patch(account, { is_active: !account.is_active }, account.is_active ? 'Akun dinonaktifkan.' : 'Akun diaktifkan.')}>
                        {account.is_active ? 'Nonaktifkan' : 'Aktifkan'}
                      </Menu.Item>
                      <Menu.Separator />
                      <Menu.Item variant="destructive" onSelect={() => remove(account)}>Hapus</Menu.Item>
                    </Menu.Content>
                  </Menu.Root>
                </div>
              {/if}
            </Table.Cell>
          </Table.Row>
        {/each}
      </Table.Body>
    </Table.Root>
  </div>
{:else}
  <Empty text="Tidak ada akun yang cocok." />
{/if}
