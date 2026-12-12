import { useEffect, useRef, useState, type ReactNode } from 'react'
import { theme } from 'antd'
import dayjs from 'dayjs'

// 按天的柱状图：一个指标一组柱子，悬停显示当天明细。没引图表库，几十到九十根柱子用 SVG 画足够了。

const H = 260
const M = { top: 20, right: 8, bottom: 28, left: 56 }

// 取整的刻度：1、2、5 乘 10 的幂
function niceTicks(max: number, count = 4) {
  if (max <= 0) return [0, 1]
  const raw = max / count
  const pow = Math.pow(10, Math.floor(Math.log10(raw)))
  const step = [1, 2, 5, 10].map((m) => m * pow).find((s) => s >= raw) || raw
  const ticks = []
  for (let v = 0; v < max + step * 0.999; v += step) ticks.push(Math.round(v * 1e6) / 1e6)
  return ticks
}

// 顶端 4px 圆角、底部方角的柱子
function barPath(x: number, y: number, w: number, h: number) {
  const r = Math.min(4, w / 2, h)
  return `M${x},${y + h}V${y + r}Q${x},${y} ${x + r},${y}H${x + w - r}Q${x + w},${y} ${x + w},${y + r}V${y + h}Z`
}

export default function DailyBars<T extends { date: string }>(props: {
  data: T[]
  value: (d: T) => number
  axis: (v: number) => string // 纵轴刻度
  label: (v: number) => string // 柱顶标注和提示里的数值
  tooltip: (d: T) => ReactNode
}) {
  const { data, value, axis, label, tooltip } = props
  const { token } = theme.useToken()
  const box = useRef<HTMLDivElement>(null)
  const [width, setWidth] = useState(0)
  const [hover, setHover] = useState<number | null>(null)

  useEffect(() => {
    const el = box.current
    if (!el) return
    const ro = new ResizeObserver(([e]) => setWidth(e.contentRect.width))
    ro.observe(el)
    return () => ro.disconnect()
  }, [])

  const values = data.map(value)
  const max = Math.max(0, ...values)
  const ticks = niceTicks(max)
  const top = ticks[ticks.length - 1]
  const plotW = Math.max(0, width - M.left - M.right)
  const plotH = H - M.top - M.bottom
  const band = data.length ? plotW / data.length : 0
  const barW = Math.max(1, Math.min(24, band - 2))
  const y = (v: number) => M.top + plotH - (v / top) * plotH
  // 日期标签至少隔 52px，从今天往前数，保证最后一天有标签
  const every = Math.max(1, Math.ceil(52 / (band || 1)))
  const peak = max > 0 ? values.lastIndexOf(max) : -1

  const tipLeft = hover === null ? 0 : M.left + band * (hover + 0.5)
  return (
    <div ref={box} style={{ position: 'relative', height: H }} onMouseLeave={() => setHover(null)}>
      {width > 0 && (
        <svg width={width} height={H} role="img" aria-label="按天趋势" style={{ display: 'block' }}>
          {ticks.map((t) => (
            <g key={t}>
              <line x1={M.left} x2={width - M.right} y1={y(t)} y2={y(t)} stroke={token.colorBorderSecondary} strokeWidth={1} shapeRendering="crispEdges" />
              <text x={M.left - 8} y={y(t)} dy="0.32em" textAnchor="end" fontSize={12} fill={token.colorTextSecondary} className="num">
                {axis(t)}
              </text>
            </g>
          ))}
          {data.map((d, i) => {
            const v = values[i]
            const x = M.left + band * i
            const h = top ? (v / top) * plotH : 0
            // 最后一天的标签靠右对齐，离它太近的标签不显示
            const showDate = (data.length - 1 - i) % every === 0 && (i === data.length - 1 || width - M.right - (x + band / 2) > 90)
            return (
              <g key={d.date}>
                {hover === i && <rect x={x} y={M.top} width={band} height={plotH} fill={token.colorFillTertiary} />}
                {h > 0 && <path d={barPath(x + (band - barW) / 2, y(v), barW, h)} fill={token.colorPrimary} />}
                {i === peak && hover === null && (
                  <text x={x + band / 2} y={y(v) - 6} textAnchor={i > data.length - 3 ? 'end' : 'middle'} fontSize={12} fill={token.colorText} className="num">
                    {label(v)}
                  </text>
                )}
                {showDate && (
                  <text
                    x={Math.min(x + band / 2, width - M.right)}
                    y={H - 8}
                    textAnchor={x + band / 2 + 20 > width - M.right ? 'end' : 'middle'}
                    fontSize={12}
                    fill={token.colorTextSecondary}
                    className="num"
                  >
                    {dayjs(d.date).format('MM-DD')}
                  </text>
                )}
                <rect x={x} y={0} width={band} height={H} fill="transparent" onMouseEnter={() => setHover(i)} />
              </g>
            )
          })}
        </svg>
      )}
      {hover !== null && (
        <div
          style={{
            position: 'absolute',
            top: 8,
            left: tipLeft,
            transform: tipLeft > width / 2 ? 'translateX(calc(-100% - 12px))' : 'translateX(12px)',
            pointerEvents: 'none',
            background: token.colorBgElevated,
            boxShadow: token.boxShadowSecondary,
            borderRadius: token.borderRadius,
            padding: '8px 12px',
            fontSize: 12,
            whiteSpace: 'nowrap',
            zIndex: 1,
          }}
        >
          {tooltip(data[hover])}
        </div>
      )}
    </div>
  )
}
