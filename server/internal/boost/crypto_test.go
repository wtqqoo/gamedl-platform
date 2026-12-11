package boost

import (
	"bytes"
	"testing"
)

func TestCredentialSealOpen(t *testing.T) {
	m := &Module{cfg: Config{CredentialKey: bytes.Repeat([]byte{7}, 32)}}
	c := Credential{Account: "player01", Password: "s3cret!", Note: "别动皮肤"}
	sealed, err := m.seal(c, "20261025000001")
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(sealed, []byte("s3cret!")) || bytes.Contains(sealed, []byte("player01")) {
		t.Fatal("plaintext leaked into ciphertext")
	}
	got, err := m.open(sealed, "20261025000001")
	if err != nil || got != c {
		t.Fatalf("open: %+v %v", got, err)
	}
	// 换到别的订单号上解不开
	if _, err := m.open(sealed, "20261025000002"); err == nil {
		t.Fatal("ciphertext must be bound to its order")
	}
	// 换密钥解不开
	other := &Module{cfg: Config{CredentialKey: bytes.Repeat([]byte{8}, 32)}}
	if _, err := other.open(sealed, "20261025000001"); err == nil {
		t.Fatal("wrong key must fail")
	}
	// 同样的明文每次加密结果不同（随机 nonce）
	again, _ := m.seal(c, "20261025000001")
	if bytes.Equal(sealed, again) {
		t.Fatal("nonce must be random")
	}
}

func TestQuote(t *testing.T) {
	ranks := []string{"青铜", "白银", "黄金", "铂金", "钻石"}
	it := Item{HoursPerStep: 10, StepPrices: map[string]int64{"白银": 100, "黄金": 200, "铂金": 300}}
	q, err := quote(it, ranks, "白银", "钻石")
	if err != nil || q.AmountCents != 600 || q.Steps != 3 || q.PromisedHours != 30 || len(q.Breakdown) != 3 {
		t.Fatalf("quote: %+v %v", q, err)
	}
	if _, err := quote(it, ranks, "青铜", "黄金"); err != ErrNotOffered {
		t.Fatalf("missing step: %v", err)
	}
	for _, c := range [][2]string{{"黄金", "黄金"}, {"钻石", "白银"}, {"王者", "钻石"}} {
		if _, err := quote(it, ranks, c[0], c[1]); err == nil {
			t.Fatalf("%v accepted", c)
		}
	}
}
