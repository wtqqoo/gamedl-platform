package boost_test

import (
	"testing"

	"common/identity"
)

// 申请提现要用发到店主本人手机的验证码确认
func TestWithdrawalNeedsSMSCode(t *testing.T) {
	h := setup(t, 0)
	h.boosters()
	oid := h.paidOrder("buyer", h.item(), "白银", "铂金")
	h.must(200, "boosterA", "POST", bo(oid, "/accept"), nil)
	h.must(200, "boosterA", "POST", bo(oid, "/deliver"), h.shot("boosterA"))
	h.must(200, "buyer", "POST", me(oid, "/confirm"), nil)
	body := func(code string) map[string]any {
		return map[string]any{"amount_cents": 4750, "payee_channel": "alipay", "payee_name": "张三", "payee_account": "zs@example.com", "sms_code": code}
	}

	// 没填、填错都不行，钱不动
	h.must(400, "ownerA", "POST", h.conA("/withdrawals"), body(""))
	h.must(200, "ownerA", "POST", "/auth/sms/send-verify", nil)
	code := h.sms.LastCode(phones["ownerA"], identity.PurposeVerify)
	wrong := "000000"
	if code == wrong {
		wrong = "111111"
	}
	h.must(400, "ownerA", "POST", h.conA("/withdrawals"), body(wrong))
	h.wantWallet(0, 4750, 0)
	// 别人手机上的验证码也不行：buyer 发给自己的码，ownerA 拿来用
	h.must(200, "buyer", "POST", "/auth/sms/send-verify", nil)
	h.must(400, "ownerA", "POST", h.conA("/withdrawals"), body(h.sms.LastCode(phones["buyer"], identity.PurposeVerify)))
	// 填错金额时不消耗验证码
	bad := body(code)
	bad["amount_cents"] = 1
	h.must(400, "ownerA", "POST", h.conA("/withdrawals"), bad)
	// 正确的验证码：成功，并且只能用一次
	h.must(201, "ownerA", "POST", h.conA("/withdrawals"), body(code))
	h.wantWallet(0, 0, 4750)
	h.must(400, "ownerA", "POST", h.conA("/withdrawals"), body(code))
}
