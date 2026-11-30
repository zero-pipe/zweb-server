<template>
  <section class="app-main">
    <transition name="fade-transform" mode="out-in">
      <KeepAlive :include="cachedViews">
        <router-view :key="key" />
      </KeepAlive>
    </transition>
  </section>
</template>

<script>
export default {
  name: 'AppMain',
  computed: {
    key() {
      return this.$route.path
    },
    cachedViews() {
      return this.$store.state.tagsView.cachedViews
    }
  }
}
</script>

<style scoped>
.app-main {
  min-height: calc(100vh - 90px);
  width: 100%;
  position: relative;
  overflow: hidden;
  background: #f8f9fa;
}
.fixed-header + .app-main {
  padding-top: 50px;
}
</style>
