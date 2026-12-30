package controller

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/songquanpeng/one-api/common"
	"github.com/songquanpeng/one-api/common/config"
	"github.com/songquanpeng/one-api/common/ctxkey"
	"github.com/songquanpeng/one-api/common/payment/epay"
	"github.com/songquanpeng/one-api/common/random"
	"github.com/songquanpeng/one-api/model"
)

const (
	testPayPid    = "1000"
	testPaySecret = "test-secret"
	testPayPrice  = 7.0
)

// setupPaymentTest 准备独立 SQLite 与支付配置，并在测试结束时恢复全局配置
func setupPaymentTest(t *testing.T) *model.User {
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
	user := &model.User{Username: "pay-test", Password: "test-password", AffCode: random.GetRandomString(4), AccessToken: random.GetUUID()}
	if err := model.DB.Create(user).Error; err != nil {
		t.Fatalf("create user: %v", err)
	}

	oldEnabled, oldAddress, oldPid, oldSecret := config.PayEpayEnabled, config.PayEpayAddress, config.PayEpayPid, config.PayEpaySecret
	oldMethods, oldPrice, oldMin, oldMax, oldServer := config.PayEpayMethods, config.PayPrice, config.MinTopUp, config.MaxTopUp, config.ServerAddress
	t.Cleanup(func() {
		config.PayEpayEnabled, config.PayEpayAddress, config.PayEpayPid, config.PayEpaySecret = oldEnabled, oldAddress, oldPid, oldSecret
		config.PayEpayMethods, config.PayPrice, config.MinTopUp, config.MaxTopUp, config.ServerAddress = oldMethods, oldPrice, oldMin, oldMax, oldServer
	})
	config.PayEpayEnabled = true
	config.PayEpayAddress = "https://pay.example.com"
	config.PayEpayPid = testPayPid
	config.PayEpaySecret = testPaySecret
	config.PayEpayMethods = "alipay,wxpay"
	config.PayPrice = testPayPrice
	config.MinTopUp = 1
	config.MaxTopUp = 1000
	config.ServerAddress = "https://hub.example.com"
	return user
}

type payOrderResponse struct {
	Success bool   `json:"success"`
	Message string `json:"message"`
	Data    struct {
		TradeNo string            `json:"trade_no"`
		Url     string            `json:"url"`
		Method  string            `json:"method"`
		Params  map[string]string `json:"params"`
	} `json:"data"`
}

func createTestOrder(t *testing.T, userId int, money float64, method string) payOrderResponse {
	t.Helper()
	body := `{"money":` + strconv.FormatFloat(money, 'f', -1, 64) + `,"pay_method":"` + method + `"}`
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/pay/epay", bytes.NewBufferString(body))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Set(ctxkey.Id, userId)
	RequestEpay(c)

	var resp payOrderResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode response: %v, body=%s", err, w.Body.String())
	}
	return resp
}

func TestRequestEpayValidation(t *testing.T) {
	user := setupPaymentTest(t)

	config.PayEpayEnabled = false
	if resp := createTestOrder(t, user.Id, 10, "alipay"); resp.Success || resp.Message != "管理员未开启在线支付" {
		t.Fatalf("disabled: got success=%v message=%q", resp.Success, resp.Message)
	}
	config.PayEpayEnabled = true

	cases := []struct {
		money  float64
		method string
	}{
		{0.5, "alipay"},
		{99999, "alipay"},
		{10, "bitcoin"},
	}
	for _, tc := range cases {
		if resp := createTestOrder(t, user.Id, tc.money, tc.method); resp.Success {
			t.Errorf("money=%v method=%q: expected rejection, got success", tc.money, tc.method)
		}
	}
}

