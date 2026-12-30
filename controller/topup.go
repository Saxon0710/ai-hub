package controller

import (
	"fmt"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/songquanpeng/one-api/common"
	"github.com/songquanpeng/one-api/common/config"
	"github.com/songquanpeng/one-api/common/ctxkey"
	"github.com/songquanpeng/one-api/common/i18n"
	"github.com/songquanpeng/one-api/common/logger"
	"github.com/songquanpeng/one-api/common/payment/epay"
	"github.com/songquanpeng/one-api/model"
)

// epayMethodNames 易支付支付方式：接口参数名 → 展示名
var epayMethodNames = map[string]string{
	"alipay": "支付宝",
	"wxpay":  "微信支付",
	"qqpay":  "QQ 钱包",
}

type epayOrderRequest struct {
	Money     float64 `json:"money"`      // 实付金额，单位：元
	PayMethod string  `json:"pay_method"` // alipay / wxpay / qqpay
}

func epayEnabled() bool {
	return config.PayEpayEnabled && config.PayEpayAddress != "" &&
		config.PayEpayPid != "" && config.PayEpaySecret != ""
}

// epayMethods 返回管理员开放且受支持的支付方式列表
func epayMethods() []string {
	methods := make([]string, 0)
	for _, m := range strings.Split(config.PayEpayMethods, ",") {
		m = strings.TrimSpace(m)
		if _, ok := epayMethodNames[m]; ok {
			methods = append(methods, m)
		}
	}
	return methods
}

func moneyToCents(f float64) int64 {
	return int64(math.Round(f * 100))
}

// topUpAmount 额度换算：PayPrice 元购买 QuotaPerUnit 额度（即 $1）
func topUpAmount(moneyCents int64) int64 {
	return int64(float64(moneyCents) / (config.PayPrice * 100) * config.QuotaPerUnit)
}

// serverBaseUrl 优先使用系统设置里的服务器地址；未设置则按请求推断（兼容反向代理）
func serverBaseUrl(c *gin.Context) string {
	if config.ServerAddress != "" {
		return strings.TrimRight(config.ServerAddress, "/")
	}
	scheme := strings.TrimSpace(strings.Split(c.GetHeader("X-Forwarded-Proto"), ",")[0])
	if scheme == "" {
		if c.Request.TLS != nil {
			scheme = "https"
		} else {
			scheme = "http"
		}
	}
	host := strings.TrimSpace(strings.Split(c.GetHeader("X-Forwarded-Host"), ",")[0])
	if host == "" {
		host = c.Request.Host
	}
	return scheme + "://" + host
}

// RequestEpay 创建充值订单并返回已签名的易支付参数，由前端组装表单提交到支付网关。
// 签名在服务端完成，商户密钥不会下发给前端。
func RequestEpay(c *gin.Context) {
	if !epayEnabled() {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": "管理员未开启在线支付",
		})
		return
	}
	req := epayOrderRequest{}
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
	allowed := false
	for _, m := range epayMethods() {
		if m == req.PayMethod {
			allowed = true
			break
		}
	}
	if !allowed {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": "不支持的支付方式",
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

	topUp, err := model.CreateTopUp(c.GetInt(ctxkey.Id), moneyCents, amount, req.PayMethod)
	if err != nil {
		logger.Errorf(c.Request.Context(), "create topup order failed: %v", err)
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": "创建订单失败",
		})
		return
	}

	baseUrl := serverBaseUrl(c)
	params := url.Values{}
	params.Set("pid", config.PayEpayPid)
	params.Set("type", req.PayMethod)
	params.Set("out_trade_no", topUp.TradeNo)
	params.Set("notify_url", baseUrl+"/api/pay/epay/notify")
	params.Set("return_url", baseUrl+"/panel/topup")
	params.Set("name", fmt.Sprintf("%s 额度充值", config.SystemName))
	params.Set("money", fmt.Sprintf("%.2f", float64(moneyCents)/100))
	params.Set("sitename", config.SystemName)
	params.Set("sign", epay.Sign(params, config.PayEpaySecret))
	params.Set("sign_type", "MD5")

	flatParams := make(map[string]string, len(params))
	for k := range params {
		flatParams[k] = params.Get(k)
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data": gin.H{
			"trade_no": topUp.TradeNo,
			"url":      epay.SubmitURL(config.PayEpayAddress),
			"method":   "POST",
			"params":   flatParams,
		},
	})
}

// EpayNotify 接收易支付的服务器异步通知（GET 或 表单 POST）。
// 校验通过后给订单加额度；重复通知只会到账一次，需响应纯文本 success。
func EpayNotify(c *gin.Context) {
	ctx := c.Request.Context()
	fail := func(reason string) {
		logger.Warnf(ctx, "epay notify rejected: %s", reason)
		c.String(http.StatusOK, "fail")
	}
	if !epayEnabled() {
		fail("epay not enabled")
		return
	}
	if err := c.Request.ParseForm(); err != nil {
		fail("invalid form")
		return
	}
	params := c.Request.Form
	if !epay.Verify(params, config.PayEpaySecret) {
		fail("invalid sign")
		return
	}
	if params.Get("trade_status") != "TRADE_SUCCESS" {
		fail("trade status: " + params.Get("trade_status"))
		return
	}
	if params.Get("pid") != config.PayEpayPid {
		fail("pid mismatch")
		return
	}
	tradeNo := params.Get("out_trade_no")
	topUp, err := model.GetTopUpByTradeNo(tradeNo)
	if err != nil {
		fail("order not found: " + tradeNo)
		return
	}
	paid, err := strconv.ParseFloat(params.Get("money"), 64)
	if err != nil || moneyToCents(paid) != topUp.Money {
		fail(fmt.Sprintf("money mismatch: order %d, notified %q", topUp.Money, params.Get("money")))
		return
	}

	topUp, completed, err := model.CompleteTopUp(tradeNo)
	if err != nil {
		// 保持订单 pending，等待平台重试通知
		logger.Errorf(ctx, "complete topup order %s failed: %v", tradeNo, err)
		fail("complete order failed")
		return
	}
	if completed {
		methodName, ok := epayMethodNames[topUp.PayMethod]
		if !ok {
			methodName = topUp.PayMethod
		}
		model.RecordTopupLog(ctx, topUp.UserId, fmt.Sprintf("在线充值成功（%s），到账 %s，实付 ¥%.2f，订单号 %s",
			methodName, common.LogQuota(topUp.Amount), float64(topUp.Money)/100, topUp.TradeNo), int(topUp.Amount))
		logger.Infof(ctx, "topup order %s completed, user #%d credited %d quota", tradeNo, topUp.UserId, topUp.Amount)
	}
	c.String(http.StatusOK, "success")
}

// GetUserTopUpOrder 查询当前用户自己的充值订单状态（支付回跳后用于确认结果）
func GetUserTopUpOrder(c *gin.Context) {
	topUp, err := model.GetTopUpByTradeNo(c.Query("trade_no"))
	if err != nil || topUp.UserId != c.GetInt(ctxkey.Id) {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": "订单不存在",
		})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    topUp,
	})
}
