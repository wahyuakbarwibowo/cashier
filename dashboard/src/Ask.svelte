<script>
  // Pengganti prompt() dan confirm(); dipanggil lewat ask().
  import { Button } from '$lib/components/ui/button';
  import * as Dialog from '$lib/components/ui/dialog';
  import { Input } from '$lib/components/ui/input';
  import { Label } from '$lib/components/ui/label';
  import { dialog } from '$lib/data.svelte.js';

  let value = $state('');
  let shown = $state(null); // isi tetap tampil selama animasi tutup
  const mismatch = $derived(Boolean(shown?.match) && value.trim() !== shown.match.trim());

  $effect(() => {
    if (!dialog.current) return;
    shown = dialog.current;
    value = shown.value ?? '';
  });

  function close(result) {
    dialog.current?.resolve(result);
    dialog.current = null;
  }
</script>

<Dialog.Root bind:open={() => Boolean(dialog.current), (open) => open || close(null)}>
  <Dialog.Content>
    {#if shown}
      <form id="ask" class="grid gap-4" onsubmit={(event) => { event.preventDefault(); if (!mismatch) close(shown.label ? value.trim() : true); }}>
        <Dialog.Header>
          <Dialog.Title>{shown.title}</Dialog.Title>
          <Dialog.Description>{shown.description}</Dialog.Description>
        </Dialog.Header>
        {#if shown.label}
          <div class="grid gap-2">
            <Label for="ask-value">{shown.label}</Label>
            <Input id="ask-value" name="value" type={shown.type ?? 'text'} autocomplete="off" required bind:value />
          </div>
        {/if}
        <Dialog.Footer>
          <Button variant="outline" onclick={() => close(null)}>Batal</Button>
          <Button type="submit" variant={shown.danger ? 'destructive' : 'default'} disabled={mismatch}>{shown.confirm}</Button>
        </Dialog.Footer>
      </form>
    {/if}
  </Dialog.Content>
</Dialog.Root>
