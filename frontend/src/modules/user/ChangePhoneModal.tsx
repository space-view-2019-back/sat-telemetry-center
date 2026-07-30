import React, { useState } from 'react';
import { Form, Input, Modal } from 'antd';

interface Props {
  open: boolean;
  username?: string;
  oldPhone?: string;
  onCancel: () => void;
  onSubmit: (phone: string) => Promise<void>;
}

const ChangePhoneModal: React.FC<Props> = ({ open, username, oldPhone, onCancel, onSubmit }) => {
  const [form] = Form.useForm();
  const [loading, setLoading] = useState(false);

  const handleOk = async () => {
    const values = await form.validateFields();
    setLoading(true);
    try {
      await onSubmit(values.phone);
    } finally {
      setLoading(false);
    }
  };

  return (
    <Modal
      open={open}
      title={`修改手机号${username ? `（${username}）` : ''}`}
      onCancel={onCancel}
      onOk={handleOk}
      confirmLoading={loading}
      okText="确定"
      cancelText="取消"
      destroyOnClose
    >
      {oldPhone && (
        <div style={{ marginBottom: 12, color: '#999' }}>原手机号：{oldPhone}</div>
      )}
      <Form form={form} layout="vertical" preserve={false}>
        <Form.Item
          label="新手机号"
          name="phone"
          rules={[
            { required: true, message: '请输入手机号' },
            { pattern: /^1\d{10}$/, message: '手机号格式不正确（11 位，1 开头）' },
          ]}
        >
          <Input placeholder="11 位手机号" maxLength={11} />
        </Form.Item>
      </Form>
    </Modal>
  );
};

export default ChangePhoneModal;