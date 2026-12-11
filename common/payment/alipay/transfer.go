package alipay

import (
	"context"
	"encoding/json"
	"errors"
	"unicode/utf8"

	"common/payment"
)

// 转账到支付宝账户（单笔无密转账），用于提现自动打款。需要：
//   - 开放平台签约“转账到支付宝账户”产品；
//   - 应用用公钥证书模式加签（Config 里填三个证书）；
//   - 支付宝账户里有足够余额（收款结算到的就是这个账户）。

const (
	transferProduct = "TRANS_ACCOUNT_NO_PWD"
	transferScene   = "DIRECT_TRANSFER"
)

var errNotCertMode = errors.New("alipay: transfer needs certificate mode (AppCertPEM, AlipayCertPEM, AlipayRootCertPEM)")

func clip(s string, n int) string {
	if utf8.RuneCountInString(s) > n {
		return string([]rune(s)[:n])
	}
	return s
}

type transferResp struct {
	OrderID        string `json:"order_id"`
	PayFundOrderID string `json:"pay_fund_order_id"`
	Status         string `json:"status"`
	FailReason     string `json:"fail_reason"`
	ErrorCode      string `json:"error_code"`
}

func (r transferResp) result(raw json.RawMessage) payment.TransferResult {
	res := payment.TransferResult{ChannelRef: r.OrderID, Raw: string(raw)}
	if res.ChannelRef == "" {
		res.ChannelRef = r.PayFundOrderID
	}
	switch r.Status {
	case "SUCCESS":
		res.Done = true
	case "FAIL", "REFUND", "CLOSED":
		res.Failed = true
		res.Reason = r.FailReason
		if res.Reason == "" {
			res.Reason = r.ErrorCode
		}
		if res.Reason == "" {
			res.Reason = "支付宝返回 " + r.Status
		}
	}
	// 其他（DEALING、WAIT_PAY 或为空）：处理中
	return res
}

// apiFailure 把明确的业务失败（40004）转成失败结果；返回 false 表示结果不明。
func apiFailure(err error) (payment.TransferResult, bool) {
	var apiErr *APIError
	if errors.As(err, &apiErr) && apiErr.Code == "40004" {
		reason := apiErr.SubMsg
		if reason == "" {
			reason = apiErr.Msg
		}
		return payment.TransferResult{Failed: true, Reason: reason + "（" + apiErr.SubCode + "）", Raw: apiErr.Error()}, true
	}
	return payment.TransferResult{}, false
}

func (p *Provider) Transfer(ctx context.Context, t payment.Transfer) (payment.TransferResult, error) {
	if !p.CertMode() {
		return payment.TransferResult{}, errNotCertMode
	}
	title := t.Title
	if title == "" {
		title = "提现"
	}
	biz := map[string]any{
		"out_biz_no":   t.TransferNo,
		"trans_amount": yuan(t.AmountCents),
		"product_code": transferProduct,
		"biz_scene":    transferScene,
		"order_title":  clip(title, 64),
		"payee_info": map[string]string{
			"identity":      t.PayeeAccount,
			"identity_type": "ALIPAY_LOGON_ID",
			"name":          t.PayeeName,
		},
	}
	if t.Remark != "" {
		biz["remark"] = clip(t.Remark, 100)
	}
	node, err := p.call(ctx, "alipay.fund.trans.uni.transfer", biz)
	if r, ok := apiFailure(err); ok {
		return r, nil
	}
	if err != nil {
		return payment.TransferResult{Raw: err.Error()}, nil // 网络错误、系统繁忙：结果不明，稍后查询
	}
	var r transferResp
	_ = json.Unmarshal(node, &r)
	return r.result(node), nil
}

func (p *Provider) QueryTransfer(ctx context.Context, t payment.Transfer) (payment.TransferResult, error) {
	if !p.CertMode() {
		return payment.TransferResult{}, errNotCertMode
	}
	node, err := p.call(ctx, "alipay.fund.trans.common.query", map[string]any{
		"out_biz_no": t.TransferNo, "product_code": transferProduct, "biz_scene": transferScene,
	})
	var apiErr *APIError
	if errors.As(err, &apiErr) && apiErr.SubCode == "ORDER_NOT_EXIST" {
		return payment.TransferResult{NotFound: true, Raw: apiErr.Error()}, nil
	}
	if err != nil {
		return payment.TransferResult{}, err
	}
	var r transferResp
	_ = json.Unmarshal(node, &r)
	return r.result(node), nil
}
