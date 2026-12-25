package audit

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
)

// Spec 说明一个要记日志的接口。路径是去掉 /api/v1 前缀、带 gin 参数的写法。
type Spec struct {
	Method, Path string
	Action       string
	Label        string // 给人看的操作名
	Target       string // 对象类型，例如 boost_order
	// IDParam 是路径里对象 ID 的参数名；IDFromResponse 为 true 时从返回的 JSON 里取 id（新建的东西）。
	IDParam        string
	IDFromResponse bool
	// Fields 是请求体里留下的字段；Mask 里的字段打码后留下；其他字段（验证码、地址等）一律不留。
	Fields []string
	Mask   []string
	// Query 是留下的查询参数。
	Query []string
	// Lookup 是查对象所属商家和编号的 SQL，参数是对象 ID，返回 (tenant_id, ref)。路径里没有商家时用它。
	Lookup string
	// TenantParam：商家 ID 在这个路径参数或查询参数里（平台改商家、平台导出单个商家）。
	TenantParam string
	Summary     func(d Detail) string
}

// Detail 是写摘要时能用的东西。
type Detail struct {
	ID     string
	Ref    string
	Fields map[string]any
}

func (d Detail) str(k string) string {
	switch v := d.Fields[k].(type) {
	case nil:
		return ""
	case string:
		return v
	case float64:
		return fmt.Sprintf("%g", v)
	default:
		return fmt.Sprint(v)
	}
}

func (d Detail) cents(k string) (int64, bool) {
	v, ok := d.Fields[k].(float64)
	return int64(v), ok
}

func (d Detail) money(k string) string {
	c, _ := d.cents(k)
	return yuan(c)
}

func yuan(c int64) string {
	if c%100 == 0 {
		return fmt.Sprintf("¥%d", c/100)
	}
	return fmt.Sprintf("¥%d.%02d", c/100, c%100)
}

const annLookup = `SELECT 0, title FROM announcements WHERE id = ?`

func annKind(d Detail) string {
	if d.str("kind") == "banner" {
		return "发布首页横幅"
	}
	return "发布公告"
}

func withNote(s, note string) string {
	if note = strings.TrimSpace(note); note != "" {
		return s + "，备注：" + note
	}
	return s
}

func orderRef(d Detail) string {
	if d.Ref != "" {
		return "订单 " + d.Ref
	}
	return "订单 #" + d.ID
}

var roleName = map[string]string{"owner": "店主", "admin": "管理员", "staff": "客服"}
var statusName = map[string]string{"active": "恢复", "suspended": "暂停"}

const (
	orderLookup      = `SELECT tenant_id, order_no FROM boost_orders WHERE id = ?`
	withdrawalLookup = `SELECT tenant_id, CONCAT('提现单 ', id) FROM withdrawals WHERE id = ?`
	payOrderLookup   = `SELECT IFNULL(b.tenant_id, 0), o.order_no FROM payment_orders o LEFT JOIN boost_orders b ON b.order_no = o.order_no WHERE o.order_no = ?`
)

