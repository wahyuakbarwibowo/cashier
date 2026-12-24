<script>
  import * as Card from '$lib/components/ui/card';
  import { data, isDue, isExpiring } from '$lib/data.svelte.js';
  import StoreTable from './StoreTable.svelte';

  const count = (list, test) => list.filter(test).length;
  const stats = $derived([
    ['Toko', data.stores.length, '#toko'],
    ['Toko aktif (CRM)', count(data.stores, (s) => s.stage === 'aktif'), '#toko'],
    ['Trial', count(data.stores, (s) => s.stage === 'trial'), '#toko'],
    ['Paket berbayar', count(data.stores, (s) => s.plan !== 'warung'), '#toko'],
    ['Akun', data.accounts.length, '#akun'],
    ['Menunggu persetujuan', count(data.accounts, (a) => !a.is_approved && a.is_active), '#akun', true],
  ]);
</script>

<div class="grid grid-cols-2 gap-4 lg:grid-cols-3 2xl:grid-cols-6">
  {#each stats as [label, value, href, attention] (label)}
    <a {href} class="group focus-visible:outline-ring rounded-xl focus-visible:outline-2">
      <Card.Root class="group-hover:ring-foreground/25 h-full gap-1 transition">
        <Card.Header><Card.Description>{label}</Card.Description></Card.Header>
        <Card.Content class={['text-3xl font-semibold tabular-nums', attention && value && 'text-rose-600 dark:text-rose-400']}>{value}</Card.Content>
      </Card.Root>
    </a>
  {/each}
</div>
<section class="grid min-w-0 gap-3">
  <h2 class="font-semibold">Perlu di-follow-up</h2>
  <StoreTable stores={data.stores.filter(isDue)} empty="Tidak ada jadwal yang jatuh tempo." />
</section>
<section class="grid min-w-0 gap-3">
  <h2 class="font-semibold">Paket segera habis</h2>
  <StoreTable stores={data.stores.filter(isExpiring)} empty="Tidak ada paket yang habis dalam 7 hari." />
</section>