func TestRequestEpaySignsAndCreatesOrder(t *testing.T) {
	user := setupPaymentTest(t)
	resp := createTestOrder(t, user.Id, 10, "alipay")
	if !resp.Success {
		t.Fatalf("order failed: %s", resp.Message)
	}
	params := resp.Data.Params
	if resp.Data.Url != "https://pay.example.com/submit.php" || resp.Data.Method != "POST" {
		t.Errorf("unexpected gateway: %+v", resp.Data)
	}
	if params["pid"] != testPayPid || params["out_trade_no"] != resp.Data.TradeNo || params["money"] != "10.00" || params["type"] != "alipay" {
		t.Errorf("unexpected params: %v", params)
	}
	if params["notify_url"] != "https://hub.example.com/api/pay/epay/notify" || params["return_url"] != "https://hub.example.com/panel/topup" {
		t.Errorf("unexpected callback urls: %v", params)
	}
	values := url.Values{}
	for k, v := range params {
		values.Set(k, v)
	}
	if params["sign"] != epay.Sign(values, testPaySecret) {
		t.Errorf("sign mismatch: got %s", params["sign"])
	}

	order, err := model.GetTopUpByTradeNo(resp.Data.TradeNo)
	if err != nil {
		t.Fatalf("order not found: %v", err)
	}
	// 10 元 / 7 元每 $1 * 500000 quota = 714285
	if order.Amount != 714285 || order.Money != 1000 || order.Status != model.TopUpStatusPending || order.UserId != user.Id {
		t.Errorf("unexpected order: %+v", order)
	}
}

func callNotify(t *testing.T, params url.Values) string {
	t.Helper()
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	req := httptest.NewRequest(http.MethodPost, "/api/pay/epay/notify", strings.NewReader(params.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	c.Request = req
	EpayNotify(c)
	return w.Body.String()
}

func signedNotify(tradeNo, money, secret string) url.Values {
	params := url.Values{}
	params.Set("pid", testPayPid)
	params.Set("trade_no", "EP20260101000001")
	params.Set("out_trade_no", tradeNo)
	params.Set("type", "alipay")
	params.Set("name", "AI Hub 额度充值")
	params.Set("money", money)
	params.Set("trade_status", "TRADE_SUCCESS")
	params.Set("sign", epay.Sign(params, secret))
	params.Set("sign_type", "MD5")
	return params
}

func TestEpayNotifyFlow(t *testing.T) {
	user := setupPaymentTest(t)
	order, err := model.CreateTopUp(user.Id, 1000, 714285, "alipay")
	if err != nil {
		t.Fatalf("CreateTopUp: %v", err)
	}

	// 错误密钥签名
	if got := callNotify(t, signedNotify(order.TradeNo, "10.00", "wrong-secret")); got != "fail" {
		t.Errorf("wrong secret: got %q", got)
	}
	// 签名正确但金额与订单不符
	if got := callNotify(t, signedNotify(order.TradeNo, "0.01", testPaySecret)); got != "fail" {
		t.Errorf("money mismatch: got %q", got)
	}
	// 未知订单
	if got := callNotify(t, signedNotify("missing-trade-no", "10.00", testPaySecret)); got != "fail" {
		t.Errorf("unknown order: got %q", got)
	}
	if quota, _ := model.GetUserQuota(user.Id); quota != 0 {
		t.Fatalf("quota changed after rejected notifications: %d", quota)
	}

	// 合法通知
	valid := signedNotify(order.TradeNo, "10.00", testPaySecret)
	if got := callNotify(t, valid); got != "success" {
		t.Fatalf("valid notify: got %q", got)
	}
	if quota, _ := model.GetUserQuota(user.Id); quota != 714285 {
		t.Errorf("quota after notify = %d, want 714285", quota)
	}
	// 重复通知幂等
	if got := callNotify(t, valid); got != "success" {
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

func TestGetUserTopUpOrderOwnership(t *testing.T) {
	user := setupPaymentTest(t)
	order, err := model.CreateTopUp(user.Id, 1000, 714285, "alipay")
	if err != nil {
		t.Fatalf("CreateTopUp: %v", err)
	}
	other := &model.User{Username: "other-user", Password: "test-password", AffCode: random.GetRandomString(4), AccessToken: random.GetUUID()}
	if err := model.DB.Create(other).Error; err != nil {
		t.Fatalf("create other user: %v", err)
	}

	getOrder := func(userId int, tradeNo string) (bool, string) {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodGet, "/api/user/topup/order?trade_no="+tradeNo, nil)
		c.Set(ctxkey.Id, userId)
		GetUserTopUpOrder(c)
		var resp struct {
			Success bool `json:"success"`
			Data    struct {
				Status string `json:"status"`
			} `json:"data"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("decode: %v body=%s", err, w.Body.String())
		}
		return resp.Success, resp.Data.Status
	}

	if ok, _ := getOrder(other.Id, order.TradeNo); ok {
		t.Error("other user should not see someone else's order")
	}
	if ok, status := getOrder(user.Id, order.TradeNo); !ok || status != model.TopUpStatusPending {
		t.Errorf("owner query: ok=%v status=%q", ok, status)
	}
}
