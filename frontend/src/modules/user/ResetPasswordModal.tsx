import React, { useState } from 'react';
import { Form, Input, Modal } from 'antd';

interface Props {
  open: boolean;
  username?: string;
  onCancel: () => void;
  onSubmit: (newPassword: string) => Promise<void>;
}

const ResetPasswordModal: React.FC<Props> = ({ open, username, onCancel, onSubmit }) => {
  const [form] = Form.useForm();
  const [loading, setLoading] = useState(false);

  const handleOk = async () => {
    const values = await form.validateFields();
    setLoading(true);
    try {
      await onSubmit(values.new_password);
    } finally {
      setLoading(false);
    }
  };

  return (
    <Modal
      open={open}
      title={`重置密码${username ? `（${username}）` : ''}`}
      onCancel={onCancel}
      onOk={handleOk}
      confirmLoading={loading}
      okText="确定"
      cancelText="取消"
      destroyOnClose
    >
      <Form form={form} layout="vertical" preserve={false}>
        <Form.Item
          label="新密码"
          name="new_password"
          rules={[
            { required: true, message: '请输入新密码' },
            { min: 6, max: 50, message: '长度 6-50' },
          ]}
        >
          <Input.Password placeholder="6-50 位" autoComplete="new-password" />
        </Form.Item>
      </Form>
    </Modal>
  );
};

export default ResetPasswordModal;