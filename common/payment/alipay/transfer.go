package alipay

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"unicode/utf8"

	"common/payment"
)

// 单笔无密转账，用于提现自动打款。两种收款方：
//   - 支付宝账户（Provider 本身实现 payment.Transferer）：签约“转账到支付宝账户”；
//   - 银行卡（BankCardTransferer）：签约“转账到银行卡”，要找支付宝商务开通，
//     只支持对私卡（个人银行卡），收款人姓名要和开户名一致。
//
// 都需要应用用公钥证书模式加签（Config 里填三个证书），支付宝账户里有足够余额。
//
// 银行卡转账成功后银行还可能退票，支付宝查询结果变成 REFUND，钱退回支付宝账户。
// 提现已经记为已打款的不会自动改回，运营在支付宝账单里看到退票要人工处理。

const (
	transferProduct     = "TRANS_ACCOUNT_NO_PWD"
	bankTransferProduct = "TRANS_BANKCARD_NO_PWD"
	transferScene       = "DIRECT_TRANSFER"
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
	return p.transfer(ctx, t, transferProduct, map[string]any{
		"identity":      t.PayeeAccount,
		"identity_type": "ALIPAY_LOGON_ID",
		"name":          t.PayeeName,
	})
}

func (p *Provider) QueryTransfer(ctx context.Context, t payment.Transfer) (payment.TransferResult, error) {
	return p.queryTransfer(ctx, t, transferProduct)
}

// BankCardTransferer 返回转账到银行卡（对私卡）的打款渠道。Transfer.PayeeAccount 是卡号。
func (p *Provider) BankCardTransferer() payment.Transferer { return bankCard{p} }

type bankCard struct{ p *Provider }

func (b bankCard) Transfer(ctx context.Context, t payment.Transfer) (payment.TransferResult, error) {
	return b.p.transfer(ctx, t, bankTransferProduct, map[string]any{
		"identity":          strings.ReplaceAll(t.PayeeAccount, " ", ""),
		"identity_type":     "BANKCARD_ACCOUNT",
		"name":              t.PayeeName,
		"bankcard_ext_info": map[string]string{"account_type": "2"}, // 2：对私
	})
}

func (b bankCard) QueryTransfer(ctx context.Context, t payment.Transfer) (payment.TransferResult, error) {
	return b.p.queryTransfer(ctx, t, bankTransferProduct)
}

func (p *Provider) transfer(ctx context.Context, t payment.Transfer, product string, payee map[string]any) (payment.TransferResult, error) {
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
		"product_code": product,
		"biz_scene":    transferScene,
		"order_title":  clip(title, 64),
		"payee_info":   payee,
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

func (p *Provider) queryTransfer(ctx context.Context, t payment.Transfer, product string) (payment.TransferResult, error) {
	if !p.CertMode() {
		return payment.TransferResult{}, errNotCertMode
	}
	node, err := p.call(ctx, "alipay.fund.trans.common.query", map[string]any{
		"out_biz_no": t.TransferNo, "product_code": product, "biz_scene": transferScene,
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
