<script>
  let { data } = $props();
</script>

<svelte:head><title>{data.post.title}</title></svelte:head>

<article>
  <h1>{data.post.title}</h1>
  <time datetime={data.post.date}>{data.post.date}</time>
  <div class="prose">{@html data.html}</div>
</article>
