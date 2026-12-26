<template>
  <view class="shell">
    <!-- 电脑端（≥1024）：顶部导航 -->
    <view class="topnav">
      <view class="topnav-in">
        <view class="brand tl b press" @tap="switchTab('/pages/index/index')">
          <view class="brand-mark"><Icon name="logo" :size="16" color="#FFFFFF" :width="2" /></view>
          <text>{{ APP_NAME }}</text>
        </view>
        <view class="topnav-links">
          <view
            v-for="t in desktopTabs"
            :key="t.key"
            class="topnav-link t14 press"
            :class="{ on: current === t.key }"
            @tap="switchTab(t.url)"
          >
            <text>{{ t.text }}</text>
            <view v-if="t.key === 'messages' && unread > 0" class="dot" />
          </view>
        </view>
        <view class="grow" />
        <view v-if="auth.user" class="row press" style="gap: 8px" @tap="switchTab('/pages/me/me')">
          <view class="mini-avatar t12 b">{{ initial }}</view>
          <text class="t14">{{ name }}</text>
        </view>
        <view v-else class="btn dark-btn small press" @tap="goLogin()">登录</view>
      </view>
    </view>

    <!-- 手机和平板：页面标题栏 -->
    <view v-if="title" class="mhead">
      <view v-if="back" class="mhead-back press" @tap="goBack"><Icon name="back" /></view>
      <view v-else style="width: 8px" />
      <view class="col grow">
        <text class="t14 b ellipsis">{{ title }}</text>
        <text v-if="sub" class="t12 muted ellipsis">{{ sub }}</text>
      </view>
      <slot name="head-right" />
    </view>

    <view class="shell-body">
      <slot />
    </view>

    <!-- #ifdef H5 -->
    <!-- 网页底部的备案号（国内网站必须显示 ICP 备案号）。没配置时不显示 -->
    <view v-if="tab && (site?.icp_no || site?.police_no)" class="beian t12">
      <a v-if="site.icp_no" href="https://beian.miit.gov.cn/" target="_blank" rel="noopener">{{ site.icp_no }}</a>
      <a v-if="site.police_no" :href="'https://beian.mps.gov.cn/#/query/webSearch?code=' + site.police_code" target="_blank" rel="noopener">{{
        site.police_no
      }}</a>
    </view>
    <!-- #endif -->

    <!-- 手机和平板：底部操作栏（例如下单页的合计和付款按钮） -->
    <view v-if="$slots.bar" class="bar" :class="{ 'with-tab': !!tab }">
      <view class="bar-in"><slot name="bar" /></view>
    </view>

    <!-- 手机和平板：底部导航 -->
    <view v-if="tab" class="tabbar">
      <view v-for="t in TABS" :key="t.key" class="tab press" :class="{ on: tab === t.key }" @tap="tab !== t.key && switchTab(t.url)">
        <view class="tab-icon">
          <Icon :name="ICONS[t.key]" :size="22" :color="tab === t.key ? '#1C2024' : '#8B8D98'" :width="tab === t.key ? 2 : 1.75" />
          <view v-if="t.key === 'messages' && unread > 0" class="dot" />
        </view>
        <text class="t12">{{ t.text }}</text>
      </view>
    </view>

    <view class="bottom-space" :class="{ 'has-tab': !!tab, 'has-bar': !!$slots.bar }" />
  </view>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { onShow } from '@dcloudio/uni-app'
import Icon from './Icon.vue'
import { APP_NAME } from '@/config'
import { api } from '@/api'
import { auth, displayName } from '@/utils/auth'
import { loadSite, site } from '@/utils/site'
import { TABS, back as navBack, goLogin, switchTab, type TabKey } from '@/utils/nav'

const props = defineProps<{
  title?: string
  sub?: string
  tab?: TabKey
  // 电脑端顶部导航高亮哪一项，默认等于 tab
  nav?: TabKey
  back?: boolean
}>()

const ICONS: Record<TabKey, string> = { home: 'home', orders: 'orders', messages: 'message', me: 'user' }
const desktopTabs = TABS.filter((t) => t.key !== 'me').map((t) => (t.key === 'orders' ? { ...t, text: '我的订单' } : t))
const current = computed(() => props.nav || props.tab || '')
const name = computed(() => displayName(auth.user))
const initial = computed(() => name.value.slice(0, 1))

