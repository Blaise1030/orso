<script setup>
useHead({ titleTemplate: (title) => (title ? `${title} · Starter` : "Starter"), htmlAttrs: { lang: "en" } });
</script>

<template>
  <header>
    <NuxtLink to="/" class="brand">Starter</NuxtLink>
    <nav>
      <NuxtLink to="/posts/">Posts</NuxtLink>
    </nav>
  </header>
  <main>
    <NuxtPage />
  </main>
  <footer>Made with Nuxt and Orso.</footer>
</template>
