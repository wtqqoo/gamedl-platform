package boost

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/json"
	"errors"
)

// Credential 是买家交给打手的游戏账号。
type Credential struct {
	Account  string `json:"account"`
	Password string `json:"password"`
	Note     string `json:"note,omitempty"` // 例如“周末晚上不要上号”
}

// seal 用 AES-256-GCM 加密账号，订单号作为附加数据，密文换到别的订单上无法解密。
// 输出格式：nonce || ciphertext。
func (m *Module) seal(c Credential, orderNo string) ([]byte, error) {
	plain, err := json.Marshal(c)
	if err != nil {
		return nil, err
	}
	gcm, err := m.gcm()
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return gcm.Seal(nonce, nonce, plain, []byte(orderNo)), nil
}

// open 解密账号。只在接单打手查看时调用（第 3 步）。
func (m *Module) open(sealed []byte, orderNo string) (Credential, error) {
	gcm, err := m.gcm()
	if err != nil {
		return Credential{}, err
	}
	if len(sealed) < gcm.NonceSize() {
		return Credential{}, errors.New("boost: bad credential")
	}
	plain, err := gcm.Open(nil, sealed[:gcm.NonceSize()], sealed[gcm.NonceSize():], []byte(orderNo))
	if err != nil {
		return Credential{}, err
	}
	var c Credential
	return c, json.Unmarshal(plain, &c)
}

func (m *Module) gcm() (cipher.AEAD, error) {
	block, err := aes.NewCipher(m.cfg.CredentialKey)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}
