<template>
  <AppShell :title="item ? item.title : '下单'" :sub="shop ? shop.name : ''" back nav="home">
    <view class="wrap order-wrap">
      <view class="crumb t14 muted">
        <text class="press" @tap="switchTab('/pages/index/index')">首页</text>
        <text>/</text>
        <text class="press" @tap="back()">{{ shop ? shop.name : '' }}</text>
        <text>/</text>
        <text style="color: var(--s12)">{{ item ? item.title : '' }}</text>
      </view>

      <view v-if="loading" class="empty">加载中</view>
      <view v-else-if="!item || !ranks.length" class="empty col" style="align-items: center; gap: 16px">
        <text>商品不存在或已下架</text>
        <view class="btn dark-btn press" @tap="shop ? go('/pages/shop/shop?slug=' + shop.slug) : switchTab('/pages/index/index')">{{ shop ? '回店铺看看别的' : '去首页逛逛' }}</view>
      </view>
      <view v-else class="cols">
        <view class="col" style="gap: 16px; min-width: 0">
          <view class="dark journey">
            <text class="tx b">{{ ranks[from] }}</text>
            <view class="col grow" style="gap: 8px; align-items: center">
              <view class="row" style="width: 100%; gap: 4px">
                <view v-for="b in breakdown" :key="b.from" class="seg" />
              </view>
              <text class="t12 num" style="color: #b0b4ba">{{ breakdown.length }} 段，约 {{ hours }} 小时</text>
            </view>
            <text class="tx b">{{ ranks[to] }}</text>
          </view>

          <view class="surface col" style="padding: 16px; gap: 16px">
            <view v-if="servers.length" class="pickrow">
              <text class="t12 muted">区服</text>
              <view class="row" style="gap: 8px; flex-wrap: wrap">
                <view v-for="s in servers" :key="s" class="chip press" :class="{ on: s === server }" @tap="server = s">{{ s }}</view>
              </view>
            </view>
            <view class="pickrow">
              <text class="t12 muted">当前段位</text>
              <view class="ranks">
                <view
                  v-for="(r, i) in ranks.slice(0, -1)"
                  :key="r"
                  class="chip press"
                  :class="{ on: i === from, off: !fromOk(i) }"
                  @tap="pickFrom(i)"
                  >{{ r }}</view
                >
              </view>
            </view>
            <view class="pickrow">
              <text class="t12 muted">目标段位</text>
              <view class="ranks">
                <view
                  v-for="(r, j) in ranks.slice(1)"
                  :key="r"
                  class="chip press"
                  :class="{ on: j + 1 === to, off: !toOk(j + 1) }"
                  @tap="pickTo(j + 1)"
                  >{{ r }}</view
                >
              </view>
            </view>
          </view>

          <view class="surface inline-price col" style="padding: 16px; gap: 8px">
            <text class="t14 b" style="margin-bottom: 4px">价格明细</text>
            <view v-for="b in breakdown" :key="b.from" class="row between t14">
              <text class="muted">{{ b.from }}到{{ b.to }}</text>
              <text class="num">¥{{ yuan(b.cents) }}</text>
            </view>
          </view>

          <view class="surface col" style="padding: 16px; gap: 8px">
            <view class="row between" style="gap: 12px; margin-bottom: 4px; align-items: baseline">
              <text class="t14 b">游戏账号{{ item.require_account ? '' : '（选填）' }}</text>
              <text class="t12 muted">加密保存，仅接单打手可见</text>
            </view>
            <view class="acct">
              <view class="field">
                <text class="field-label">账号</text>
                <input v-model="account" class="input" placeholder="微信号或 QQ 号" placeholder-class="placeholder" />
              </view>
              <view class="field">
                <text class="field-label">密码</text>
                <input v-model="password" class="input" password placeholder="游戏登录密码" placeholder-class="placeholder" />
              </view>
            </view>
            <view class="field">
              <text class="field-label">备注</text>
              <input v-model="note" class="input" maxlength="200" placeholder="选填，如晚上 10 点后上号" placeholder-class="placeholder" />
            </view>
          </view>

          <text class="t12 muted" style="padding: 0 4px">付款后资金由平台托管，你验收后才结算给商家。24 小时无人接单自动全额退款。</text>
        </view>

        <view class="aside surface">
          <view class="row" style="gap: 12px">
            <ShopAvatar v-if="shop" :shop="shop" />
            <view class="col" style="gap: 4px">
              <text class="t14 b">{{ shop?.name }}</text>
              <text class="t12 muted">每段约 {{ item.hours_per_step }} 小时</text>
            </view>
          </view>
          <view class="col hairline-top" style="gap: 8px; padding-top: 16px">
            <text class="t14 b" style="margin-bottom: 4px">价格明细</text>
            <view v-for="b in breakdown" :key="b.from" class="row between t14">
              <text class="muted">{{ b.from }}到{{ b.to }}</text>
              <text class="num">¥{{ yuan(b.cents) }}</text>
            </view>
          </view>
          <view class="row between hairline-top" style="padding-top: 16px; align-items: baseline">
            <text class="t14 b">合计</text>
            <text class="tx b num accent">¥{{ yuan(total) }}</text>
          </view>
          <view class="cta press" :class="{ disabled: submitting }" @tap="submit">{{ submitting ? '提交中' : '提交订单并付款' }}</view>
        </view>
      </view>
    </view>

    <template v-if="item && ranks.length" #bar>
      <view class="col">
        <text class="t12 muted">合计</text>
        <text class="tx b num accent">¥{{ yuan(total) }}</text>
      </view>
      <view class="cta press grow" :class="{ disabled: submitting }" @tap="submit">{{ submitting ? '提交中' : '提交订单并付款' }}</view>
    </template>
  </AppShell>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { onLoad } from '@dcloudio/uni-app'
