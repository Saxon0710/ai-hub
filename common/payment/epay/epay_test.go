package epay

import (
	"net/url"
	"strings"
	"testing"
)

const goldenSign = "5a849fb890c7f2d038a44acc6fcdb103" // md5("money=1.00&out_trade_no=T1&pid=1000KEY")

func cloneValues(src url.Values) url.Values {
	dst := url.Values{}
	for k, v := range src {
		dst[k] = append([]string(nil), v...)
	}
	return dst
}

func TestSignMatchesGolden(t *testing.T) {
	params := url.Values{"pid": {"1000"}, "out_trade_no": {"T1"}, "money": {"1.00"}}
	if got := Sign(params, "KEY"); got != goldenSign {
		t.Fatalf("Sign() = %s, want %s", got, goldenSign)
	}
}

func TestSignIgnoresSignTypeAndEmptyValues(t *testing.T) {
	params := url.Values{"pid": {"1000"}, "out_trade_no": {"T1"}, "money": {"1.00"}}
	params.Set("sign_type", "MD5")
	params.Set("name", "")
	if got := Sign(params, "KEY"); got != goldenSign {
		t.Fatalf("Sign() = %s, want unchanged %s", got, goldenSign)
	}
}

func TestVerify(t *testing.T) {
	params := url.Values{"pid": {"1000"}, "out_trade_no": {"T1"}, "money": {"1.00"}, "trade_status": {"TRADE_SUCCESS"}}
	params.Set("sign", Sign(params, "KEY"))
	if !Verify(params, "KEY") {
		t.Fatal("Verify() rejected a valid signature")
	}

	// 部分平台返回大写签名
	upper := cloneValues(params)
	upper.Set("sign", strings.ToUpper(upper.Get("sign")))
	if !Verify(upper, "KEY") {
		t.Fatal("Verify() rejected an uppercase signature")
	}

	// 篡改金额后签名失效
	tampered := cloneValues(params)
	tampered.Set("money", "0.01")
	if Verify(tampered, "KEY") {
		t.Fatal("Verify() accepted a tampered money param")
	}

	// 密钥不匹配
	if Verify(params, "WRONG") {
		t.Fatal("Verify() accepted a wrong key")
	}

	// 缺少签名
	missing := cloneValues(params)
	missing.Del("sign")
	if Verify(missing, "KEY") {
		t.Fatal("Verify() accepted a request without sign")
	}
}

func TestSubmitURL(t *testing.T) {
	cases := map[string]string{
		"https://pay.example.com":   "https://pay.example.com/submit.php",
		"https://pay.example.com/":  "https://pay.example.com/submit.php",
		"https://pay.example.com//": "https://pay.example.com/submit.php",
	}
	for in, want := range cases {
		if got := SubmitURL(in); got != want {
			t.Errorf("SubmitURL(%q) = %q, want %q", in, got, want)
		}
	}
}
