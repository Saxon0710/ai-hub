package controller

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/go-pay/gopay"
	"github.com/go-pay/gopay/alipay"

	"github.com/songquanpeng/one-api/common"
	"github.com/songquanpeng/one-api/common/config"
	"github.com/songquanpeng/one-api/common/ctxkey"
	"github.com/songquanpeng/one-api/common/i18n"
	"github.com/songquanpeng/one-api/common/logger"
	"github.com/songquanpeng/one-api/model"
)

type alipayOrderRequest struct {
	Money float64 `json:"money"` // 实付金额，单位：元
}

// alipayEnabled 支付宝直连是否已启用且配置完整
func alipayEnabled() bool {
	return config.PayAlipayEnabled && config.PayAlipayAppId != "" &&
		config.PayAlipayPrivateKey != "" && config.PayAlipayPublicKey != ""
}

// normalizeAlipayKey 去掉从平台复制时可能带上的 PEM 头尾与空白，保留纯 base64。
// gopay 会自行包装成 PEM 并同时兼容 PKCS1 / PKCS8 解析。
func normalizeAlipayKey(key string) string {
	lines := make([]string, 0, 8)
	for _, line := range strings.Split(key, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "-----") {
			continue
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "")
}

// newAlipayClient 根据当前配置构造支付宝客户端（应用私钥 + 环境）
func newAlipayClient() (*alipay.Client, error) {
	client, err := alipay.NewClient(config.PayAlipayAppId, normalizeAlipayKey(config.PayAlipayPrivateKey), config.PayAlipayIsProduction)
	if err != nil {
		return nil, err
	}
	client.SetLocation("Asia/Shanghai")
	return client, nil
}

// RequestAlipay 创建充值订单并返回支付宝电脑网站支付跳转地址（参数由服务端签名）。
func RequestAlipay(c *gin.Context) {
	if !alipayEnabled() {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": "管理员未开启支付宝直连支付",
		})
		return
	}
	req := alipayOrderRequest{}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": i18n.Translate(c, "invalid_parameter"),
		})
		return
	}
	moneyCents := moneyToCents(req.Money)
	if moneyCents <= 0 || moneyCents < moneyToCents(config.MinTopUp) || moneyCents > moneyToCents(config.MaxTopUp) {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": fmt.Sprintf("充值金额需在 %.2f 元到 %.2f 元之间", config.MinTopUp, config.MaxTopUp),
		})
		return
	}
	if config.PayPrice <= 0 {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": "充值价格配置错误，请联系管理员",
		})
		return
	}
	amount := topUpAmount(moneyCents)
	if amount <= 0 {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": "充值金额过小",
		})
		return
	}
	client, err := newAlipayClient()
	if err != nil {
		logger.Errorf(c.Request.Context(), "init alipay client failed: %v", err)
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": "支付宝配置错误，请联系管理员",
		})
		return
	}
	topUp, err := model.CreateTopUp(c.GetInt(ctxkey.Id), moneyCents, amount, "alipay_direct")
	if err != nil {
		logger.Errorf(c.Request.Context(), "create topup order failed: %v", err)
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": "创建订单失败",
		})
		return
	}

	baseUrl := serverBaseUrl(c)
	client.SetNotifyUrl(baseUrl + "/api/pay/alipay/notify")
	client.SetReturnUrl(baseUrl + "/panel/topup")
	bm := gopay.BodyMap{}
	bm.Set("out_trade_no", topUp.TradeNo)
	bm.Set("total_amount", fmt.Sprintf("%.2f", float64(moneyCents)/100))
	bm.Set("subject", fmt.Sprintf("%s 额度充值", config.SystemName))
	bm.Set("timeout_express", "30m")
	payUrl, err := client.TradePagePay(context.Background(), bm)
	if err != nil {
		logger.Errorf(c.Request.Context(), "alipay TradePagePay failed: %v", err)
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": "创建支付宝支付失败，请稍后重试",
		})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data": gin.H{
			"trade_no": topUp.TradeNo,
			"url":      payUrl,
		},
	})
}

// AlipayNotify 接收支付宝异步通知（POST 表单）。
// 验签 + 校验应用/状态/金额后幂等入账，成功响应纯文本 success（否则支付宝会重试）。
func AlipayNotify(c *gin.Context) {
	ctx := c.Request.Context()
	fail := func(reason string) {
		logger.Warnf(ctx, "alipay notify rejected: %s", reason)
		c.String(http.StatusOK, "fail")
	}
	if !alipayEnabled() {
		fail("alipay not enabled")
		return
	}
	// 注意：VerifySign 会从 bm 中移除 sign / sign_type，其余参数保持不变
	bm, err := alipay.ParseNotifyToBodyMap(c.Request)
	if err != nil {
		fail("invalid notify form")
		return
	}
	ok, err := alipay.VerifySign(normalizeAlipayKey(config.PayAlipayPublicKey), bm)
	if err != nil || !ok {
		fail("invalid sign")
		return
	}
	if bm.GetString("app_id") != config.PayAlipayAppId {
		fail("app_id mismatch")
		return
	}
	tradeStatus := bm.GetString("trade_status")
	if tradeStatus != "TRADE_SUCCESS" && tradeStatus != "TRADE_FINISHED" {
		fail("trade status: " + tradeStatus)
		return
	}
	tradeNo := bm.GetString("out_trade_no")
	topUp, err := model.GetTopUpByTradeNo(tradeNo)
	if err != nil {
		fail("order not found: " + tradeNo)
		return
	}
	paid, err := strconv.ParseFloat(bm.GetString("total_amount"), 64)
	if err != nil || moneyToCents(paid) != topUp.Money {
		fail(fmt.Sprintf("money mismatch: order %d, notified %q", topUp.Money, bm.GetString("total_amount")))
		return
	}
	topUp, completed, err := model.CompleteTopUp(tradeNo)
	if err != nil {
		logger.Errorf(ctx, "complete topup order %s failed: %v", tradeNo, err)
		fail("complete order failed")
		return
	}
	if completed {
		model.RecordTopupLog(ctx, topUp.UserId, fmt.Sprintf("在线充值成功（支付宝直连），到账 %s，实付 ¥%.2f，订单号 %s",
			common.LogQuota(topUp.Amount), float64(topUp.Money)/100, topUp.TradeNo), int(topUp.Amount))
		logger.Infof(ctx, "alipay topup order %s completed, user #%d credited %d quota", tradeNo, topUp.UserId, topUp.Amount)
	}
	c.String(http.StatusOK, "success")
}
