<template>
  <AppShell title="意见反馈" back nav="me">
    <view class="wrap col" style="gap: 16px">
      <view class="surface col form">
        <view class="col" style="gap: 8px">
          <text class="t14 b">反馈类型</text>
          <view class="chips">
            <view v-for="c in CATS" :key="c.key" class="chip press" :class="{ on: category === c.key }" @tap="category = c.key">{{ c.text }}</view>
          </view>
        </view>
        <view class="col" style="gap: 8px">
          <text class="t14 b">说说遇到的情况</text>
          <textarea v-model="content" class="note t14" maxlength="1000" placeholder="在哪个页面、做了什么、看到了什么提示。投诉商家请写上订单号" placeholder-class="placeholder" />
        </view>
        <view class="col" style="gap: 8px">
          <text class="t14 b">截图（选填）</text>
          <view class="pics">
            <view v-for="(p, i) in pics" :key="p.path" class="pic">
              <image :src="p.path" mode="aspectFill" class="pic-img" />
              <text class="pic-del t12" @tap="pics.splice(i, 1)">删除</text>
            </view>
            <view v-if="pics.length < 4" class="pic add press" @tap="addPics">
              <text class="tl faint">+</text>
            </view>
          </view>
        </view>
        <text class="t12 muted">平台会在消息通知里回复你。订单里的问题，先在订单消息里和店铺沟通会更快。</text>
      </view>
      <view class="cta press" :class="{ disabled: busy }" @tap="submit">{{ busy ? '提交中' : '提交' }}</view>

      <view v-if="list.length" class="col" style="gap: 12px">
        <text class="t14 b">我的反馈</text>
        <view v-for="f in list" :key="f.id" class="surface col fb">
          <view class="row" style="gap: 8px; align-items: center">
            <text class="badge">{{ catName(f.category) }}</text>
            <text class="t12 muted grow">{{ dateTime(f.created_at) }}</text>
            <text class="t12" :class="f.status === 'replied' ? 'ok' : 'muted'">{{ f.status === 'replied' ? '已回复' : '处理中' }}</text>
          </view>
          <text class="t14 content">{{ f.content }}</text>
          <view v-if="f.images.length" class="pics">
            <image v-for="u in f.images" :key="u" :src="u" mode="aspectFill" class="thumb" @tap="preview(f.images, u)" />
          </view>
          <view v-if="f.reply" class="reply col">
            <text class="t12 b">平台回复</text>
            <text class="t14 content">{{ f.reply }}</text>
          </view>
        </view>
        <view v-if="hasMore" class="btn press" style="height: 40px" @tap="more">加载更多</view>
      </view>
    </view>
  </AppShell>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import { onShow } from '@dcloudio/uni-app'
import AppShell from '@/components/AppShell.vue'
import { api, type Feedback, type FeedbackCategory } from '@/api'
import { dateTime } from '@/utils/format'
import { requireLogin } from '@/utils/nav'
import { toastError } from '@/utils/request'
import { chooseImages, uploadImage, type PickedImage } from '@/utils/upload'

const CATS: { key: FeedbackCategory; text: string }[] = [
  { key: 'bug', text: '功能问题' },
  { key: 'suggest', text: '建议' },
  { key: 'complaint', text: '投诉' },
  { key: 'other', text: '其他' },
]
const catName = (k: FeedbackCategory) => CATS.find((c) => c.key === k)?.text || k

const category = ref<FeedbackCategory>('bug')
const content = ref('')
const pics = ref<PickedImage[]>([])
const busy = ref(false)
const list = ref<Feedback[]>([])
const hasMore = ref(false)

async function addPics() {
  pics.value.push(...(await chooseImages(4 - pics.value.length)))
}

function preview(urls: string[], current: string) {
  uni.previewImage({ urls, current })
}

async function load() {
  try {
    const r = await api.myFeedback()
    list.value = r.items || []
    hasMore.value = r.has_more
  } catch (e) {
    toastError(e)
  }
}

async function more() {
  const last = list.value[list.value.length - 1]
  if (!last) return
  try {
    const r = await api.myFeedback(last.id)
    list.value.push(...(r.items || []))
    hasMore.value = r.has_more
  } catch (e) {
    toastError(e)
  }
}

async function submit() {
  if (busy.value) return
  if (content.value.trim().length < 5) return uni.showToast({ title: '请多写几个字，说清楚遇到了什么', icon: 'none' })
  busy.value = true
  try {
    const images: string[] = []
    for (const p of pics.value) images.push(await uploadImage(p))
    const f = await api.submitFeedback({ category: category.value, content: content.value, images })
    list.value.unshift(f)
    content.value = ''
    pics.value = []
    uni.showToast({ title: '已提交，感谢反馈', icon: 'none' })
  } catch (e) {
    toastError(e)
  } finally {
    busy.value = false
  }
}

onShow(() => {
  if (requireLogin()) load()
})
</script>

<style scoped>
.form {
  padding: 16px;
  gap: 20px;
}
.chips {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}
.note {
  width: 100%;
  height: 120px;
  padding: 10px 12px;
  border-radius: 10px;
  background: var(--s2);
  box-shadow: inset 0 0 0 var(--hair) var(--s6);
  box-sizing: border-box;
}
.pics {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}
.pic {
  position: relative;
  width: 80px;
  height: 80px;
  border-radius: 8px;
  overflow: hidden;
  background: var(--s3);
}
.pic.add {
  display: flex;
  align-items: center;
  justify-content: center;
  box-shadow: inset 0 0 0 var(--hair) var(--s6);
}
.pic-img {
  width: 80px;
  height: 80px;
}
.pic-del {
  position: absolute;
  left: 0;
  right: 0;
  bottom: 0;
  text-align: center;
  background: rgba(0, 0, 0, 0.5);
  color: #ffffff;
}
.fb {
  padding: 14px 16px;
  gap: 8px;
}
.badge {
  padding: 1px 8px;
  border-radius: 6px;
  background: var(--s3);
  font-size: 12px;
}
.content {
  white-space: pre-wrap;
  word-break: break-all;
}
.thumb {
  width: 56px;
  height: 56px;
  border-radius: 6px;
}
.reply {
  padding: 10px 12px;
  border-radius: 10px;
  background: var(--s2);
  gap: 4px;
}
.ok {
  color: #1a7f37;
}
</style>
