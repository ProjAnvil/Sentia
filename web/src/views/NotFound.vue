<template>
  <!-- Route-level 404 (review P1): rendered inside Layout so logged-in users keep the sidebar;
       the auth guard still sends anonymous visitors to /login before this page mounts. -->
  <div class="min-h-[60vh] flex items-center justify-center px-4">
    <NotFoundState
      :title="t('common.notFound')"
      :desc="t('common.notFoundDesc')"
      :back-to="{ text: t('common.backHome'), to: '/' }"
      :alert="false"
    />
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import NotFoundState from '../ui/NotFoundState.vue'

const { t } = useI18n()
</script>
