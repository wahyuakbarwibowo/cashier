<script>
  import { Badge } from '$lib/components/ui/badge';
  import { Button } from '$lib/components/ui/button';
  import * as Table from '$lib/components/ui/table';
  import { api, attempt, data, date, refresh } from '$lib/data.svelte.js';
  import Empty from './Empty.svelte';

  const restore = (item) => attempt(async () => {
    await api('POST', `/admin/${item.kind}/${item.id}/restore`);
    await refresh();
  }, `${item.name} dipulihkan.`);
</script>

{#if data.deleted.length}
  <div class="overflow-hidden rounded-xl border">
    <Table.Root>
      <Table.Header>
        <Table.Row>
          <Table.Head>Jenis</Table.Head><Table.Head>Nama</Table.Head><Table.Head>Dihapus</Table.Head>
          <Table.Head><span class="sr-only">Aksi</span></Table.Head>
        </Table.Row>
      </Table.Header>
      <Table.Body>
        {#each data.deleted as item (item.kind + item.id)}
          <Table.Row>
            <Table.Cell><Badge variant="outline">{item.kind === 'stores' ? 'Toko' : 'Akun'}</Badge></Table.Cell>
            <Table.Cell class="font-medium">{item.name}</Table.Cell>
            <Table.Cell>{date(item.deleted_at)}</Table.Cell>
            <Table.Cell class="text-right"><Button variant="outline" size="sm" onclick={() => restore(item)}>Pulihkan</Button></Table.Cell>
          </Table.Row>
        {/each}
      </Table.Body>
    </Table.Root>
  </div>
{:else}
  <Empty text="Tidak ada data terhapus." />
{/if}
