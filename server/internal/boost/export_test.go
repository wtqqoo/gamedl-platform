package boost_test

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"

	"gameplatform/internal/ledger"
)

// download 取对账表，返回解析好的工作簿和文件名。
func (h *harness) download(user, path string) (*excelize.File, string) {
	h.t.Helper()
	req, _ := http.NewRequest("GET", h.ts.URL+"/api"+path, nil)
	req.Header.Set("Authorization", "Bearer "+h.tok[user])
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		h.t.Fatal(err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	if res.StatusCode != 200 {
		h.t.Fatalf("GET %s = %d %s", path, res.StatusCode, raw)
	}
	if ct := res.Header.Get("Content-Type"); !strings.Contains(ct, "spreadsheetml") {
		h.t.Fatalf("content type %q", ct)
	}
	_, params, _ := strings.Cut(res.Header.Get("Content-Disposition"), "filename*=UTF-8''")
	name, _ := url.PathUnescape(params)
	f, err := excelize.OpenReader(bytes.NewReader(raw))
	if err != nil {
		h.t.Fatal(err)
	}
	h.t.Cleanup(func() { f.Close() })
	return f, name
}

func rowsOf(t *testing.T, f *excelize.File, sheet string) [][]string {
	t.Helper()
	rows, err := f.GetRows(sheet)
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

// summaryOf 把汇总表读成 项目 → 数值。
func summaryOf(t *testing.T, f *excelize.File) map[string]string {
	out := map[string]string{}
	for _, r := range rowsOf(t, f, "汇总")[1:] {
		if len(r) >= 2 {
			out[r[0]] = r[1]
		}
	}
	return out
}

// col 取表头为 name 的那一列。
func col(t *testing.T, rows [][]string, name string) []string {
	t.Helper()
	for i, h := range rows[0] {
		if h == name {
			var out []string
			for _, r := range rows[1:] {
				if i < len(r) {
					out = append(out, r[i])
				} else {
					out = append(out, "")
				}
			}
			return out
		}
	}
	t.Fatalf("no column %q in %v", name, rows[0])
	return nil
}

func yuanOf(t *testing.T, s string) int64 {
	t.Helper()
	v, err := strconv.ParseFloat(strings.ReplaceAll(s, ",", ""), 64)
	if err != nil {
		t.Fatalf("not a number: %q", s)
	}
	return int64(v*100 + 0.5*sign(v))
}

func sign(v float64) float64 {
	if v < 0 {
		return -1
	}
	return 1
}

func TestExport(t *testing.T) {
	h := setup(t, 0)
	h.boosters()
	item := h.item() // 白银到铂金 50 元，抽佣 5%
	work := func(user string) uint64 {
		oid := h.paidOrder(user, item, "白银", "铂金")
		h.must(200, "boosterA", "POST", bo(oid, "/accept"), nil)
		h.must(200, "boosterA", "POST", bo(oid, "/deliver"), h.shot("boosterA"))
		return oid
	}
	today := time.Now().In(ledger.CST).Format(time.DateOnly)
	q := "?from=" + today + "&to=" + today

	// 完成一单（到手 47.5）、退款 20 元后完成一单（按 30 元结算，到手 28.5）、待接单一单
	o1 := work("buyer")
	h.must(200, "buyer", "POST", me(o1, "/confirm"), nil)
	o2 := work("buyer")
	h.must(200, "ownerA", "POST", h.conA(fmt.Sprintf("/boost-orders/%d/refund", o2)), map[string]any{"amount_cents": 2000})
	h.paidOrder("buyer2", item, "白银", "铂金")
	// 一单是上个月付的，不在今天的订单表里
	old := h.paidOrder("buyer", item, "白银", "铂金")
	if _, err := h.db.Exec(`UPDATE boost_orders SET paid_at = ? WHERE id = ?`, time.Now().AddDate(0, -1, 0).UTC(), old); err != nil {
		t.Fatal(err)
	}
	// 商家 B 的一单
	h.must(201, "ownerB", "POST", h.conB("/shops"), map[string]any{"slug": "b-boost", "name": "B 代练"})

	// 提现 50 元并打款
	w := h.withdraw(201, "ownerA", h.conA("/withdrawals"), map[string]any{"amount_cents": 5000, "payee_channel": "alipay", "payee_name": "张三",
		"payee_account": "zs@example.com"})
	h.must(200, "admin", "POST", fmt.Sprintf("/admin/withdrawals/%d/approve", id(w)), map[string]any{"external_ref": "ALIPAY-1"})

	// 权限和参数
	h.must(204, "ownerA", "PUT", h.conA("/members"), map[string]any{"phone": phones["buyer2"], "role": "staff"})
	h.must(403, "buyer2", "GET", h.conA("/export"+q), nil)
	h.must(404, "ownerB", "GET", h.conA("/export"+q), nil)
	h.must(403, "ownerA", "GET", "/admin/export"+q, nil)
	h.must(400, "ownerA", "GET", h.conA("/export?from=2026-12-01"), nil)
	h.must(400, "ownerA", "GET", h.conA("/export?from=2026-12-10&to=2026-12-01"), nil)
	h.must(400, "ownerA", "GET", h.conA("/export?from=2025-01-01&to=2026-12-31"), nil)
	h.must(404, "admin", "GET", "/admin/export"+q+"&tenant_id=999999", nil)

	f, name := h.download("ownerA", h.conA("/export"+q))
	if name != "对账表_A_"+today+"至"+today+".xlsx" {
		t.Fatalf("filename %q", name)
	}
	if got := f.GetSheetList(); strings.Join(got, ",") != "汇总,订单,资金流水,提现" {
		t.Fatalf("sheets %v", got)
	}
	sm := summaryOf(t, f)
	for k, want := range map[string]int64{"成交额": 15000, "订单结算": 8000, "平台抽佣": 400, "到手收入": 7600, "退款": 2000, "提现到账": 5000,
		"期初余额：可提现": 0, "期末余额：可提现": 2600, "期末余额：冻结中": 10000, "期末余额：提现中": 0} {
		if got := yuanOf(t, sm[k]); got != want {
			t.Errorf("summary %s = %d, want %d (%q)", k, got, want, sm[k])
		}
	}
	for _, r := range rowsOf(t, f, "汇总") {
		if len(r) > 3 {
			t.Errorf("summary row has more than 3 columns: %v", r)
		}
		if len(r) > 0 && r[0] == "付款订单" && (len(r) < 3 || r[2] != "期间内付款的订单数") {
			t.Errorf("summary note column: %v", r)
		}
	}
	if sm["付款订单"] != "3" || sm["提现到账笔数"] != "1" || sm["商家"] != "A" {
		t.Errorf("summary counts: %v", sm)
	}

	orders := rowsOf(t, f, "订单")
	if len(orders) != 4 {
		t.Fatalf("order rows = %d, want 3 + header", len(orders)-1)
	}
	var no1 string
	h.db.QueryRow(`SELECT order_no FROM boost_orders WHERE id = ?`, o1).Scan(&no1)
	if nos := col(t, orders, "订单号"); nos[0] != no1 || len(nos[0]) < 18 {
		t.Fatalf("order no column %v, want %s first (kept as text)", nos, no1)
	}
	status, commission, income := col(t, orders, "状态"), col(t, orders, "平台抽佣"), col(t, orders, "商家到手")
	if status[0] != "已完成" || yuanOf(t, commission[0]) != 250 || yuanOf(t, income[0]) != 4750 || status[2] != "待接单" || yuanOf(t, income[2]) != 0 {
		t.Fatalf("order money: %v %v %v", status, commission, income)
	}
	if refunded := col(t, orders, "已退款"); yuanOf(t, refunded[1]) != 2000 {
		t.Fatalf("refunded column %v", refunded)
	}

	// 资金流水：每个账户 期初 + 变动合计 = 期末
	entries := rowsOf(t, f, "资金流水")
	sum := map[string]int64{}
	acct, delta := col(t, entries, "账户"), col(t, entries, "变动")
	for i := range acct {
		sum[acct[i]] += yuanOf(t, delta[i])
	}
	for _, b := range []string{"冻结中", "可提现", "提现中"} {
		if got, want := yuanOf(t, sm["期初余额："+b])+sum[b], yuanOf(t, sm["期末余额："+b]); got != want {
			t.Errorf("%s: opening + entries = %d, closing = %d", b, got, want)
		}
	}
	if refs := col(t, entries, "订单号或提现单"); !contains(refs, no1) || !contains(refs, fmt.Sprintf("提现单 %d", id(w))) {
		t.Errorf("entry refs %v", refs)
	}

	wds := rowsOf(t, f, "提现")
	if len(wds) != 2 || col(t, wds, "状态")[0] != "已到账" || yuanOf(t, col(t, wds, "金额")[0]) != 5000 {
		t.Fatalf("withdrawals %v", wds)
	}

	// 平台：商家汇总和带商家列的订单
	p, name := h.download("admin", "/admin/export"+q)
	if name != "对账表_平台_"+today+"至"+today+".xlsx" || strings.Join(p.GetSheetList(), ",") != "汇总,商家汇总,订单,提现" {
		t.Fatalf("platform file %q %v", name, p.GetSheetList())
	}
	ps := summaryOf(t, p)
	if yuanOf(t, ps["抽佣收入"]) != 400 || yuanOf(t, ps["成交额"]) != 15000 || ps["付款订单"] != "3" {
		t.Errorf("platform summary %v", ps)
	}
	byTenant := rowsOf(t, p, "商家汇总")
	if len(byTenant) != 2 || byTenant[1][0] != "A" || yuanOf(t, col(t, byTenant, "商家到手")[0]) != 7600 {
		t.Errorf("tenant rows %v", byTenant)
	}
	if tn := col(t, rowsOf(t, p, "订单"), "商家"); len(tn) != 3 || tn[0] != "A" {
		t.Errorf("platform order tenant column %v", tn)
	}
	// 平台导出单个商家，和商家自己导出的一样
	one, _ := h.download("admin", "/admin/export"+q+fmt.Sprintf("&tenant_id=%d", h.tenantA))
	if s := summaryOf(t, one); s["到手收入"] != sm["到手收入"] || s["商家"] != "A" {
		t.Errorf("admin single-tenant export %v", s)
	}

	// 上个月：只有那一单
	last := time.Now().AddDate(0, -1, 0).In(ledger.CST).Format(time.DateOnly)
	lm, _ := h.download("ownerA", h.conA("/export?from="+last+"&to="+last))
	if rows := rowsOf(t, lm, "订单"); len(rows) != 2 {
		t.Errorf("last month orders %v", rows)
	}
	// B 没有数据也能导出
	b, _ := h.download("ownerB", h.conB("/export"+q))
	if rows := rowsOf(t, b, "订单"); len(rows) != 1 {
		t.Errorf("tenant B orders %v", rows)
	}
}

func contains(xs []string, s string) bool {
	for _, x := range xs {
		if x == s {
			return true
		}
	}
	return false
}
