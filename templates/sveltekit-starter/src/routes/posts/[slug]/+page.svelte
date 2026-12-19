<script>
  let { data } = $props();
</script>

<svelte:head><title>{data.title}</title></svelte:head>

<article>
  <h1>{data.title}</h1>
  <time datetime={data.date}>{data.date}</time>
  <div class="prose">{@html data.html}</div>
</article>