// Specs 是全部要记日志的接口：动钱、改权限、改商家设置、导出数据。
var Specs = []Spec{
	{Method: "POST", Path: "/console/tenants/:tid/boost-orders/:id/refund", Action: "boost.refund", Label: "订单退款", Target: "boost_order",
		IDParam: "id", Fields: []string{"amount_cents", "note"}, Lookup: orderLookup,
		Summary: func(d Detail) string { return withNote(orderRef(d)+" 退款 "+d.money("amount_cents"), d.str("note")) }},
	{Method: "POST", Path: "/console/tenants/:tid/boost-orders/:id/release-deposit", Action: "boost.release_deposit", Label: "退还押金",
		Target: "boost_order", IDParam: "id", Lookup: orderLookup,
		Summary: func(d Detail) string { return orderRef(d) + " 验号通过，退还押金" }},
	{Method: "POST", Path: "/console/tenants/:tid/boost-orders/:id/claim-deposit", Action: "boost.claim_deposit", Label: "申请扣押金",
		Target: "boost_order", IDParam: "id", Fields: []string{"amount_cents", "note"}, Lookup: orderLookup,
		Summary: func(d Detail) string {
			return withNote(orderRef(d)+" 申请扣押金 "+d.money("amount_cents"), d.str("note"))
		}},
	{Method: "POST", Path: "/console/tenants/:tid/reviews/:id/reply", Action: "boost.review_reply", Label: "回复评价",
		Target: "boost_review", IDParam: "id", Fields: []string{"reply"}, Lookup: `SELECT tenant_id, order_id FROM boost_reviews WHERE id = ?`,
		Summary: func(d Detail) string { return "回复评价 #" + d.ID + "：" + d.str("reply") }},
	{Method: "POST", Path: "/admin/boost-orders/:id/resolve", Action: "boost.resolve", Label: "裁定申诉", Target: "boost_order",
		IDParam: "id", Fields: []string{"refund_cents", "note"}, Lookup: orderLookup,
		Summary: func(d Detail) string {
			if c, _ := d.cents("refund_cents"); c > 0 {
				return withNote(orderRef(d)+" 申诉裁定：退款 "+yuan(c), d.str("note"))
			}
			return withNote(orderRef(d)+" 申诉裁定：结算给商家", d.str("note"))
		}},
	{Method: "POST", Path: "/admin/pay/orders/:no/refund", Action: "payment.refund", Label: "支付单退款", Target: "payment_order",
		IDParam: "no", Fields: []string{"amount_cents", "reason"}, Lookup: payOrderLookup,
		Summary: func(d Detail) string {
			return withNote("支付单 "+d.ID+" 退款 "+d.money("amount_cents"), d.str("reason"))
		}},

	{Method: "POST", Path: "/console/tenants/:tid/withdrawals", Action: "withdrawal.request", Label: "申请提现", Target: "withdrawal",
		IDFromResponse: true, Fields: []string{"amount_cents", "payee_channel", "payee_name", "note"}, Mask: []string{"payee_account"}, Lookup: withdrawalLookup,
		Summary: func(d Detail) string {
			ch := map[string]string{"alipay": "支付宝", "bank": "银行卡"}[d.str("payee_channel")]
			return withNote(fmt.Sprintf("申请提现 %s 到%s %s（%s）", d.money("amount_cents"), ch, d.str("payee_name"), d.str("payee_account")), d.str("note"))
		}},
	{Method: "POST", Path: "/admin/withdrawals/:id/approve", Action: "withdrawal.approve", Label: "确认提现已打款", Target: "withdrawal",
		IDParam: "id", Fields: []string{"external_ref", "note"}, Lookup: withdrawalLookup,
		Summary: func(d Detail) string {
			return withNote(d.Ref+" 确认已人工打款，转账单号 "+d.str("external_ref"), d.str("note"))
		}},
	{Method: "POST", Path: "/admin/withdrawals/:id/payout", Action: "withdrawal.payout", Label: "发起自动打款", Target: "withdrawal",
		IDParam: "id", Lookup: withdrawalLookup,
		Summary: func(d Detail) string { return d.Ref + " 发起自动打款" }},
	{Method: "POST", Path: "/admin/withdrawals/:id/reject", Action: "withdrawal.reject", Label: "驳回提现", Target: "withdrawal",
		IDParam: "id", Fields: []string{"note"}, Lookup: withdrawalLookup,
		Summary: func(d Detail) string { return withNote(d.Ref+" 驳回", d.str("note")) }},

	{Method: "POST", Path: "/admin/announcements", Action: "announcement.create", Label: "发布公告", Target: "announcement",
		IDFromResponse: true, Fields: []string{"kind", "audience", "title", "active"}, Lookup: annLookup,
		Summary: func(d Detail) string { return annKind(d) + "「" + d.str("title") + "」" }},
	{Method: "PUT", Path: "/admin/announcements/:aid", Action: "announcement.update", Label: "修改公告", Target: "announcement",
		IDParam: "aid", Fields: []string{"kind", "audience", "title", "active"}, Lookup: annLookup,
		Summary: func(d Detail) string {
			if d.Fields["active"] == false {
				return "下线「" + d.str("title") + "」"
			}
			return "修改「" + d.str("title") + "」"
		}},
	{Method: "DELETE", Path: "/admin/announcements/:aid", Action: "announcement.delete", Label: "删除公告", Target: "announcement",
		IDParam: "aid", Summary: func(d Detail) string { return "删除公告 #" + d.ID }},
	{Method: "POST", Path: "/admin/tenants", Action: "tenant.create", Label: "开通商家", Target: "tenant",
		IDFromResponse: true, Fields: []string{"code", "name"}, Mask: []string{"owner_phone"},
		Summary: func(d Detail) string {
			return fmt.Sprintf("开通商家 %s（%s），店主 %s", d.str("name"), d.str("code"), d.str("owner_phone"))
		}},
	{Method: "PATCH", Path: "/admin/tenants/:tid", Action: "tenant.update", Label: "修改商家", Target: "tenant",
		IDParam: "tid", TenantParam: "tid", Fields: []string{"status", "commission_bps"},
		Summary: func(d Detail) string {
			var parts []string
			if s := d.str("status"); s != "" {
				parts = append(parts, label(statusName, s)+"营业")
			}
			if v, ok := d.Fields["commission_bps"]; ok {
				if v == nil {
					parts = append(parts, "抽佣改为平台默认")
				} else {
					parts = append(parts, fmt.Sprintf("抽佣改为 %g%%", v.(float64)/100))
				}
			}
			return strings.Join(parts, "，")
		}},

	{Method: "POST", Path: "/admin/merchant-applications/:id/approve", Action: "merchant.approve", Label: "通过入驻申请", Target: "merchant_application",
		IDParam: "id", Fields: []string{"code", "name", "commission_bps"},
		Lookup:  `SELECT IFNULL(tenant_id, 0), shop_name FROM merchant_applications WHERE id = ?`,
		Summary: func(d Detail) string { return "通过入驻申请「" + d.Ref + "」，商家代码 " + d.str("code") }},
	{Method: "POST", Path: "/admin/merchant-applications/:id/reject", Action: "merchant.reject", Label: "拒绝入驻申请", Target: "merchant_application",
		IDParam: "id", Fields: []string{"reason"},
		Lookup:  `SELECT 0, shop_name FROM merchant_applications WHERE id = ?`,
		Summary: func(d Detail) string { return "拒绝入驻申请「" + d.Ref + "」：" + d.str("reason") }},

	{Method: "PUT", Path: "/console/tenants/:tid/members", Action: "member.set", Label: "设置成员", Target: "member",
		Fields: []string{"role"}, Mask: []string{"phone"},
		Summary: func(d Detail) string { return "把 " + d.str("phone") + " 设为" + label(roleName, d.str("role")) }},
	{Method: "DELETE", Path: "/console/tenants/:tid/members/:uid", Action: "member.remove", Label: "移除成员", Target: "user",
		IDParam: "uid", Lookup: `SELECT 0, IFNULL(NULLIF(display_name, ''), CONCAT('用户 ', id)) FROM users WHERE id = ?`,
		Summary: func(d Detail) string { return "移除成员 " + d.Ref }},
	{Method: "POST", Path: "/console/tenants/:tid/boosters", Action: "booster.add", Label: "添加打手", Target: "booster",
		IDFromResponse: true, Fields: []string{"nickname"}, Mask: []string{"phone"},
		Summary: func(d Detail) string { return "添加打手 " + d.str("nickname") + "（" + d.str("phone") + "）" }},
	{Method: "PATCH", Path: "/console/tenants/:tid/boosters/:bid", Action: "booster.status", Label: "修改打手", Target: "booster",
		IDParam: "bid", Fields: []string{"status", "share_bps", "listed"}, Lookup: `SELECT tenant_id, nickname FROM boosters WHERE id = ?`,
		Summary: func(d Detail) string {
			var parts []string
			if st := d.str("status"); st != "" {
				parts = append(parts, map[string]string{"active": "启用", "suspended": "停用"}[st]+"打手 "+d.Ref)
			}
			if v, ok := d.Fields["share_bps"].(float64); ok {
				parts = append(parts, fmt.Sprintf("打手 %s 的分成改为 %g%%", d.Ref, v/100))
			}
			if _, ok := d.Fields["listed"]; ok {
				parts = append(parts, "撤下打手 "+d.Ref+" 的陪玩师主页")
			}
			return strings.Join(parts, "，")
		}},
	{Method: "POST", Path: "/console/tenants/:tid/booster-settlements", Action: "booster.settle", Label: "给打手结算", Target: "booster_settlement",
		IDFromResponse: true, Fields: []string{"booster_id", "note"},
		Lookup: `SELECT s.tenant_id, CONCAT(b.nickname, '，', s.order_count, ' 单，¥', FORMAT(s.amount_cents / 100, 2))
 FROM booster_settlements s JOIN boosters b ON b.id = s.booster_id WHERE s.id = ?`,
		Summary: func(d Detail) string { return "给打手结算：" + d.Ref }},

	{Method: "POST", Path: "/console/tenants/:tid/boost-items", Action: "item.create", Label: "新建商品", Target: "boost_item",
		IDFromResponse: true, Fields: []string{"title", "step_prices", "active"},
		Summary: func(d Detail) string { return "新建商品《" + d.str("title") + "》" + prices(d) + delisted(d) }},
	{Method: "PUT", Path: "/console/tenants/:tid/boost-items/:id", Action: "item.update", Label: "修改商品", Target: "boost_item",
		IDParam: "id", Fields: []string{"title", "step_prices", "active"}, Lookup: `SELECT tenant_id, title FROM boost_items WHERE id = ?`,
		Summary: func(d Detail) string { return "修改商品《" + d.Ref + "》" + prices(d) + delisted(d) }},

	{Method: "PUT", Path: "/console/tenants/:tid/webhook", Action: "webhook.set", Label: "设置群推送",
		Summary: func(Detail) string { return "设置群机器人推送" }},
	{Method: "DELETE", Path: "/console/tenants/:tid/webhook", Action: "webhook.remove", Label: "关闭群推送",
		Summary: func(Detail) string { return "关闭群机器人推送" }},

	{Method: "GET", Path: "/console/tenants/:tid/export", Action: "export", Label: "导出对账表", Query: []string{"from", "to"},
		Summary: func(d Detail) string { return "导出对账表 " + d.str("from") + " 至 " + d.str("to") }},
	{Method: "GET", Path: "/admin/export", Action: "export", Label: "导出对账表", Query: []string{"from", "to", "tenant_id"}, TenantParam: "tenant_id",
		Summary: func(d Detail) string {
			s := "导出对账表 " + d.str("from") + " 至 " + d.str("to")
			if d.str("tenant_id") == "" {
				s += "（全平台）"
			}
			return s
		}},
}

