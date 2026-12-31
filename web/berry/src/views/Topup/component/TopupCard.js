import {
  Typography,
  Stack,
  OutlinedInput,
  InputAdornment,
  Button,
  InputLabel,
  FormControl,
  TextField,
  ToggleButtonGroup,
  ToggleButton
} from '@mui/material';
import { IconWallet } from '@tabler/icons-react';
import { useTheme } from '@mui/material/styles';
import { useSelector } from 'react-redux';
import { useNavigate, useSearchParams } from 'react-router-dom';
import SubCard from 'ui-component/cards/SubCard';
import UserCard from 'ui-component/cards/UserCard';

import { API } from 'utils/api';
import React, { useEffect, useMemo, useState } from 'react';
import { showError, showInfo, showSuccess, renderQuota } from 'utils/common';

const PAY_METHOD_NAMES = { alipay: '支付宝', wxpay: '微信支付', qqpay: 'QQ 钱包', alipay_direct: '支付宝直连' };
const QUICK_AMOUNTS = [10, 50, 100, 500];
// 支付回跳时异步通知可能略晚于页面跳转，轮询几次确认结果
const ORDER_POLL_TIMES = 5;
const ORDER_POLL_INTERVAL_MS = 1000;

const TopupCard = () => {
  const theme = useTheme();
  const siteInfo = useSelector((state) => state.siteInfo);
  const navigate = useNavigate();
  const [searchParams] = useSearchParams();
  const [redemptionCode, setRedemptionCode] = useState('');
  const [topUpLink, setTopUpLink] = useState('');
  const [userQuota, setUserQuota] = useState(0);
  const [isSubmitting, setIsSubmitting] = useState(false);
  const [amount, setAmount] = useState('');
  const [payMethod, setPayMethod] = useState('');
  const [isPaying, setIsPaying] = useState(false);

  const epayEnabled = !!siteInfo?.pay_enabled;
  const alipayDirectEnabled = !!siteInfo?.pay_alipay_enabled;
  const payEnabled = epayEnabled || alipayDirectEnabled;
  const payMethods = useMemo(() => {
    const methods = epayEnabled ? [...(siteInfo?.pay_methods || [])] : [];
    if (alipayDirectEnabled) {
      methods.push('alipay_direct');
    }
    return methods;
  }, [siteInfo, epayEnabled, alipayDirectEnabled]);
  const payPrice = parseFloat(siteInfo?.pay_price) || 0;
  const minTopup = parseFloat(siteInfo?.min_topup) || 0;
  const maxTopup = parseFloat(siteInfo?.max_topup) || 0;
  const quotaPerUnit = parseFloat(siteInfo?.quota_per_unit) || 500000;

  const amountNumber = parseFloat(amount) || 0;
  const creditedQuota = payPrice > 0 ? (amountNumber / payPrice) * quotaPerUnit : 0;

  useEffect(() => {
    if (payMethods.length > 0 && !payMethods.includes(payMethod)) {
      setPayMethod(payMethods[0]);
    }
  }, [payMethods, payMethod]);

  const topUp = async () => {
    if (redemptionCode === '') {
      showInfo('请输入充值码！');
      return;
    }
    setIsSubmitting(true);
    try {
      const res = await API.post('/api/user/topup', {
        key: redemptionCode
      });
      const { success, message, data } = res.data;
      if (success) {
        showSuccess('充值成功！');
        setUserQuota((quota) => {
          return quota + data;
        });
        setRedemptionCode('');
      } else {
        showError(message);
      }
    } catch (err) {
      showError('请求失败');
    } finally {
      setIsSubmitting(false);
    }
  };

  const openTopUpLink = () => {
    if (!topUpLink) {
      showError('超级管理员未设置充值链接！');
      return;
    }
    window.open(topUpLink, '_blank');
  };

  const pay = async () => {
    if (!(amountNumber > 0)) {
      showInfo('请输入充值金额！');
      return;
    }
    if (amountNumber < minTopup || amountNumber > maxTopup) {
      showError(`充值金额需在 ${minTopup} 元到 ${maxTopup} 元之间`);
      return;
    }
    if (!payMethod) {
      showInfo('请选择支付方式！');
      return;
    }
    setIsPaying(true);
    try {
      if (payMethod === 'alipay_direct') {
        // 支付宝直连（电脑网站支付）：服务端返回已签名的跳转地址，直接跳转支付宝收银台
        const res = await API.post('/api/pay/alipay', {
          money: amountNumber
        });
        const { success, message, data } = res.data;
        if (!success) {
          showError(message);
          return;
        }
        window.location.href = data.url;
        return;
      }
      const res = await API.post('/api/pay/epay', {
        money: amountNumber,
        pay_method: payMethod
      });
      const { success, message, data } = res.data;
      if (!success) {
        showError(message);
        return;
      }
      // 参数已由服务端签名（商户密钥不经过前端），组装表单提交到支付网关
      const form = document.createElement('form');
      form.method = data.method || 'POST';
      form.action = data.url;
      Object.entries(data.params).forEach(([key, value]) => {
        const input = document.createElement('input');
        input.type = 'hidden';
        input.name = key;
        input.value = value;
        form.appendChild(input);
      });
      document.body.appendChild(form);
      form.submit();
    } catch (err) {
      showError('请求失败');
    } finally {
      setIsPaying(false);
    }
  };

  const confirmReturnedOrder = async (tradeNo) => {
    for (let i = 0; i < ORDER_POLL_TIMES; i++) {
      try {
        const res = await API.get('/api/user/topup/order', { params: { trade_no: tradeNo } });
        const { success, data } = res.data;
        if (success && data?.status === 'success') {
          showSuccess('支付成功，额度已到账');
          getUserQuota().then();
          return;
        }
      } catch (err) {
        // 忽略，继续重试
      }
      await new Promise((resolve) => setTimeout(resolve, ORDER_POLL_INTERVAL_MS));
    }
    showInfo('支付结果确认中，若已扣款请稍后刷新页面查看额度');
  };

  const getUserQuota = async () => {
    let res = await API.get(`/api/user/self`);
    const { success, message, data } = res.data;
    if (success) {
      setUserQuota(data.quota);
    } else {
      showError(message);
    }
  };

  useEffect(() => {
    if (siteInfo?.top_up_link) {
      setTopUpLink(siteInfo.top_up_link);
    }
    getUserQuota().then();
    const tradeNo = searchParams.get('out_trade_no');
    if (tradeNo) {
      // 清掉回跳参数，避免刷新时重复提示
      navigate('/panel/topup', { replace: true });
      confirmReturnedOrder(tradeNo);
    }
  }, []);

  return (
    <UserCard>
      <Stack direction="row" alignItems="center" justifyContent="center" spacing={2} paddingTop={'20px'}>
        <IconWallet color={theme.palette.primary.main} />
        <Typography variant="h4">当前额度:</Typography>
        <Typography variant="h4">{renderQuota(userQuota)}</Typography>
      </Stack>

      {payEnabled && (
        <SubCard
          sx={{
            marginTop: '40px'
          }}
          title="在线充值"
          subTitle={payPrice > 0 ? `充值价格：${payPrice} 元 = $1 额度，单次 ${minTopup} - ${maxTopup} 元` : undefined}
        >
          <Stack spacing={3}>
            <ToggleButtonGroup
              value={QUICK_AMOUNTS.includes(amountNumber) ? amountNumber : null}
              exclusive
              onChange={(e, value) => {
                if (value) {
                  setAmount(String(value));
                }
              }}
            >
              {QUICK_AMOUNTS.filter((item) => item >= minTopup && item <= maxTopup).map((item) => (
                <ToggleButton key={item} value={item}>
                  ¥{item}
                </ToggleButton>
              ))}
            </ToggleButtonGroup>
            <TextField
              fullWidth
              label="充值金额（元）"
              type="number"
              value={amount}
              onChange={(e) => setAmount(e.target.value)}
              InputProps={{ inputProps: { min: minTopup, max: maxTopup, step: '0.01' } }}
              helperText={creditedQuota > 0 ? `预计到账 ${renderQuota(creditedQuota)} 额度` : ' '}
            />
            <ToggleButtonGroup
              value={payMethod}
              exclusive
              onChange={(e, value) => {
                if (value) {
                  setPayMethod(value);
                }
              }}
            >
              {payMethods.map((method) => (
                <ToggleButton key={method} value={method}>
                  {PAY_METHOD_NAMES[method] || method}
                </ToggleButton>
              ))}
            </ToggleButtonGroup>
            <Button variant="contained" size="large" onClick={pay} disabled={isPaying}>
              {isPaying ? '正在跳转...' : '去支付'}
            </Button>
          </Stack>
        </SubCard>
      )}

      <SubCard
        sx={{
          marginTop: '40px'
        }}
        title="兑换码充值"
      >
        <FormControl fullWidth variant="outlined">
          <InputLabel htmlFor="key">兑换码</InputLabel>
          <OutlinedInput
            id="key"
            label="兑换码"
            type="text"
            value={redemptionCode}
            onChange={(e) => {
              setRedemptionCode(e.target.value);
            }}
            name="key"
            placeholder="请输入兑换码"
            endAdornment={
              <InputAdornment position="end">
                <Button variant="contained" onClick={topUp} disabled={isSubmitting}>
                  {isSubmitting ? '兑换中...' : '兑换'}
                </Button>
              </InputAdornment>
            }
            aria-describedby="helper-text-channel-quota-label"
          />
        </FormControl>

        <Stack justifyContent="center" alignItems={'center'} spacing={3} paddingTop={'20px'}>
          <Typography variant={'h4'} color={theme.palette.grey[700]}>
            还没有兑换码？ 点击获取兑换码：
          </Typography>
          <Button variant="contained" onClick={openTopUpLink}>
            获取兑换码
          </Button>
        </Stack>
      </SubCard>
    </UserCard>
  );
};

export default TopupCard;
