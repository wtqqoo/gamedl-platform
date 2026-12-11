<script setup lang="ts">
import { onLaunch } from '@dcloudio/uni-app'
import { api } from '@/api'
import { auth, setUser } from '@/utils/auth'

onLaunch(() => {
  // 已登录时刷新一次用户信息；令牌失效会在请求层自动退出登录
  if (auth.refresh) api.me().then(setUser).catch(() => {})
})
</script>

<style lang="scss">
/* 设计规范：中性灰（Radix slate）加一个强调橙；0.5px 细线；字号只用 12/14/17/28，电脑端 12/14/20/32。 */
page,
:root {
  --s2: #f9f9fb;
  --s3: #f0f0f3;
  --s4: #e8e8ec;
  --s6: #d9d9e0;
  --s8: #b9bbc6;
  --s9: #8b8d98;
  --s11: #60646c;
  --s12: #1c2024;
  --a9: #f76b15;
  --a11: #cc4e00;
  --hair: 0.5px;
  --fs-s: 12px;
  --fs-m: 14px;
  --fs-l: 17px;
  --fs-x: 28px;
  --gut: 16px;
  --font-sans: -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, 'Helvetica Neue', Helvetica, Arial, 'PingFang SC',
    'Hiragino Sans GB', 'Microsoft YaHei UI', 'Microsoft YaHei', 'Noto Sans CJK SC', 'Noto Sans SC', sans-serif;
}
@media (min-width: 768px) {
  page,
  :root {
    --gut: 24px;
  }
}
@media (min-width: 1024px) {
  page,
  :root {
    --fs-l: 20px;
    --fs-x: 32px;
    --gut: 32px;
  }
}
@media (min-width: 1440px) {
  page,
  :root {
    --gut: 48px;
  }
}

page {
  background: var(--s2);
  color: var(--s12);
  font-family: var(--font-sans);
  font-size: var(--fs-m);
  line-height: 20px;
  -webkit-font-smoothing: antialiased;
}

.t12 { font-size: var(--fs-s); line-height: 16px; }
.t14 { font-size: var(--fs-m); line-height: 20px; }
.tl { font-size: var(--fs-l); line-height: 1.4; }
.tx { font-size: var(--fs-x); line-height: 1.15; }
.b { font-weight: 600; }
.muted { color: var(--s11); }
.faint { color: var(--s9); }
.accent { color: var(--a11); }
.num { font-variant-numeric: tabular-nums; }
.row { display: flex; align-items: center; }
.col { display: flex; flex-direction: column; }
.between { justify-content: space-between; }
.grow { flex: 1; min-width: 0; }
.ellipsis { overflow: hidden; white-space: nowrap; text-overflow: ellipsis; }
.press { transition: transform 100ms ease-out; cursor: pointer; }
.press:active { transform: scale(0.97); }

.surface {
  border-radius: 16px;
  background: #ffffff;
  box-shadow: inset 0 0 0 var(--hair) var(--s6);
}
.dark {
  border-radius: 16px;
  background: var(--s12);
  color: #ffffff;
}
.hairline-top { box-shadow: inset 0 var(--hair) 0 var(--s6); }

.wrap {
  width: 100%;
  padding: 16px var(--gut) 32px;
  display: flex;
  flex-direction: column;
  gap: 16px;
  box-sizing: border-box;
}
@media (min-width: 768px) {
  .wrap { padding-top: 24px; padding-bottom: 48px; gap: 24px; }
}

.chip {
  height: 40px;
  padding: 0 12px;
  border-radius: 10px;
  background: var(--s2);
  color: var(--s12);
  box-shadow: inset 0 0 0 var(--hair) var(--s6);
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: var(--fs-m);
  box-sizing: border-box;
  cursor: pointer;
}
.chip.on { background: var(--s12); color: #ffffff; font-weight: 600; box-shadow: none; }
.chip.off { color: var(--s8); box-shadow: none; cursor: not-allowed; }

.pill {
  flex: none;
  height: 36px;
  padding: 0 16px;
  border-radius: 18px;
  background: #ffffff;
  color: var(--s11);
  box-shadow: inset 0 0 0 var(--hair) var(--s6);
  display: flex;
  align-items: center;
  font-size: var(--fs-m);
  cursor: pointer;
}
.pill.on { background: var(--s12); color: #ffffff; font-weight: 600; box-shadow: none; }

.field {
  display: flex;
  align-items: center;
  gap: 12px;
  height: 44px;
  padding: 0 12px;
  border-radius: 10px;
  background: var(--s2);
  box-shadow: inset 0 0 0 var(--hair) var(--s6);
  box-sizing: border-box;
  font-size: var(--fs-m);
}
.field .input { flex: 1; min-width: 0; font-size: var(--fs-m); color: var(--s12); }
.field-label { width: 28px; flex: none; color: var(--s11); }
.placeholder { color: var(--s9); }

.cta {
  height: 52px;
  border-radius: 12px;
  background: var(--a11);
  color: #ffffff;
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: var(--fs-m);
  font-weight: 600;
  cursor: pointer;
}
.cta.disabled { background: var(--s4); color: var(--s9); cursor: not-allowed; }
@media (min-width: 1024px) {
  .cta { font-size: var(--fs-l); }
}

.btn {
  height: 40px;
  padding: 0 16px;
  border-radius: 10px;
  background: #ffffff;
  color: var(--s12);
  box-shadow: inset 0 0 0 var(--hair) var(--s6);
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: var(--fs-m);
  cursor: pointer;
  box-sizing: border-box;
}
.btn.primary { background: var(--a11); color: #ffffff; font-weight: 600; box-shadow: none; }
.btn.dark-btn { background: var(--s12); color: #ffffff; font-weight: 600; box-shadow: none; }
.btn.small { height: 32px; padding: 0 12px; border-radius: 8px; font-size: var(--fs-s); }

.badge {
  flex: none;
  height: 22px;
  padding: 0 8px;
  border-radius: 6px;
  display: flex;
  align-items: center;
  font-size: var(--fs-s);
  background: var(--s3);
  color: var(--s11);
}
.badge.accent { background: #ffefd6; color: var(--a11); font-weight: 600; }
.badge.normal { background: var(--s3); color: var(--s12); }
.badge.muted { background: var(--s3); color: var(--s9); }

.avatar {
  flex: none;
  width: 48px;
  height: 48px;
  border-radius: 12px;
  background: var(--s3);
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: var(--fs-l);
  font-weight: 600;
  overflow: hidden;
}

.empty {
  padding: 48px 16px;
  text-align: center;
  color: var(--s9);
  font-size: var(--fs-m);
}

/* 底部弹出层（手机）和居中对话框（平板、电脑） */
.sheet-mask {
  position: fixed;
  inset: 0;
  z-index: 50;
  background: rgba(0, 0, 0, 0.4);
  display: flex;
  align-items: flex-end;
  justify-content: center;
}
.sheet {
  width: 100%;
  max-width: 560px;
  box-sizing: border-box;
  padding: 20px 16px calc(16px + env(safe-area-inset-bottom));
  border-radius: 16px 16px 0 0;
  background: #ffffff;
  display: flex;
  flex-direction: column;
  gap: 12px;
}
@media (min-width: 768px) {
  .sheet-mask {
    align-items: center;
  }
  .sheet {
    border-radius: 16px;
    padding: 24px;
  }
}
</style>