const unread = ref(0)
// #ifdef H5
if (props.tab) loadSite()
// #endif
onShow(() => {
  if (!auth.refresh) {
    unread.value = 0
    return
  }
  api
    .unreadCount()
    .then((r) => (unread.value = r.count))
    .catch(() => {})
})

function goBack() {
  navBack()
}
</script>

<style lang="scss">
.shell {
  min-height: 100vh;
  display: flex;
  flex-direction: column;
  background: var(--s2);
}
.shell-body {
  flex: 1;
  min-width: 0;
}
.beian {
  display: flex;
  flex-wrap: wrap;
  justify-content: center;
  gap: 4px 16px;
  padding: 16px var(--gut, 16px) 8px;
}
.beian a {
  color: var(--s9);
  text-decoration: none;
}

.topnav {
  display: none;
  position: sticky;
  top: 0;
  z-index: 20;
  height: 64px;
  background: #ffffff;
  box-shadow: inset 0 calc(-1 * var(--hair)) 0 var(--s6);
}
.topnav-in {
  height: 64px;
  padding: 0 var(--gut);
  display: flex;
  align-items: center;
  gap: 32px;
}
.brand {
  display: flex;
  align-items: center;
  gap: 8px;
  flex: none;
}
.brand-mark {
  width: 28px;
  height: 28px;
  border-radius: 8px;
  background: var(--s12);
  display: flex;
  align-items: center;
  justify-content: center;
}
.topnav-links {
  display: flex;
  gap: 24px;
}
.topnav-link {
  position: relative;
  color: var(--s11);
  display: flex;
  align-items: center;
  gap: 4px;
}
.topnav-link.on {
  color: var(--s12);
  font-weight: 600;
}
.mini-avatar {
  width: 32px;
  height: 32px;
  border-radius: 16px;
  background: var(--s3);
  display: flex;
  align-items: center;
  justify-content: center;
}
.dot {
  width: 8px;
  height: 8px;
  border-radius: 4px;
  background: var(--a9);
}

.mhead {
  position: sticky;
  top: 0;
  z-index: 20;
  padding-top: var(--status-bar-height);
  height: 56px;
  box-sizing: content-box;
  display: flex;
  align-items: center;
  gap: 4px;
  padding-left: 8px;
  padding-right: var(--gut);
  background: var(--s2);
}
.mhead-back {
  width: 44px;
  height: 44px;
  display: flex;
  align-items: center;
  justify-content: center;
}

.bar {
  position: fixed;
  left: 0;
  right: 0;
  bottom: 0;
  z-index: 20;
  padding: 12px var(--gut) calc(12px + env(safe-area-inset-bottom));
  background: #ffffff;
  box-shadow: inset 0 var(--hair) 0 var(--s6);
}
.bar.with-tab {
  bottom: calc(56px + env(safe-area-inset-bottom));
  padding-bottom: 12px;
}
.bar-in {
  max-width: 720px;
  margin: 0 auto;
  display: flex;
  align-items: center;
  gap: 16px;
}

.tabbar {
  position: fixed;
  left: 0;
  right: 0;
  bottom: 0;
  z-index: 20;
  height: 56px;
  padding-bottom: env(safe-area-inset-bottom);
  background: #ffffff;
  box-shadow: inset 0 var(--hair) 0 var(--s6);
  display: flex;
}
.tab {
  flex: 1;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 2px;
  color: var(--s9);
}
.tab.on {
  color: var(--s12);
  font-weight: 600;
}
.tab-icon {
  position: relative;
}
.tab-icon .dot {
  position: absolute;
  top: 0;
  right: -4px;
}

.bottom-space {
  flex: none;
  height: 0;
}
.bottom-space.has-tab {
  height: calc(56px + env(safe-area-inset-bottom));
}
.bottom-space.has-bar {
  height: calc(76px + env(safe-area-inset-bottom));
}
.bottom-space.has-tab.has-bar {
  height: calc(132px + env(safe-area-inset-bottom));
}

@media (min-width: 1024px) {
  .topnav {
    display: block;
  }
  .mhead,
  .bar,
  .tabbar {
    display: none;
  }
  .bottom-space.has-tab,
  .bottom-space.has-bar,
  .bottom-space.has-tab.has-bar {
    height: 0;
  }
}
</style>
