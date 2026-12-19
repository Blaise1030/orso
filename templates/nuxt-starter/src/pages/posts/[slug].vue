<script setup>
const { slug } = useRoute().params;
const { data: post } = await useAsyncData(`post-${slug}`, () => queryCollection("posts").path(`/posts/${slug}`).first());
if (!post.value) throw createError({ statusCode: 404, statusMessage: "Post not found", fatal: true });
useHead({ title: post.value.title });
</script>

<template>
  <article>
    <h1>{{ post.title }}</h1>
    <time :datetime="post.date">{{ post.date }}</time>
    <ContentRenderer :value="post" class="prose" />
  </article>
</template>
