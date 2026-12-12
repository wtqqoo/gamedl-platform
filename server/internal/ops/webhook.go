package ops

import "gameplatform/internal/groupbot"

// Webhook 和 NewWebhook 在 groupbot 里，商家订单提醒也要用；这里保留名字给告警配置用。
type Webhook = groupbot.Webhook

var NewWebhook = groupbot.NewWebhook
