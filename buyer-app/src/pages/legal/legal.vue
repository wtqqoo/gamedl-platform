<template>
  <AppShell :title="doc.title" back>
    <view class="wrap legal">
      <text class="tx b legal-title">{{ doc.title }}</text>
      <text class="t12 muted">更新日期：{{ LEGAL_UPDATED }}</text>
      <view v-if="LEGAL_DRAFT" class="draft t12">本文为草稿，正式版本以平台上线时公布的为准。</view>
      <text class="t14 para">{{ doc.intro }}</text>
      <view v-for="s in doc.sections" :key="s.h" class="col" style="gap: 8px">
        <text class="t14 b">{{ s.h }}</text>
        <text v-for="(p, i) in s.p" :key="i" class="t14 para">{{ p }}</text>
      </view>
    </view>
  </AppShell>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { onLoad } from '@dcloudio/uni-app'
import AppShell from '@/components/AppShell.vue'
import { LEGAL_DRAFT, LEGAL_UPDATED, PRIVACY, TERMS } from '@/legal'

const which = ref<'terms' | 'privacy'>('terms')
const doc = computed(() => (which.value === 'privacy' ? PRIVACY : TERMS))

onLoad((q) => {
  which.value = q?.doc === 'privacy' ? 'privacy' : 'terms'
  uni.setNavigationBarTitle({ title: doc.value.title })
})
</script>

<style lang="scss" scoped>
.legal {
  max-width: 760px;
  margin: 0 auto;
  gap: 16px;
}
.legal-title {
  display: none;
}
.para {
  line-height: 1.7;
  color: var(--s12);
}
.draft {
  padding: 10px 12px;
  border-radius: 10px;
  background: #ffefd6;
  color: var(--a11);
}
@media (min-width: 1024px) {
  .legal {
    padding-top: 32px;
  }
  .legal-title {
    display: block;
  }
}
</style>
