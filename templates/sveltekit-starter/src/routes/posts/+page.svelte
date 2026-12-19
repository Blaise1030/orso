<script>
  import { getPosts } from "../../lib/posts.js";
</script>

<svelte:head><title>Posts</title></svelte:head>

<h1>Posts</h1>
<ul class="posts">
  {#each getPosts() as post (post.slug)}
    <li>
      <a href="/posts/{post.slug}/">{post.title}</a>
      <time datetime={post.date}>{post.date}</time>
    </li>
  {/each}
</ul>
