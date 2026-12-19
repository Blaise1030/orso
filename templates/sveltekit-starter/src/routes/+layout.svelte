<script>
  import "../app.css";

  let { children } = $props();
</script>

<header>
  <a href="/" class="brand">Starter</a>
  <nav><a href="/posts/">Posts</a></nav>
</header>
<main>{@render children()}</main>
<footer>Made with SvelteKit and Orso.</footer>
