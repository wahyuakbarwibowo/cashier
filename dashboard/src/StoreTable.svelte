<script>
  import { Badge } from '$lib/components/ui/badge';
  import { Button } from '$lib/components/ui/button';
  import * as Table from '$lib/components/ui/table';
  import { date, isDue, isExpiring, lastDay, STAGE_TONE, TONE } from '$lib/data.svelte.js';
  import Empty from './Empty.svelte';
  import StoreSheet from './StoreSheet.svelte';

  let { stores, empty } = $props();
  let selected = $state(null); // id toko
</script>

{#if stores.length}
  <div class="overflow-hidden rounded-xl border">
    <Table.Root>
      <Table.Header>
        <Table.Row>
          {#each ['Toko', 'Paket', 'Tahap', 'Follow-up', 'Akun', 'Produk', 'Login terakhir', 'Backup terakhir'] as head (head)}
            <Table.Head>{head}</Table.Head>
          {/each}
          <Table.Head><span class="sr-only">Aksi</span></Table.Head>
        </Table.Row>
      </Table.Header>
      <Table.Body>
        {#each stores as store (store.id)}
          <Table.Row>
            <Table.Cell class="font-medium">
              {store.name}
              {#if !store.is_active}<Badge class={TONE.bad}>nonaktif</Badge>{/if}
            </Table.Cell>
            <Table.Cell>
              <Badge variant="outline" class={isExpiring(store) ? TONE.bad : store.plan === 'warung' ? '' : TONE.paid}>
                <span class="capitalize">{store.plan}</span>{store.plan_expires_at ? ` s.d. ${date(lastDay(store))}` : ''}
              </Badge>
            </Table.Cell>
            <Table.Cell><Badge variant="outline" class={['capitalize', STAGE_TONE[store.stage]]}>{store.stage}</Badge></Table.Cell>
            <Table.Cell class={isDue(store) ? 'font-medium text-rose-600 dark:text-rose-400' : ''}>{date(store.next_follow_up)}</Table.Cell>
            <Table.Cell class="tabular-nums">{store.users}</Table.Cell>
            <Table.Cell class="tabular-nums">{store.products}</Table.Cell>
            <Table.Cell>{date(store.last_login_at)}</Table.Cell>
            <Table.Cell>{date(store.last_backup_at)}</Table.Cell>
            <Table.Cell class="bg-background sticky right-0 text-right">
              <Button variant="outline" size="sm" onclick={() => (selected = store.id)}>Kelola</Button>
            </Table.Cell>
          </Table.Row>
        {/each}
      </Table.Body>
    </Table.Root>
  </div>
{:else}
  <Empty text={empty} />
{/if}
<StoreSheet bind:id={selected} />
