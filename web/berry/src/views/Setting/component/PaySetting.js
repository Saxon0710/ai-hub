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
    PayAlipayEnabled: 'false',
    PayAlipayAppId: '',
    PayAlipayPrivateKey: '',
    PayAlipayPublicKey: '',
    PayAlipayIsProduction: 'true',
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
      // PayEpaySecret、PayAlipayPrivateKey 属于敏感信息，服务端不返回，保持为空
      setInputs((inputs) => ({ ...inputs, ...newInputs, PayEpaySecret: '', PayAlipayPrivateKey: '' }));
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

  const submitAlipay = async () => {
    if (originInputs['PayAlipayAppId'] !== inputs.PayAlipayAppId) {
      await updateOption('PayAlipayAppId', inputs.PayAlipayAppId || '');
    }
    if (inputs.PayAlipayPrivateKey !== '') {
      await updateOption('PayAlipayPrivateKey', inputs.PayAlipayPrivateKey);
    }
    if (originInputs['PayAlipayPublicKey'] !== inputs.PayAlipayPublicKey) {
      await updateOption('PayAlipayPublicKey', inputs.PayAlipayPublicKey || '');
    }
    if (originInputs['PayAlipayIsProduction'] !== inputs.PayAlipayIsProduction) {
      await updateOption('PayAlipayIsProduction', inputs.PayAlipayIsProduction);
    }
    // 最后再切换开关：服务端启用时会校验 AppID/私钥/公钥与私钥格式
    if (originInputs['PayAlipayEnabled'] !== inputs.PayAlipayEnabled) {
      await updateOption('PayAlipayEnabled', inputs.PayAlipayEnabled);
    }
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
        支付平台会把支付结果异步通知到 {'{服务器地址}'}/api/pay/epay/notify（易支付）或 {'{服务器地址}'}/api/pay/alipay/notify（支付宝直连），请先在「系统设置」中正确填写服务器地址（需公网可访问的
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
      <SubCard title="支付宝直连（gopay）" subTitle="直连支付宝官方电脑网站支付；应用私钥保存后不会再次显示">
        <Grid container spacing={2}>
          <Grid xs={12} md={6}>
            <FormControl fullWidth>
              <InputLabel htmlFor="PayAlipayAppId">应用 APPID</InputLabel>
              <OutlinedInput
                id="PayAlipayAppId"
                name="PayAlipayAppId"
                value={inputs.PayAlipayAppId || ''}
                onChange={handleInputChange}
                label="应用 APPID"
                placeholder="例如：2021000000000001"
                disabled={loading}
              />
            </FormControl>
          </Grid>
          <Grid xs={12} md={6}>
            <FormControl fullWidth>
              <InputLabel htmlFor="PayAlipayPrivateKey">应用私钥</InputLabel>
              <OutlinedInput
                id="PayAlipayPrivateKey"
                name="PayAlipayPrivateKey"
                type="password"
                value={inputs.PayAlipayPrivateKey || ''}
                onChange={handleInputChange}
                label="应用私钥"
                placeholder="敏感信息不会发送到前端显示，留空则不修改"
                disabled={loading}
              />
            </FormControl>
          </Grid>
          <Grid xs={12}>
            <TextField
              fullWidth
              multiline
              minRows={2}
              label="支付宝公钥"
              name="PayAlipayPublicKey"
              value={inputs.PayAlipayPublicKey || ''}
              onChange={handleInputChange}
              placeholder="从支付宝开放平台复制的「支付宝公钥」（用于异步通知验签）"
              disabled={loading}
            />
          </Grid>
          <Grid xs={12} md={6}>
            <FormControlLabel
              label="使用正式环境（关闭则使用沙箱环境）"
              control={
                <Checkbox
                  checked={inputs.PayAlipayIsProduction === 'true'}
                  onChange={handleInputChange}
                  name="PayAlipayIsProduction"
                />
              }
            />
          </Grid>
          <Grid xs={12} md={6}>
            <FormControlLabel
              label="启用支付宝直连"
              control={
                <Checkbox checked={inputs.PayAlipayEnabled === 'true'} onChange={handleInputChange} name="PayAlipayEnabled" />
              }
            />
          </Grid>
          <Grid xs={12}>
            <Button variant="contained" onClick={submitAlipay} disabled={loading}>
              保存支付宝直连配置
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