import AppShell from '@/components/AppShell.vue'
import ShopAvatar from '@/components/ShopAvatar.vue'
import { api, type BoostItem, type Game, type Shop } from '@/api'
import { yuan } from '@/utils/format'
import { back, go, requireLogin, switchTab } from '@/utils/nav'
import { payOrder } from '@/utils/pay'
import { toastError } from '@/utils/request'

const loading = ref(true)
const shop = ref<Shop | null>(null)
const item = ref<BoostItem | null>(null)
const game = ref<Game | null>(null)
const server = ref('')
const from = ref(0)
const to = ref(1)
const account = ref('')
const password = ref('')
const note = ref('')
const submitting = ref(false)

const ranks = computed(() => game.value?.attrs?.ranks || [])
const servers = computed(() => game.value?.attrs?.servers || [])
const price = (i: number) => item.value?.step_prices?.[ranks.value[i]]

// 和服务端同一套算法：每段价格以起始段位为键，合计是区间内每段之和。付款前以服务端订单金额为准。
const breakdown = computed(() => {
  const out: { from: string; to: string; cents: number }[] = []
  for (let i = from.value; i < to.value; i++) out.push({ from: ranks.value[i], to: ranks.value[i + 1], cents: price(i) || 0 })
  return out
})
const total = computed(() => breakdown.value.reduce((a, b) => a + b.cents, 0))
const hours = computed(() => breakdown.value.length * (item.value?.hours_per_step || 0))

function fromOk(i: number) {
  return price(i) !== undefined
}

function toOk(j: number) {
  if (j <= from.value) return false
  for (let i = from.value; i < j; i++) if (price(i) === undefined) return false
  return true
}

function pickFrom(i: number) {
  if (!fromOk(i)) return
  from.value = i
  if (!toOk(to.value)) to.value = i + 1
}

function pickTo(j: number) {
  if (toOk(j)) to.value = j
}

