<script>
  import { Button } from '$lib/components/ui/button';
  import * as Card from '$lib/components/ui/card';
  import { Input } from '$lib/components/ui/input';
  import { Label } from '$lib/components/ui/label';
  import { signIn, submit } from '$lib/data.svelte.js';
</script>

<main class="bg-muted/40 grid min-h-svh place-items-center p-4">
  <Card.Root class="w-full max-w-sm">
    <Card.Header>
      <img src="/favicon.png" alt="" class="mb-2 size-10 rounded-lg" />
      <Card.Title><h1 class="text-xl">AminMart Admin</h1></Card.Title>
      <Card.Description>Khusus super admin.</Card.Description>
    </Card.Header>
    <Card.Content>
      <form id="login" class="grid gap-4" onsubmit={submit(({ email, password }) => signIn(email, password))}>
        <div class="grid gap-2">
          <Label for="email">Nomor HP atau email</Label>
          <Input id="email" name="email" autocomplete="username" autocapitalize="none" required />
        </div>
        <div class="grid gap-2">
          <Label for="password">Password</Label>
          <Input id="password" name="password" type="password" autocomplete="current-password" required />
        </div>
        <Button type="submit" size="lg">Masuk</Button>
      </form>
    </Card.Content>
  </Card.Root>
</main>
