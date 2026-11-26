import React, { useEffect, useState } from 'react';
import { Alert, Button, Card, Input, Popconfirm, Row, Col, Space, Tag, Typography, message } from 'antd';
import { ApiOutlined, CopyOutlined, KeyOutlined, ReloadOutlined } from '@ant-design/icons';
import { getLocale } from './i18n.js';
import { sessionFetch } from './sessionFetch.js';
import './channel-api-docs.css';

const { Title, Text, Paragraph } = Typography;

export default function ChannelApiKeyPage({ user, onOpenDocs }) {
  const [locale, setLocale] = useState(getLocale());
  const [secret, setSecret] = useState('');
  const [loading, setLoading] = useState(!user?.readOnlyPreview);
  const [rotating, setRotating] = useState(false);
  const [error, setError] = useState('');
  const en = locale === 'en';
  useEffect(() => {
    const changed = () => setLocale(getLocale());
    window.addEventListener('adx:locale', changed);
    return () => window.removeEventListener('adx:locale', changed);
  }, []);
  const load = async () => {
    if (user?.readOnlyPreview) return;
    setLoading(true);
    setError('');
    try {
      const response = await sessionFetch('/api/channel/api-secret', { credentials: 'include' });
      const body = await response.json();
      if (!response.ok) throw new Error(body.error || 'api_key_unavailable');
      setSecret(body.secret || '');
    } catch (cause) { setError(cause.message); }
    finally { setLoading(false); }
  };
  useEffect(() => { void load(); }, [user?.id, user?.readOnlyPreview]);
  const rotate = async () => {
    setRotating(true);
    setError('');
    try {
      const response = await sessionFetch('/api/channel/api-secret/rotate', { method: 'POST', credentials: 'include' });
      const body = await response.json();
      if (!response.ok) throw new Error(body.error || 'api_key_rotation_failed');
      setSecret(body.secret || '');
      message.success(en ? 'A new key is active' : '新密钥已生效');
    } catch (cause) { setError(cause.message); }
    finally { setRotating(false); }
  };
  const copy = async value => {
    try { await navigator.clipboard.writeText(value); message.success(en ? 'Copied' : '已复制'); }
    catch { message.error(en ? 'Copy failed' : '复制失败'); }
  };
  return <div className="api-docs api-key-page page-stack">
    <div className="api-docs-heading"><div><Title level={2}>{en ? 'My API Key' : '我的 API Key'}</Title><Text type="secondary">{en ? 'Use this read-only key to request your own channel’s assigned-domain reports.' : '用这个只读密钥查询本渠道已分配域名的报表数据。'}</Text></div><Tag color="blue">READ ONLY</Tag></div>
    <Row gutter={[16,16]}>
      <Col xs={24} xl={16}><Card title={<Space><KeyOutlined/>{en ? 'Channel key' : '渠道密钥'}</Space>}>
        {user?.readOnlyPreview ? <Alert type="info" showIcon message={en ? 'Keys are hidden in read-only preview.' : '只读预览不会显示渠道密钥。'}/> : <>
          {error && <Alert type="error" showIcon message={error} style={{marginBottom:16}}/>}
          <Paragraph type="secondary">{en ? 'The key belongs to your channel. Store it in your server configuration and send it only in the Authorization header.' : '密钥只关联本渠道。请保存到你的服务端配置，通过 Authorization 请求头发送。'}</Paragraph>
          <Space.Compact block><Input.Password readOnly value={secret} loading={loading} placeholder={en ? 'Loading key…' : '正在读取密钥…'}/><Button icon={<CopyOutlined/>} disabled={!secret} onClick={() => copy(secret)}>{en ? 'Copy' : '复制'}</Button></Space.Compact>
          <Space wrap style={{marginTop:18}}>
            <Popconfirm title={en ? 'Change API Key?' : '确认更换 API 密钥？'} description={en ? 'A new key will be generated and shared by users of this channel. The old key expires immediately. Update your integrations with the new key.' : '系统会生成本渠道的新密钥，旧密钥立即失效。请把接入程序中的密钥换成新的。'} onConfirm={rotate} okText={en ? 'Change key' : '确认更换'} cancelText={en ? 'Cancel' : '取消'} disabled={loading || rotating}>
              <Button type="primary" icon={<ReloadOutlined/>} disabled={loading} loading={rotating}>{en ? 'Change API Key' : '更换 API 密钥'}</Button>
            </Popconfirm>
            <Button icon={<ApiOutlined/>} onClick={onOpenDocs}>{en ? 'Open API docs' : '查看接口文档'}</Button>
          </Space>
        </>}
      </Card></Col>
      <Col xs={24} xl={8}><Card title={en ? 'Access' : '访问范围'}><div className="api-docs-field-list api-key-facts"><div><code>GET</code><span>{en ? 'Read-only reporting' : '只读报表查询'}</span></div><div><code>300/min</code><span>{en ? 'Per-channel limit' : '每个渠道的频率上限'}</span></div><div><code>15 min</code><span>{en ? 'Approximate sync cadence' : '约每 15 分钟同步'}</span></div></div><Text type="secondary">{en ? 'Results follow the domain assignments managed by operations.' : '可见数据以运营后台分配的域名为准。'}</Text></Card></Col>
    </Row>
    <Card title={en ? 'First request' : '首次调用'}>
      <pre className="api-docs-code">{'curl -H "Authorization: Bearer YOUR_CHANNEL_API_KEY" "https://adxpub.geekforest.ai/api/public/channel/reports?start_date=2026-11-24&end_date=2026-11-24&dimensions=date,url&source=rest&page=1&page_size=100"'}</pre>
      <Text type="secondary">{en ? 'Replace the placeholder with the key above. See Channel API for endpoint details and more examples.' : '把示例中的占位符替换为上方密钥。各接口的参数和示例见「渠道 API」。'}</Text>
    </Card>
  </div>;
}
