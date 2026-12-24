<script>
  import * as Sidebar from '$lib/components/ui/sidebar';
  import { Toaster } from '$lib/components/ui/sonner';
  import { attempt, data, refresh } from '$lib/data.svelte.js';
  import Accounts from './Accounts.svelte';
  import AppSidebar from './AppSidebar.svelte';
  import Ask from './Ask.svelte';
  import Deleted from './Deleted.svelte';
  import Login from './Login.svelte';
  import Overview from './Overview.svelte';
  import Ppob from './Ppob.svelte';
  import Stores from './Stores.svelte';

  const views = {
    ringkasan: { title: 'Ringkasan', description: 'Kondisi semua toko hari ini.', component: Overview },
    toko: { title: 'Toko & CRM', description: 'Kelola paket, kontak, dan jadwal follow-up.', component: Stores },
    ppob: { title: 'PPOB', description: 'Deposit Digiflazz dan transaksi semua toko.', component: Ppob },
    akun: { title: 'Akun', description: 'Setujui pendaftar dan atur akses.', component: Accounts },
    terhapus: { title: 'Terhapus', description: 'Toko dan akun yang dihapus masih bisa dipulihkan.', component: Deleted },
  };
  let hash = $state(location.hash.slice(1));
  const name = $derived(Object.hasOwn(views, hash) ? hash : 'ringkasan');
  const view = $derived(views[name]);

  if (data.token) attempt(refresh);
</script>

<svelte:window onhashchange={() => (hash = location.hash.slice(1))} />

{#if !data.token}
  <Login />
{:else}
  <Sidebar.Provider>
    <AppSidebar {views} current={name} />
    <Sidebar.Inset class="min-w-0">
      <header class="flex items-center gap-3 border-b px-4 py-3 md:px-6">
        <Sidebar.Trigger />
        <div>
          <h1 class="text-lg leading-tight font-semibold">{view.title}</h1>
          <p class="text-muted-foreground text-sm">{view.description}</p>
        </div>
      </header>
      <div id="view" class="grid gap-6 p-4 md:p-6">
        {#if data.loaded}
          <view.component />
        {:else}
          <p class="text-muted-foreground">Memuat…</p>
        {/if}
      </div>
    </Sidebar.Inset>
  </Sidebar.Provider>
{/if}
<Ask />
<Toaster position="top-center" richColors closeButton />
