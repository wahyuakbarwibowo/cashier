<script>
  import { Badge } from '$lib/components/ui/badge';
  import { Button } from '$lib/components/ui/button';
  import * as Card from '$lib/components/ui/card';
  import * as Table from '$lib/components/ui/table';
  import { api, ask, attempt, data, rupiah, TONE } from '$lib/data.svelte.js';
  import Empty from './Empty.svelte';

  const STATUS = { pending: ['Diproses', TONE.warn], success: ['Berhasil', TONE.ok], failed: ['Gagal', TONE.bad] };
  let ppob = $state(null);
  const load = async () => { ppob = await api('GET', '/admin/ppob'); };
  attempt(load);

  const storeBalance = $derived(data.stores.reduce((sum, s) => sum + s.ppob_balance, 0));
  // Saldo toko dibayar dari deposit; bila deposit lebih kecil, transaksi toko bisa ditolak.
  const short = $derived(ppob?.deposit !== undefined && ppob.deposit < storeBalance);
  const stats = $derived(ppob && [
    ['Deposit Digiflazz', ppob.deposit === undefined ? 'Tidak terbaca' : rupiah(ppob.deposit), short],
    ['Total saldo toko', rupiah(storeBalance)],
    ['Margin per transaksi', rupiah(ppob.margin)],
    ['Produk aktif', ppob.products],
  ]);

  async function resolve(item, status) {
    const success = status === 'success';
    const sn = await ask({
      title: success ? 'Tandai berhasil?' : 'Tandai gagal?', confirm: success ? 'Tandai berhasil' : 'Tandai gagal', danger: !success,
      label: success ? 'SN / token dari panel Digiflazz' : undefined,
      description: `${item.product_name} ke ${item.customer_no}. Cek dulu statusnya di panel Digiflazz.${success ? '' : ` ${rupiah(item.price)} dikembalikan ke saldo toko.`}`,
    });
    if (sn) attempt(async () => {
      await api('POST', `/admin/ppob/transactions/${item.id}/resolve`, { status, sn: success ? sn : '' });
      await load();
    }, 'Status transaksi disimpan.');
  }
</script>

{#if !ppob}
  <p class="text-muted-foreground">Memuat…</p>
{:else}
  {#if !ppob.configured}
    <p class="rounded-xl border p-4 text-sm">Digiflazz belum dihubungkan. Isi kredensialnya di file env server, lalu restart API (lihat docs/setup-server.md).</p>
  {:else}
    {#if ppob.testing}
      <p class={['rounded-xl p-4 text-sm font-medium', TONE.warn]}>Mode uji: transaksi tidak benar-benar dikirim dan deposit tidak terpotong.</p>
    {/if}
    <div class="grid grid-cols-2 gap-4 xl:grid-cols-4">
      {#each stats as [label, value, warn] (label)}
        <Card.Root class="gap-1">
          <Card.Header><Card.Description>{label}</Card.Description></Card.Header>
          <Card.Content class={['text-xl font-semibold tabular-nums', warn && 'text-rose-600 dark:text-rose-400']}>{value}</Card.Content>
        </Card.Root>
      {/each}
    </div>
    {#if short}
      <p class="text-sm text-rose-600 dark:text-rose-400">Deposit lebih kecil dari total saldo toko. Isi deposit supaya transaksi toko tidak ditolak.</p>
    {/if}
  {/if}
  {#if ppob.transactions.length}
    <div class="overflow-hidden rounded-xl border">
      <Table.Root>
        <Table.Header>
          <Table.Row>
            {#each ['Waktu', 'Toko', 'Produk', 'Tujuan', 'Harga', 'Status', 'SN / keterangan'] as head (head)}<Table.Head>{head}</Table.Head>{/each}
            <Table.Head><span class="sr-only">Aksi</span></Table.Head>
          </Table.Row>
        </Table.Header>
        <Table.Body>
          {#each ppob.transactions as item (item.id)}
            <Table.Row>
              <Table.Cell>{new Date(item.created_at).toLocaleString('id-ID')}</Table.Cell>
              <Table.Cell>{item.store_name}</Table.Cell>
              <Table.Cell class="font-medium">{item.product_name}{item.testing ? ' (uji)' : ''}</Table.Cell>
              <Table.Cell>{item.customer_no}</Table.Cell>
              <Table.Cell class="tabular-nums">{rupiah(item.price)}</Table.Cell>
              <Table.Cell><Badge class={STATUS[item.status][1]}>{STATUS[item.status][0]}</Badge></Table.Cell>
              <Table.Cell>{item.sn || item.message}</Table.Cell>
              <Table.Cell class="bg-background sticky right-0">
                {#if item.status === 'pending'}
                  <div class="flex justify-end gap-2">
                    <Button variant="outline" size="sm" onclick={() => resolve(item, 'success')}>Berhasil</Button>
                    <Button variant="outline" size="sm" onclick={() => resolve(item, 'failed')}>Gagal</Button>
                  </div>
                {/if}
              </Table.Cell>
            </Table.Row>
          {/each}
        </Table.Body>
      </Table.Root>
    </div>
  {:else}
    <Empty text="Belum ada transaksi PPOB." />
  {/if}
{/if}
