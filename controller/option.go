package controller

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/songquanpeng/one-api/common/config"
	"github.com/songquanpeng/one-api/common/helper"
	"github.com/songquanpeng/one-api/common/i18n"
	"github.com/songquanpeng/one-api/model"

	"github.com/gin-gonic/gin"
)

func GetOptions(c *gin.Context) {
	var options []*model.Option
	config.OptionMapRWMutex.Lock()
	for k, v := range config.OptionMap {
		if strings.HasSuffix(k, "Token") || strings.HasSuffix(k, "Secret") || strings.HasSuffix(k, "PrivateKey") {
			continue
		}
		options = append(options, &model.Option{
			Key:   k,
			Value: helper.Interface2String(v),
		})
	}
	config.OptionMapRWMutex.Unlock()
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    options,
	})
	return
}

func UpdateOption(c *gin.Context) {
	var option model.Option
	err := json.NewDecoder(c.Request.Body).Decode(&option)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": i18n.Translate(c, "invalid_parameter"),
		})
		return
	}
	switch option.Key {
	case "Theme":
		if !config.ValidThemes[option.Value] {
			c.JSON(http.StatusOK, gin.H{
				"success": false,
				"message": "无效的主题",
			})
			return
		}
	case "GitHubOAuthEnabled":
		if option.Value == "true" && config.GitHubClientId == "" {
			c.JSON(http.StatusOK, gin.H{
				"success": false,
				"message": "无法启用 GitHub OAuth，请先填入 GitHub Client Id 以及 GitHub Client Secret！",
			})
			return
		}
	case "EmailDomainRestrictionEnabled":
		if option.Value == "true" && len(config.EmailDomainWhitelist) == 0 {
			c.JSON(http.StatusOK, gin.H{
				"success": false,
				"message": "无法启用邮箱域名限制，请先填入限制的邮箱域名！",
			})
			return
		}
	case "WeChatAuthEnabled":
		if option.Value == "true" && config.WeChatServerAddress == "" {
			c.JSON(http.StatusOK, gin.H{
				"success": false,
				"message": "无法启用微信登录，请先填入微信登录相关配置信息！",
			})
			return
		}
	case "TurnstileCheckEnabled":
		if option.Value == "true" && config.TurnstileSiteKey == "" {
			c.JSON(http.StatusOK, gin.H{
				"success": false,
				"message": "无法启用 Turnstile 校验，请先填入 Turnstile 校验相关配置信息！",
			})
			return
		}
	case "PayEpayEnabled":
		if option.Value == "true" && (config.PayEpayAddress == "" || config.PayEpayPid == "" || config.PayEpaySecret == "") {
			c.JSON(http.StatusOK, gin.H{
				"success": false,
				"message": "无法启用在线支付，请先填写易支付网关地址、商户 ID 和商户密钥！",
			})
			return
		}
	case "PayAlipayEnabled":
		if option.Value == "true" {
			if config.PayAlipayAppId == "" || config.PayAlipayPrivateKey == "" || config.PayAlipayPublicKey == "" {
				c.JSON(http.StatusOK, gin.H{
					"success": false,
					"message": "无法启用支付宝直连，请先填写 AppID、应用私钥和支付宝公钥！",
				})
				return
			}
			if _, err := newAlipayClient(); err != nil {
				c.JSON(http.StatusOK, gin.H{
					"success": false,
					"message": "支付宝应用私钥格式无效，请检查后重试！",
				})
				return
			}
		}
	case "PayPrice":
		price, err := strconv.ParseFloat(option.Value, 64)
		if err != nil || price <= 0 {
			c.JSON(http.StatusOK, gin.H{
				"success": false,
				"message": "充值价格必须为正数",
			})
			return
		}
	case "MinTopUp", "MaxTopUp":
		if amount, err := strconv.ParseFloat(option.Value, 64); err != nil || amount < 0 {
			c.JSON(http.StatusOK, gin.H{
				"success": false,
				"message": "充值金额限制必须为非负数",
			})
			return
		}
	}
	err = model.UpdateOption(option.Key, option.Value)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": err.Error(),
		})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
	})
	return
}
