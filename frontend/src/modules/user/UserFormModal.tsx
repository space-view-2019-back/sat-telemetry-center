import React, { useRef, useState } from 'react';
import { Form, Input, Modal, Select } from 'antd';
import type { CreateUserBody, UpdateUserBody } from '@/platform/services/user';

interface Props {
  open: boolean;
  mode: 'create' | 'edit';
  initial?: Partial<API.UserListItem>;
  onCancel: () => void;
  onSubmit: (values: CreateUserBody | UpdateUserBody) => Promise<void>;
}

const UserFormModal: React.FC<Props> = ({ open, mode, initial, onCancel, onSubmit }) => {
  const [form] = Form.useForm();
  const [submitting, setSubmitting] = useState(false);
  const submittingRef = useRef(false);

  React.useEffect(() => {
    if (open) {
      form.setFieldsValue({
        username: initial?.username ?? '',
        email: initial?.email ?? '',
        phone: initial?.phone ?? '',
        real_name: initial?.real_name ?? '',
        role: initial?.role ?? 'user',
        password: '',
      });
    }
  }, [open, initial, form]);

  const handleOk = async () => {
    if (submittingRef.current) return;
    submittingRef.current = true;
    try {
      const values = await form.validateFields();
      setSubmitting(true);
      if (mode === 'create') {
        await onSubmit({
          username: values.username,
          password: values.password,
          phone: values.phone,
          email: values.email || undefined,
          real_name: values.real_name || undefined,
          role: values.role,
        });
      } else {
        await onSubmit({
          email: values.email || null,
          phone: values.phone,
          real_name: values.real_name || null,
        });
      }
    } finally {
      setSubmitting(false);
      submittingRef.current = false;
    }
  };

  return (
    <Modal
      open={open}
      title={mode === 'create' ? '新建用户' : '编辑用户'}
      onCancel={onCancel}
      onOk={handleOk}
      confirmLoading={submitting}
      okText="确定"
      cancelText="取消"
      destroyOnClose
    >
      <Form form={form} layout="vertical" preserve={false}>
        {mode === 'create' && (
          <>
            <Form.Item
              label="用户名"
              name="username"
              rules={[
                { required: true, message: '请输入用户名' },
                { min: 3, max: 50, message: '长度 3-50' },
                {
                  pattern: /^[A-Za-z0-9_.\-]+$/,
                  message: '仅含字母数字 _ . -',
                },
              ]}
            >
              <Input placeholder="3-50 位字母数字 _ . -" />
            </Form.Item>
            <Form.Item
              label="密码"
              name="password"
              rules={[{ required: true, message: '请输入密码' }, { min: 6, max: 50, message: '长度 6-50' }]}
            >
              <Input.Password placeholder="6-50 位" />
            </Form.Item>
          </>
        )}
        <Form.Item
          label="手机号"
          name="phone"
          rules={[
            { required: true, message: '请输入手机号' },
            { pattern: /^1\d{10}$/, message: '手机号格式不正确（11 位，1 开头）' },
          ]}
        >
          <Input disabled={mode === 'edit'} placeholder="11 位手机号" maxLength={11} />
        </Form.Item>
        <Form.Item label="邮箱" name="email" rules={[{ type: 'email', message: '邮箱格式不正确' }]}>
          <Input placeholder="可选" />
        </Form.Item>
        <Form.Item label="姓名" name="real_name">
          <Input placeholder="可选" maxLength={50} />
        </Form.Item>
        {mode === 'create' && (
          <Form.Item label="角色" name="role" initialValue="user">
            <Select
              options={[
                { value: 'user', label: '普通用户' },
                { value: 'admin', label: '管理员' },
              ]}
            />
          </Form.Item>
        )}
      </Form>
    </Modal>
  );
};

export default UserFormModal;