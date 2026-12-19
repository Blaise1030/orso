<script setup>
useHead({ title: "Posts" });
const { data: posts } = await useAsyncData("posts", () => queryCollection("posts").order("date", "DESC").all());
</script>

<template>
  <h1>Posts</h1>
  <ul class="posts">
    <li v-for="post in posts" :key="post.path">
      <NuxtLink :to="`${post.path}/`">{{ post.title }}</NuxtLink>
      <time :datetime="post.date">{{ post.date }}</time>
    </li>
  </ul>
</template>
