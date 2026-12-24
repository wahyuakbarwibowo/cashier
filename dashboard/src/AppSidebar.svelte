<script>
  import LayoutDashboard from '@lucide/svelte/icons/layout-dashboard';
  import LogOut from '@lucide/svelte/icons/log-out';
  import Smartphone from '@lucide/svelte/icons/smartphone';
  import Store from '@lucide/svelte/icons/store';
  import Trash from '@lucide/svelte/icons/trash-2';
  import Users from '@lucide/svelte/icons/users';
  import * as Sidebar from '$lib/components/ui/sidebar';
  import { api, data, signOut } from '$lib/data.svelte.js';

  let { views, current } = $props();
  const icons = { ringkasan: LayoutDashboard, toko: Store, ppob: Smartphone, akun: Users, terhapus: Trash };
  const pending = $derived(data.accounts.filter((a) => !a.is_approved && a.is_active).length);
  const sidebar = Sidebar.useSidebar();

  async function logout() {
    await api('POST', '/auth/logout').catch(() => {});
    signOut();
  }
</script>

<Sidebar.Root>
  <Sidebar.Header>
    <div class="flex items-center gap-2 p-2 font-semibold">
      <img src="/favicon.png" alt="" class="size-7 rounded-md" /> AminMart Admin
    </div>
  </Sidebar.Header>
  <Sidebar.Content>
    <Sidebar.Group>
      <Sidebar.Menu>
        {#each Object.entries(views) as [key, view] (key)}
          {@const Icon = icons[key]}
          <Sidebar.MenuItem>
            <Sidebar.MenuButton isActive={key === current}>
              {#snippet child({ props })}
                <a href="#{key}" aria-current={key === current ? 'page' : undefined} {...props} onclick={() => sidebar.setOpenMobile(false)}>
                  <Icon /> <span>{view.title}</span>
                </a>
              {/snippet}
            </Sidebar.MenuButton>
            {#if key === 'akun' && pending}
              <Sidebar.MenuBadge aria-label="{pending} menunggu persetujuan">{pending}</Sidebar.MenuBadge>
            {/if}
          </Sidebar.MenuItem>
        {/each}
      </Sidebar.Menu>
    </Sidebar.Group>
  </Sidebar.Content>
  <Sidebar.Footer>
    <Sidebar.Menu>
      <Sidebar.MenuItem>
        <Sidebar.MenuButton onclick={logout}><LogOut /> <span>Keluar</span></Sidebar.MenuButton>
      </Sidebar.MenuItem>
    </Sidebar.Menu>
  </Sidebar.Footer>
</Sidebar.Root>
