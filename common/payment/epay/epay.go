// Package epay 实现彩虹易支付及其兼容平台的签名与回调校验。
package epay

import (
	"crypto/md5" // #nosec G401 -- MD5 为易支付协议强制规定，仅用于参数完整性校验
	"crypto/subtle"
	"encoding/hex"
	"net/url"
	"sort"
	"strings"
)

// SubmitURL 返回网关的下单地址：{网关地址}/submit.php
func SubmitURL(address string) string {
	return strings.TrimRight(address, "/") + "/submit.php"
}

// signContent 按协议生成待签名串：参数名按字典序升序拼接为 k=v&k=v，
// 排除 sign、sign_type 以及空值参数，末尾直接拼接商户密钥。
func signContent(params url.Values) string {
	keys := make([]string, 0, len(params))
	for k := range params {
		if k == "sign" || k == "sign_type" || params.Get(k) == "" {
			continue
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)
	pairs := make([]string, 0, len(keys))
	for _, k := range keys {
		pairs = append(pairs, k+"="+params.Get(k))
	}
	return strings.Join(pairs, "&")
}

// Sign 对参数生成 MD5 签名（小写十六进制）
func Sign(params url.Values, key string) string {
	sum := md5.Sum([]byte(signContent(params) + key))
	return hex.EncodeToString(sum[:])
}

// Verify 校验回调或同步跳转参数中的签名，常量时间比较，签名大小写不敏感
func Verify(params url.Values, key string) bool {
	sign := params.Get("sign")
	if sign == "" {
		return false
	}
	expected := Sign(params, key)
	return subtle.ConstantTimeCompare([]byte(strings.ToLower(sign)), []byte(expected)) == 1
}
