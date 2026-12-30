# 在线充值（易支付）

AI Hub 内置在线充值功能，兼容[彩虹易支付](https://www.rainbowsoft.org/)协议的聚合支付平台（支付宝 / 微信 / QQ 钱包）。采用「先下单、后回调」模式，商户密钥只在服务端保存与签名，不会下发到前端。

```
用户 → 前端「充值」页 → POST /api/pay/epay（服务端校验+建单+签名）
     → 浏览器表单跳转支付网关 → 用户支付
     → 支付平台异步通知 GET/POST /api/pay/epay/notify（验签+幂等入账+写充值日志）
     → 浏览器回跳 /panel/topup?out_trade_no=...（前端轮询订单状态确认）
```

## 配置

后台「设置 → 支付设置」Tab：

| 配置项 | 说明 | 默认 |
|---|---|---|
| `PayEpayEnabled` | 是否启用在线支付；启用前要求网关地址、商户 ID、商户密钥已填写 | false |
| `PayEpayAddress` | 支付网关地址，如 `https://pay.example.com`（系统拼 `{地址}/submit.php` 下单） | 空 |
| `PayEpayPid` | 商户 ID（PID） | 空 |
| `PayEpaySecret` | 商户密钥；敏感字段，`/api/option/` 不会返回，保存后不回显 | 空 |
| `PayEpayMethods` | 开放的支付方式，逗号分隔：`alipay,wxpay,qqpay` | `alipay,wxpay` |
| `PayPrice` | 充值价格：每 $1 额度的售价（元） | 7 |
| `MinTopUp` | 单次最低充值（元） | 1 |
| `MaxTopUp` | 单次最高充值（元） | 1000 |

另外**必须**在「设置 → 系统设置 → 服务器地址」填写公网可访问的 HTTPS 地址（如 `https://hub.example.com`），支付平台会回调 `{服务器地址}/api/pay/epay/notify`；不填时按请求 Host 推断，反代场景可能不正确。

### 额度换算

```
到账额度 = 实付金额 / PayPrice × QuotaPerUnit
```

`QuotaPerUnit` 默认 500000（$1）。例：`PayPrice=7` 时支付 10 元 → `10 / 7 × 500000 = 714285` 额度（约 $1.43）。

## 接口

### POST /api/pay/epay（需登录）

请求体：

```json
{ "money": 10, "pay_method": "alipay" }
```

校验：在线支付已启用、金额在 `[MinTopUp, MaxTopUp]`、`pay_method` 在允许列表、`PayPrice > 0`、换算额度 > 0。

成功响应（`params` 已由服务端完成 MD5 签名，前端组装隐藏表单 POST 到 `url`）：

```json
{
  "success": true,
  "data": {
    "trade_no": "3af431aa698d4d88aab8ef3dcfec6683",
    "url": "https://pay.example.com/submit.php",
    "method": "POST",
    "params": {
      "pid": "1000", "type": "alipay", "out_trade_no": "...",
      "notify_url": "https://hub.example.com/api/pay/epay/notify",
      "return_url": "https://hub.example.com/panel/topup",
      "name": "AI Hub 额度充值", "money": "10.00",
      "sitename": "AI Hub", "sign": "...", "sign_type": "MD5"
    }
  }
}
```

### GET / POST /api/pay/epay/notify（公开，支付平台调用）

表单或查询参数（易支付标准字段：`pid, trade_no, out_trade_no, type, name, money, trade_status, sign, sign_type`）。

校验顺序：已启用 → 签名正确 → `trade_status=TRADE_SUCCESS` → `pid` 一致 → 订单存在 → 通知金额与订单金额一致（分）。

- 通过：订单置为 `success` 并给用户加额度，响应纯文本 `success`
- 重复通知：幂等，仍返回 `success` 但不会重复加额度
- 失败：响应纯文本 `fail`（平台会重试），订单保持 `pending`

### GET /api/user/topup/order?trade_no=xxx（需登录，仅本人订单）

返回订单 `{id, user_id, amount, money, trade_no, pay_method, create_time, complete_time, status}`。

### GET /api/status

公开字段包含：`pay_enabled`、`pay_methods`、`pay_price`、`min_topup`、`max_topup`（不含商户密钥），前端充值页据此显示。

## 签名规则

1. 取所有非空参数，排除 `sign`、`sign_type`
2. 按参数名 ASCII 字典序升序排序
3. 拼接为 `k1=v1&k2=v2...`，末尾直接拼接商户密钥
4. 对整串计算 MD5，取小写十六进制

校验回调时签名大小写不敏感，采用常量时间比较。实现见 `common/payment/epay/epay.go`。

## 数据表 `topups`

| 字段 | 说明 |
|---|---|
| `trade_no` | 订单号（UUID，唯一索引） |
| `user_id` / `amount` / `money` | 用户、到账额度、实付金额（分） |
| `pay_method` | 支付方式 |
| `create_time` / `complete_time` | 创建/完成时间戳 |
| `status` | `pending` / `success` |

入账使用事务 + 条件更新（`WHERE status='pending'` 才改为 `success` 并加额度），保证并发/重复回调只到账一次。充值成功会写入充值日志（日志页「充值」类型），并记录支付方式、实付金额与订单号。

## 测试

```bash
# 签名与订单幂等单测
go test ./common/payment/epay ./model -run 'Test(Sign|Verify|SubmitURL|CompleteTopUp)'

# 支付接口（下单/签名/回调/幂等/越权查询）集成测试
go test ./controller -run 'Test(RequestEpay|EpayNotify|GetUserTopUpOrder)'
```

## 接入真实支付平台

1. 选择支持彩虹易支付协议的支付服务商并开通商户（合规与资质要求以服务商为准）
2. 在服务商后台取得：网关地址、商户 ID（PID）、商户密钥
3. 在 AI Hub 后台「支付设置」填入并勾选「启用在线支付」，保存
4. 先小额下单验证：支付成功 → 日志出现充值记录 → 订单状态 `success` → 额度到账
5. 生产环境确保站点启用 HTTPS，且回调地址公网可达（必要时在防火墙/反代放行 `/api/pay/epay/notify`）

> 注意：`trade_status` 只接受 `TRADE_SUCCESS`；通知金额必须与下单金额一致；商户密钥请使用强随机值并妥善保管。
