import { useState, useEffect } from 'react';
import SubCard from 'ui-component/cards/SubCard';
import {
  Stack,
  FormControl,
  InputLabel,
  OutlinedInput,
  Button,
  Alert,
  TextField,
  Checkbox,
  FormControlLabel
} from '@mui/material';
import Grid from '@mui/material/Unstable_Grid2';
import { showError, showSuccess, removeTrailingSlash } from 'utils/common';
import { API } from 'utils/api';

const PRICING_KEYS = ['PayPrice', 'MinTopUp', 'MaxTopUp'];

const PaySetting = () => {
  let [inputs, setInputs] = useState({
    PayEpayEnabled: 'false',
    PayEpayAddress: '',
    PayEpayPid: '',
    PayEpaySecret: '',
    PayEpayMethods: 'alipay,wxpay',
    PayPrice: '7',
    MinTopUp: '1',
    MaxTopUp: '1000'
  });
  let [originInputs, setOriginInputs] = useState({});
  let [loading, setLoading] = useState(false);

  const getOptions = async () => {
    const res = await API.get('/api/option/');
    const { success, message, data } = res.data;
    if (success) {
      let newInputs = {};
      data.forEach((item) => {
        if (item.key in inputs) {
          newInputs[item.key] = item.value;
        }
      });
      // PayEpaySecret 属于敏感信息，服务端不返回，保持为空
      setInputs((inputs) => ({ ...inputs, ...newInputs, PayEpaySecret: '' }));
      setOriginInputs(newInputs);
    } else {
      showError(message);
    }
  };

  useEffect(() => {
    getOptions().then();
  }, []);

  const updateOption = async (key, value) => {
    setLoading(true);
    const res = await API.put('/api/option/', {
      key,
      value
    });
    const { success, message } = res.data;
    if (success) {
      setInputs((inputs) => ({ ...inputs, [key]: value }));
      showSuccess('保存成功');
    } else {
      showError(message);
    }
    setLoading(false);
    return success;
  };

  const handleInputChange = async (event) => {
    let { name, value, type } = event.target;
    if (type === 'checkbox') {
      value = event.target.checked ? 'true' : 'false';
    }
    setInputs((inputs) => ({ ...inputs, [name]: value }));
  };

  const submitEpay = async () => {
    if (originInputs['PayEpayAddress'] !== inputs.PayEpayAddress) {
      await updateOption('PayEpayAddress', removeTrailingSlash(inputs.PayEpayAddress || ''));
    }
    if (originInputs['PayEpayPid'] !== inputs.PayEpayPid) {
      await updateOption('PayEpayPid', inputs.PayEpayPid || '');
    }
    if (inputs.PayEpaySecret !== '') {
      await updateOption('PayEpaySecret', inputs.PayEpaySecret);
    }
    if (originInputs['PayEpayMethods'] !== inputs.PayEpayMethods) {
      await updateOption('PayEpayMethods', inputs.PayEpayMethods || '');
    }
    // 最后再切换开关：服务端要求启用前网关地址、商户 ID、密钥已就绪
    if (originInputs['PayEpayEnabled'] !== inputs.PayEpayEnabled) {
      await updateOption('PayEpayEnabled', inputs.PayEpayEnabled);
    }
    // 重新拉取以刷新基线，并清空已保存的密钥输入
    await getOptions();
  };

  const submitPricing = async () => {
    for (const key of PRICING_KEYS) {
      if (originInputs[key] !== inputs[key]) {
        await updateOption(key, inputs[key]);
      }
    }
    await getOptions();
  };

  return (
    <Stack spacing={3}>
      <Alert severity="info">
        支付平台会把支付结果异步通知到 {'{服务器地址}'}/api/pay/epay/notify，请先在「系统设置」中正确填写服务器地址（需公网可访问的
        HTTPS 地址），否则支付成功后额度无法自动到账。
      </Alert>
      <SubCard title="易支付配置" subTitle="兼容彩虹易支付协议的支付平台；商户密钥保存后不会再次显示">
        <Grid container spacing={2}>
          <Grid xs={12} md={6}>
            <FormControl fullWidth>
              <InputLabel htmlFor="PayEpayAddress">支付网关地址</InputLabel>
              <OutlinedInput
                id="PayEpayAddress"
                name="PayEpayAddress"
                value={inputs.PayEpayAddress || ''}
                onChange={handleInputChange}
                label="支付网关地址"
                placeholder="例如：https://pay.example.com"
                disabled={loading}
              />
            </FormControl>
          </Grid>
          <Grid xs={12} md={6}>
            <FormControl fullWidth>
              <InputLabel htmlFor="PayEpayPid">商户 ID（PID）</InputLabel>
              <OutlinedInput
                id="PayEpayPid"
                name="PayEpayPid"
                value={inputs.PayEpayPid || ''}
                onChange={handleInputChange}
                label="商户 ID（PID）"
                disabled={loading}
              />
            </FormControl>
          </Grid>
          <Grid xs={12} md={6}>
            <FormControl fullWidth>
              <InputLabel htmlFor="PayEpaySecret">商户密钥</InputLabel>
              <OutlinedInput
                id="PayEpaySecret"
                name="PayEpaySecret"
                type="password"
                value={inputs.PayEpaySecret || ''}
                onChange={handleInputChange}
                label="商户密钥"
                placeholder="敏感信息不会发送到前端显示，留空则不修改"
                disabled={loading}
              />
            </FormControl>
          </Grid>
          <Grid xs={12} md={6}>
            <FormControl fullWidth>
              <InputLabel htmlFor="PayEpayMethods">开放的支付方式</InputLabel>
              <OutlinedInput
                id="PayEpayMethods"
                name="PayEpayMethods"
                value={inputs.PayEpayMethods || ''}
                onChange={handleInputChange}
                label="开放的支付方式"
                placeholder="逗号分隔，可选值：alipay / wxpay / qqpay"
                disabled={loading}
              />
            </FormControl>
          </Grid>
          <Grid xs={12}>
            <FormControlLabel
              label="启用在线支付"
              control={<Checkbox checked={inputs.PayEpayEnabled === 'true'} onChange={handleInputChange} name="PayEpayEnabled" />}
            />
          </Grid>
          <Grid xs={12}>
            <Button variant="contained" onClick={submitEpay} disabled={loading}>
              保存支付配置
            </Button>
          </Grid>
        </Grid>
      </SubCard>
      <SubCard title="充值规则">
        <Grid container spacing={2}>
          <Grid xs={12} md={4}>
            <TextField
              fullWidth
              label="充值价格（元 / $1 额度）"
              name="PayPrice"
              type="number"
              value={inputs.PayPrice || ''}
              onChange={handleInputChange}
              helperText="例如填 7 表示用户花 7 元获得 $1 额度"
              disabled={loading}
            />
          </Grid>
          <Grid xs={12} md={4}>
            <TextField
              fullWidth
              label="单次最低充值（元）"
              name="MinTopUp"
              type="number"
              value={inputs.MinTopUp || ''}
              onChange={handleInputChange}
              disabled={loading}
            />
          </Grid>
          <Grid xs={12} md={4}>
            <TextField
              fullWidth
              label="单次最高充值（元）"
              name="MaxTopUp"
              type="number"
              value={inputs.MaxTopUp || ''}
              onChange={handleInputChange}
              disabled={loading}
            />
          </Grid>
          <Grid xs={12}>
            <Button variant="contained" onClick={submitPricing} disabled={loading}>
              保存充值规则
            </Button>
          </Grid>
        </Grid>
      </SubCard>
    </Stack>
  );
};

export default PaySetting;
