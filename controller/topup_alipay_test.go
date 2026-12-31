package controller

import (
	"bytes"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/songquanpeng/one-api/common"
	"github.com/songquanpeng/one-api/common/config"
	"github.com/songquanpeng/one-api/common/ctxkey"
	"github.com/songquanpeng/one-api/common/random"
	"github.com/songquanpeng/one-api/model"
)

const testAlipayAppId = "2021000000000001"

// setupAlipayTest 准备独立 SQLite、支付宝直连配置与两对 RSA 密钥：
// appPriv 模拟「应用私钥」（用于给下单请求签名）；alipayPriv 模拟「支付宝私钥」（用于给异步通知签名）。
func setupAlipayTest(t *testing.T) (user *model.User, appPriv *rsa.PrivateKey, alipayPriv *rsa.PrivateKey) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	common.SQLitePath = filepath.Join(t.TempDir(), "test.db")
	model.InitDB()
	model.InitLogDB()
	t.Cleanup(func() {
		if sqlDB, err := model.DB.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	user = &model.User{Username: "alipay-test", Password: "test-password", AffCode: random.GetRandomString(4), AccessToken: random.GetUUID()}
	if err := model.DB.Create(user).Error; err != nil {
		t.Fatalf("create user: %v", err)
	}

	var err error
	appPriv, err = rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate app key: %v", err)
	}
	alipayPriv, err = rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate alipay key: %v", err)
	}
	privDER, err := x509.MarshalPKCS8PrivateKey(appPriv)
	if err != nil {
		t.Fatalf("marshal app private key: %v", err)
	}
	alipayPubDER, err := x509.MarshalPKIXPublicKey(&alipayPriv.PublicKey)
	if err != nil {
		t.Fatalf("marshal alipay public key: %v", err)
	}

	oldEnabled, oldAppId, oldPriv := config.PayAlipayEnabled, config.PayAlipayAppId, config.PayAlipayPrivateKey
	oldPub, oldProd := config.PayAlipayPublicKey, config.PayAlipayIsProduction
	oldPrice, oldMin, oldMax, oldServer := config.PayPrice, config.MinTopUp, config.MaxTopUp, config.ServerAddress
	t.Cleanup(func() {
		config.PayAlipayEnabled, config.PayAlipayAppId, config.PayAlipayPrivateKey = oldEnabled, oldAppId, oldPriv
		config.PayAlipayPublicKey, config.PayAlipayIsProduction = oldPub, oldProd
		config.PayPrice, config.MinTopUp, config.MaxTopUp, config.ServerAddress = oldPrice, oldMin, oldMax, oldServer
	})
	config.PayAlipayEnabled = true
	config.PayAlipayAppId = testAlipayAppId
	config.PayAlipayPrivateKey = base64.StdEncoding.EncodeToString(privDER) // PKCS8 原始 base64（与平台复制格式一致）
	config.PayAlipayPublicKey = base64.StdEncoding.EncodeToString(alipayPubDER)
	config.PayAlipayIsProduction = false
	config.PayPrice = 7
	config.MinTopUp = 1
	config.MaxTopUp = 1000
	config.ServerAddress = "https://hub.example.com"
	return user, appPriv, alipayPriv
}

type alipayOrderResponse struct {
	Success bool   `json:"success"`
	Message string `json:"message"`
	Data    struct {
		TradeNo string `json:"trade_no"`
		Url     string `json:"url"`
	} `json:"data"`
}

func createAlipayTestOrder(t *testing.T, userId int, money float64) alipayOrderResponse {
	t.Helper()
	body := `{"money":` + strconvFormatFloat(money) + `}`
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/pay/alipay", bytes.NewBufferString(body))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Set(ctxkey.Id, userId)
	RequestAlipay(c)

	var resp alipayOrderResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode response: %v, body=%s", err, w.Body.String())
	}
	return resp
}

func strconvFormatFloat(f float64) string {
	b, _ := json.Marshal(f)
	return string(b)
}

// alipaySignContent 按支付宝异步通知 RSA2 规则拼接待签名串：排除 sign/sign_type/空值，按键名升序拼接 k=v&...
func alipaySignContent(params map[string]string) string {
	return alipaySignContentWith(params, true)
}

// alipayRequestSignContent 支付宝接口请求签名串：请求只排除 sign，sign_type 参与签名
func alipayRequestSignContent(params map[string]string) string {
	return alipaySignContentWith(params, false)
}