onLoad(async (q) => {
  const slug = String(q?.slug || '')
  const itemId = Number(q?.item || 0)
  try {
    const [s, its] = await Promise.all([api.shop(slug), api.shopItems(slug)])
    shop.value = s.shop
    item.value = (its.items || []).find((i) => i.id === itemId && i.kind !== 'companion') || null
    game.value = s.games.find((g) => g.game.id === item.value?.game_id)?.game || null
    if (servers.value.length) server.value = servers.value[0]
    const first = ranks.value.findIndex((_, i) => fromOk(i))
    if (first >= 0) {
      // 默认选中间一段，让价格明细一眼能看懂
      const mid = Math.min(Math.max(first, Math.floor((ranks.value.length - 1) / 3)), ranks.value.length - 2)
      from.value = fromOk(mid) ? mid : first
      to.value = from.value + 1
      for (let j = Math.min(from.value + 3, ranks.value.length - 1); j > from.value; j--)
        if (toOk(j)) {
          to.value = j
          break
        }
    }
  } catch (e) {
    toastError(e)
  } finally {
    loading.value = false
  }
})

async function submit() {
  if (submitting.value || !item.value) return
  if (!requireLogin()) return
  if (item.value.require_account && (!account.value.trim() || !password.value)) {
    uni.showToast({ title: '这个商品需要填写游戏账号和密码', icon: 'none' })
    return
  }
  if ((account.value.trim() && !password.value) || (!account.value.trim() && password.value)) {
    uni.showToast({ title: '账号和密码要一起填', icon: 'none' })
    return
  }
  submitting.value = true
  let orderId = 0
  try {
    const o = await api.createOrder({
      item_id: item.value.id,
      server: server.value || undefined,
      from_rank: ranks.value[from.value],
      to_rank: ranks.value[to.value],
      account: account.value.trim() ? { account: account.value.trim(), password: password.value } : undefined,
      note: note.value.trim() || undefined,
    })
    orderId = o.id
    const r = await payOrder(o.order_no, o.amount_cents, o.id)
    if (r === 'redirect') return // 已跳到支付页，付完回到订单详情
    if (r === 'paid') uni.showToast({ title: '付款成功', icon: 'success' })
  } catch (e) {
    toastError(e)
  } finally {
    submitting.value = false
  }
  if (orderId) uni.redirectTo({ url: '/pages/orders/detail?id=' + orderId })
}
</script>

<style lang="scss" scoped>
.order-wrap .crumb {
  display: none;
  gap: 8px;
  align-items: center;
}
.cols {
  display: flex;
  flex-direction: column;
  gap: 16px;
}
.aside {
  display: none;
  padding: 24px;
  flex-direction: column;
  gap: 16px;
}
.journey {
  padding: 16px 20px;
  display: flex;
  align-items: center;
  gap: 16px;
}
.journey .seg {
  flex: 1;
  height: 4px;
  border-radius: 2px;
  background: var(--a9);
}
.pickrow {
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.ranks {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 8px;
}
.acct {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 8px;
}
.inline-price {
  display: flex;
}
@media (min-width: 768px) {
  .order-wrap {
    max-width: 768px;
    margin: 0 auto;
  }
  .ranks {
    grid-template-columns: repeat(6, minmax(0, 1fr));
  }
  .pickrow {
    display: grid;
    grid-template-columns: 80px minmax(0, 1fr);
    gap: 16px;
    align-items: center;
  }
  .acct {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}
@media (min-width: 1024px) {
  .order-wrap {
    max-width: none;
  }
  .order-wrap .crumb {
    display: flex;
  }
  .cols {
    display: grid;
    grid-template-columns: minmax(0, 1fr) clamp(360px, 28vw, 480px);
    gap: 24px;
    align-items: start;
  }
  .aside {
    display: flex;
    position: sticky;
    top: 88px;
  }
  .inline-price {
    display: none;
  }
}
</style>