// Labels 是 action 到操作名，给前端筛选用。
func Labels() map[string]string {
	out := map[string]string{}
	for _, s := range Specs {
		out[s.Action] = s.Label
	}
	return out
}

// prices 把每段价格写成“，价格：白银 ¥20、黄金 ¥30”，按价格从低到高。
func prices(d Detail) string {
	m, ok := d.Fields["step_prices"].(map[string]any)
	if !ok || len(m) == 0 {
		return ""
	}
	type kv struct {
		k string
		v int64
	}
	var list []kv
	for k, v := range m {
		if f, ok := v.(float64); ok {
			list = append(list, kv{k, int64(f)})
		}
	}
	slices.SortFunc(list, func(a, b kv) int { return cmp.Or(cmp.Compare(a.v, b.v), cmp.Compare(a.k, b.k)) })
	parts := make([]string, len(list))
	for i, x := range list {
		parts[i] = x.k + " " + yuan(x.v)
	}
	return "，价格：" + strings.Join(parts, "、")
}

func delisted(d Detail) string {
	if a, ok := d.Fields["active"].(bool); ok && !a {
		return "，已下架"
	}
	return ""
}

func label(m map[string]string, k string) string {
	if v, ok := m[k]; ok {
		return v
	}
	return k
}

// maskValue 只留开头和结尾：手机号 138****0001，账号 zs****.com。
func maskValue(s string) string {
	r := []rune(s)
	switch {
	case len(r) <= 2:
		return strings.Repeat("*", len(r))
	case len(r) <= 6:
		return string(r[:1]) + strings.Repeat("*", len(r)-2) + string(r[len(r)-1:])
	default:
		head, tail := 3, 4
		if len(r) < 11 {
			head, tail = 2, 2
		}
		return string(r[:head]) + "****" + string(r[len(r)-tail:])
	}
}