func alipaySignContentWith(params map[string]string, excludeSignType bool) string {
	keys := make([]string, 0, len(params))
	for k, v := range params {
		if k == "sign" || (excludeSignType && k == "sign_type") || v == "" {
			continue
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)
	pairs := make([]string, 0, len(keys))
	for _, k := range keys {
		pairs = append(pairs, k+"="+params[k])
	}
	return strings.Join(pairs, "&")
}

func signAlipayParams(t *testing.T, params map[string]string, priv *rsa.PrivateKey) string {
	t.Helper()
	h := sha256.New()
	h.Write([]byte(alipaySignContent(params)))
	sig, err := rsa.SignPKCS1v15(rand.Reader, priv, crypto.SHA256, h.Sum(nil))
	if err != nil {
		t.Fatalf("sign alipay params: %v", err)
	}
	return base64.StdEncoding.EncodeToString(sig)
}

func TestRequestAlipayValidation(t *testing.T) {
	user, _, _ := setupAlipayTest(t)

	config.PayAlipayEnabled = false
	if resp := createAlipayTestOrder(t, user.Id, 10); resp.Success || resp.Message != "管理员未开启支付宝直连支付" {
		t.Fatalf("disabled: got success=%v message=%q", resp.Success, resp.Message)
	}
	config.PayAlipayEnabled = true

	for _, money := range []float64{0.5, 99999} {
		if resp := createAlipayTestOrder(t, user.Id, money); resp.Success {
			t.Errorf("money=%v: expected rejection, got success", money)
		}
	}
}

func TestRequestAlipayCreatesOrderAndSignedURL(t *testing.T) {
	user, appPriv, _ := setupAlipayTest(t)
	resp := createAlipayTestOrder(t, user.Id, 10)
	if !resp.Success {
		t.Fatalf("order failed: %s", resp.Message)
	}
	if resp.Data.TradeNo == "" || resp.Data.Url == "" {
		t.Fatalf("missing trade_no or url: %+v", resp.Data)
	}

	parsed, err := url.Parse(resp.Data.Url)
	if err != nil {
		t.Fatalf("parse pay url: %v", err)
	}
	// 沙箱环境网关
	if !strings.Contains(parsed.Host, "alipaydev.com") || parsed.Path != "/gateway.do" {
		t.Errorf("unexpected gateway: %s", resp.Data.Url)
	}
	q := parsed.Query()
	params := map[string]string{}
	for k := range q {
		params[k] = q.Get(k)
	}
	if params["app_id"] != testAlipayAppId || params["method"] != "alipay.trade.page.pay" || params["sign_type"] != "RSA2" {
		t.Errorf("unexpected common params: app_id=%s method=%s sign_type=%s", params["app_id"], params["method"], params["sign_type"])
	}
	if params["notify_url"] != "https://hub.example.com/api/pay/alipay/notify" || params["return_url"] != "https://hub.example.com/panel/topup" {
		t.Errorf("unexpected callback urls: notify=%s return=%s", params["notify_url"], params["return_url"])
	}
	var biz struct {
		OutTradeNo  string `json:"out_trade_no"`
		TotalAmount string `json:"total_amount"`
		Subject     string `json:"subject"`
		ProductCode string `json:"product_code"`
	}
	if err := json.Unmarshal([]byte(params["biz_content"]), &biz); err != nil {
		t.Fatalf("decode biz_content: %v (%s)", err, params["biz_content"])
	}
	if biz.OutTradeNo != resp.Data.TradeNo || biz.TotalAmount != "10.00" || biz.ProductCode != "FAST_INSTANT_TRADE_PAY" || !strings.Contains(biz.Subject, "额度充值") {
		t.Errorf("unexpected biz_content: %+v", biz)
	}
	// 用应用公钥验证请求签名（确认服务端使用应用私钥正确签名）
	sigBytes, err := base64.StdEncoding.DecodeString(params["sign"])
	if err != nil {
		t.Fatalf("decode sign: %v", err)
	}
	sum := sha256.Sum256([]byte(alipayRequestSignContent(params)))
	if err := rsa.VerifyPKCS1v15(&appPriv.PublicKey, crypto.SHA256, sum[:], sigBytes); err != nil {
		t.Errorf("request signature does not verify with app public key: %v", err)
	}

	order, err := model.GetTopUpByTradeNo(resp.Data.TradeNo)
	if err != nil {
		t.Fatalf("order not found: %v", err)
	}
	if order.Amount != 714285 || order.Money != 1000 || order.Status != model.TopUpStatusPending || order.PayMethod != "alipay_direct" || order.UserId != user.Id {
		t.Errorf("unexpected order: %+v", order)
	}
}

func callAlipayNotify(t *testing.T, params url.Values) string {
	t.Helper()
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	req := httptest.NewRequest(http.MethodPost, "/api/pay/alipay/notify", strings.NewReader(params.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	c.Request = req
	AlipayNotify(c)
	return w.Body.String()
}

// buildAlipayNotify 构造一条由「支付宝私钥」签名的异步通知
func buildAlipayNotify(t *testing.T, tradeNo, totalAmount, appId, tradeStatus string, alipayPriv *rsa.PrivateKey) url.Values {
	t.Helper()
	params := map[string]string{
		"notify_time":    "2026-01-01 12:00:00",
		"notify_type":    "trade_status_sync",
		"notify_id":      "2026010100000000000000000001",
		"app_id":         appId,
		"charset":        "utf-8",
		"version":        "1.0",
		"trade_no":       "2026010122001400000000000001",
		"out_trade_no":   tradeNo,
		"trade_status":   tradeStatus,
		"total_amount":   totalAmount,
		"receipt_amount": totalAmount,
		"subject":        "AI Hub 额度充值",
	}
	params["sign"] = signAlipayParams(t, params, alipayPriv)
	params["sign_type"] = "RSA2"
	values := url.Values{}
	for k, v := range params {
		values.Set(k, v)
	}
	return values
}

func TestAlipayNotifyFlow(t *testing.T) {
	user, _, alipayPriv := setupAlipayTest(t)
	order, err := model.CreateTopUp(user.Id, 1000, 714285, "alipay")
	if err != nil {
		t.Fatalf("CreateTopUp: %v", err)
	}

	// 错误签名：篡改金额但不重新签名
	tamperedSign := buildAlipayNotify(t, order.TradeNo, "10.00", testAlipayAppId, "TRADE_SUCCESS", alipayPriv)
	tamperedSign.Set("total_amount", "0.01")
	if got := callAlipayNotify(t, tamperedSign); got != "fail" {
		t.Errorf("tampered sign: got %q", got)
	}
	// 用其它私钥签名（非支付宝私钥）
	otherPriv, _ := rsa.GenerateKey(rand.Reader, 2048)
	if got := callAlipayNotify(t, buildAlipayNotify(t, order.TradeNo, "10.00", testAlipayAppId, "TRADE_SUCCESS", otherPriv)); got != "fail" {
		t.Errorf("wrong signer: got %q", got)
	}
	// 签名正确但金额与订单不符
	if got := callAlipayNotify(t, buildAlipayNotify(t, order.TradeNo, "0.01", testAlipayAppId, "TRADE_SUCCESS", alipayPriv)); got != "fail" {
		t.Errorf("money mismatch: got %q", got)
	}
	// 签名正确但 app_id 不是本应用
	if got := callAlipayNotify(t, buildAlipayNotify(t, order.TradeNo, "10.00", "2021999999999999", "TRADE_SUCCESS", alipayPriv)); got != "fail" {
		t.Errorf("app_id mismatch: got %q", got)
	}
	// 签名正确但状态不是成功
	if got := callAlipayNotify(t, buildAlipayNotify(t, order.TradeNo, "10.00", testAlipayAppId, "WAIT_BUYER_PAY", alipayPriv)); got != "fail" {
		t.Errorf("non-success status: got %q", got)
	}
	// 未知订单
	if got := callAlipayNotify(t, buildAlipayNotify(t, "missing-trade-no", "10.00", testAlipayAppId, "TRADE_SUCCESS", alipayPriv)); got != "fail" {
		t.Errorf("unknown order: got %q", got)
	}
	if quota, _ := model.GetUserQuota(user.Id); quota != 0 {
		t.Fatalf("quota changed after rejected notifications: %d", quota)
	}

	// 合法通知
	valid := buildAlipayNotify(t, order.TradeNo, "10.00", testAlipayAppId, "TRADE_SUCCESS", alipayPriv)
	if got := callAlipayNotify(t, valid); got != "success" {
		t.Fatalf("valid notify: got %q", got)
	}
	if quota, _ := model.GetUserQuota(user.Id); quota != 714285 {
		t.Errorf("quota after notify = %d, want 714285", quota)
	}
	// 重复通知幂等
	if got := callAlipayNotify(t, valid); got != "success" {
		t.Errorf("duplicate notify: got %q", got)
	}
	if quota, _ := model.GetUserQuota(user.Id); quota != 714285 {
		t.Errorf("quota after duplicate notify = %d, want 714285", quota)
	}
	updated, err := model.GetTopUpByTradeNo(order.TradeNo)
	if err != nil || updated.Status != model.TopUpStatusSuccess || updated.CompleteTime == 0 {
		t.Errorf("order not completed: %+v, err=%v", updated, err)
	}
}
