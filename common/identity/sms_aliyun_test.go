package identity

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// 阿里云文档里的签名示例（https://help.aliyun.com/zh/sdk/product-overview/rpc-mechanism）
func TestAliyunSignDocExample(t *testing.T) {
	params := map[string]string{
		"AccessKeyId": "testid", "Action": "DescribeRegions", "Format": "XML",
		"SignatureMethod": "HMAC-SHA1", "SignatureNonce": "3ee8c1b8-83d3-44af-a94f-4e0ad82fd6cf", "SignatureVersion": "1.0",
		"Timestamp": "2016-02-23T12:46:24Z", "Version": "2014-05-26",
	}
	if _, sig := aliyunSign(params, "testsecret"); sig != "OLeaidS1JvxuMvnyHOwuJ+uX5qY=" {
		t.Fatalf("signature = %s", sig)
	}
}

func TestAliyunSMSSend(t *testing.T) {
	var got map[string]string
	code := "OK"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		got = map[string]string{}
		for k := range q {
			if k != "Signature" {
				got[k] = q.Get(k)
			}
		}
		if _, sig := aliyunSign(got, "secret"); sig != q.Get("Signature") {
			t.Errorf("signature mismatch")
		}
		json.NewEncoder(w).Encode(map[string]string{"Code": code, "Message": "msg", "RequestId": "req-1"})
	}))
	defer srv.Close()
	s, err := NewAliyunSMS(AliyunSMSConfig{AccessKeyID: "id", AccessKeySecret: "secret", SignName: "代练市场",
		Templates: map[Purpose]string{PurposeLogin: "SMS_1", PurposeResetPassword: "SMS_2"}, Endpoint: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Send(t.Context(), "13800000000", PurposeLogin, "123456"); err != nil {
		t.Fatal(err)
	}
	if got["PhoneNumbers"] != "13800000000" || got["TemplateCode"] != "SMS_1" || got["TemplateParam"] != `{"code":"123456"}` || got["SignName"] != "代练市场" {
		t.Fatalf("params %v", got)
	}
	s.Send(t.Context(), "13800000000", PurposeResetPassword, "1")
	if got["TemplateCode"] != "SMS_2" {
		t.Fatal("purpose template")
	}
	s.Send(t.Context(), "13800000000", PurposeBindPhone, "1")
	if got["TemplateCode"] != "SMS_1" {
		t.Fatal("fallback template")
	}
	code = "isv.BUSINESS_LIMIT_CONTROL"
	if err := s.Send(t.Context(), "13800000000", PurposeLogin, "1"); err == nil || !strings.Contains(err.Error(), "LIMIT") {
		t.Fatalf("error: %v", err)
	}
}
