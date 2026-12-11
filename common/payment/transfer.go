package payment

import "context"

// Transferer 是能把商户余额转到个人账户的渠道（代付），用于提现自动打款。
//
// 实现要点和退款一样：
//   - 按 TransferNo 幂等，同一个单号重复调用不会重复打款；
//   - 结果不明（网络超时、渠道系统繁忙）时返回 Done=false、Failed=false、err=nil，
//     调用方保持“打款中”，稍后用 QueryTransfer 查清楚；
//   - 只有渠道明确表示没有打款时才返回 Failed=true，这时调用方才可以换新单号重试。
//
// 返回的 error 一律按结果不明处理。
type Transferer interface {
	Transfer(ctx context.Context, t Transfer) (TransferResult, error)
	// QueryTransfer 查询打款结果。渠道查不到这个单号时返回 NotFound=true（请求没有到达渠道），
	// 调用方用同一个单号重新调用 Transfer。
	QueryTransfer(ctx context.Context, t Transfer) (TransferResult, error)
}

// Transfer 是一笔打款。
type Transfer struct {
	TransferNo   string // 商户打款单号，全局唯一，最长 32 个字符
	AmountCents  int64
	PayeeAccount string // 收款账号，例如支付宝登录名（手机号或邮箱）
	PayeeName    string // 收款人真实姓名，渠道会核对
	Title        string // 收款人账单上显示的标题
	Remark       string
}

type TransferResult struct {
	Done       bool   // 已到账
	Failed     bool   // 确定没有打款
	NotFound   bool   // 只用于 QueryTransfer：渠道没有这笔单
	ChannelRef string // 渠道流水号
	Reason     string // 失败原因，给运营看
	Raw        string
}
