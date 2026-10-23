/**
 * 后端 HTTP 接口目录（本地开发可视化页数据源）。
 *
 * 【AI 强制】后端新增 / 变更 / 删除 HTTP 路由时，同一任务必须同步更新本文件。
 * 约定来源：AGENTS.md、CLAUDE.md、.cursor/rules/dev-api-explorer.mdc
 *
 * 当前条目数：94
 *
 * 参数中文：优先字段 label / description；否则见 paramLabels.ts 兜底表。
 */
import type { ApiEndpoint } from './types';

export const API_CATALOG: ApiEndpoint[] = [
  {
    id: "health.check",
    category: "健康检查",
    method: "GET",
    path: "/health",
    summary: "服务健康检查",
    auth: "public",
  },
  {
    id: "auth.captcha",
    category: "认证",
    method: "GET",
    path: "/api/v1/auth/captcha",
    summary: "生成图形验证码",
    auth: "public",
  },
  {
    id: "auth.login",
    category: "认证",
    method: "POST",
    path: "/api/v1/auth/login",
    summary: "账号密码登录",
    auth: "public",
    body: {
      fields: [
        {
          name: "username",
          type: "string",
          required: true,
        },
        {
          name: "password",
          type: "string",
          required: true,
        },
        {
          name: "captcha_id",
          type: "string",
        },
        {
          name: "captcha_code",
          type: "string",
        },
      ],
    },
    contentType: "application/json",
  },
  {
    id: "auth.guest",
    category: "认证",
    method: "POST",
    path: "/api/v1/auth/guest",
    summary: "游客登录",
    auth: "public",
  },
  {
    id: "auth.dingtalk.url",
    category: "认证",
    method: "GET",
    path: "/api/v1/auth/dingtalk/url",
    summary: "获取钉钉 OAuth 授权地址",
    auth: "public",
  },
  {
    id: "auth.dingtalk.qrcode",
    category: "认证",
    method: "GET",
    path: "/api/v1/auth/dingtalk/qrcode",
    summary: "生成内嵌二维码场景",
    auth: "public",
    query: [
      {
        name: "redirect",
        type: "string",
        description: "自定义回调地址",
      },
    ],
  },
  {
    id: "auth.dingtalk.poll",
    category: "认证",
    method: "GET",
    path: "/api/v1/auth/dingtalk/poll",
    summary: "轮询钉钉扫码登录结果",
    auth: "public",
    query: [
      {
        name: "scene",
        type: "string",
        required: true,
        description: "二维码场景 ID",
      },
    ],
  },
  {
    id: "auth.dingtalk.callback",
    category: "认证",
    method: "POST",
    path: "/api/v1/auth/dingtalk/callback",
    summary: "钉钉 OAuth 回调换 token",
    auth: "public",
    body: {
      fields: [
        {
          name: "code",
          type: "string",
        },
        {
          name: "auth_code",
          type: "string",
        },
        {
          name: "state",
          type: "string",
        },
        {
          name: "scene",
          type: "string",
        },
      ],
    },
    contentType: "application/json",
  },
  {
    id: "auth.dingtalk.redirect",
    category: "认证",
    method: "GET",
    path: "/api/v1/auth/dingtalk/redirect",
    summary: "钉钉 OAuth 中转页",
    auth: "public",
    query: [
      {
        name: "authCode",
        type: "string",
      },
      {
        name: "code",
        type: "string",
      },
      {
        name: "state",
        type: "string",
      },
      {
        name: "scene",
        type: "string",
      },
    ],
  },
  {
    id: "auth.me",
    category: "认证",
    method: "GET",
    path: "/api/v1/auth/me",
    summary: "获取当前登录用户",
    auth: "jwt",
  },
  {
    id: "auth.changePassword",
    category: "认证",
    method: "POST",
    path: "/api/v1/auth/change-password",
    summary: "当前用户修改密码",
    auth: "jwt",
    body: {
      fields: [
        {
          name: "old_password",
          type: "string",
          required: true,
        },
        {
          name: "new_password",
          type: "string",
          required: true,
        },
      ],
    },
    contentType: "application/json",
  },
  {
    id: "auth.logout",
    category: "认证",
    method: "POST",
    path: "/api/v1/auth/logout",
    summary: "退出登录",
    auth: "jwt",
  },
  {
    id: "auth.loginLogs",
    category: "认证",
    method: "GET",
    path: "/api/v1/auth/login-logs",
    summary: "分页查询登录日志",
    auth: "admin",
    query: [
      {
        name: "username",
        type: "string",
      },
      {
        name: "login_type",
        type: "string",
        description: "password/dingtalk/guest",
      },
      {
        name: "status",
        type: "number",
        description: "1成功/0失败",
      },
      {
        name: "from",
        type: "string",
      },
      {
        name: "to",
        type: "string",
      },
      {
        name: "page",
        type: "number",
      },
      {
        name: "page_size",
        type: "number",
      },
    ],
  },
  {
    id: "user.create",
    category: "用户管理",
    method: "POST",
    path: "/api/v1/users",
    summary: "创建用户",
    auth: "jwt",
    body: {
      fields: [
        {
          name: "username",
          type: "string",
          required: true,
        },
        {
          name: "password",
          type: "string",
          required: true,
        },
        {
          name: "phone",
          type: "string",
          required: true,
        },
        {
          name: "email",
          type: "string",
        },
        {
          name: "real_name",
          type: "string",
        },
        {
          name: "role",
          type: "string",
        },
      ],
    },
    contentType: "application/json",
  },
  {
    id: "user.list",
    category: "用户管理",
    method: "GET",
    path: "/api/v1/users",
    summary: "用户分页列表",
    auth: "jwt",
    query: [
      {
        name: "keyword",
        type: "string",
      },
      {
        name: "status",
        type: "number",
      },
      {
        name: "role",
        type: "string",
      },
      {
        name: "dept_id",
        type: "string",
      },
      {
        name: "page",
        type: "number",
      },
      {
        name: "page_size",
        type: "number",
      },
    ],
  },
  {
    id: "user.syncOrg",
    category: "用户管理",
    method: "POST",
    path: "/api/v1/users/sync-org",
    summary: "同步组织架构",
    auth: "jwt",
  },
  {
    id: "user.get",
    category: "用户管理",
    method: "GET",
    path: "/api/v1/users/:id",
    summary: "获取用户详情",
    auth: "jwt",
    pathParams: [
      {
        name: "id",
        type: "string",
        required: true,
      },
    ],
  },
  {
    id: "user.update",
    category: "用户管理",
    method: "PUT",
    path: "/api/v1/users/:id",
    summary: "更新用户基础信息",
    auth: "jwt",
    pathParams: [
      {
        name: "id",
        type: "string",
        required: true,
      },
    ],
    body: {
      fields: [
        {
          name: "email",
          type: "string",
        },
        {
          name: "phone",
          type: "string",
        },
        {
          name: "real_name",
          type: "string",
        },
        {
          name: "avatar",
          type: "string",
        },
      ],
    },
    contentType: "application/json",
  },
  {
    id: "user.changeStatus",
    category: "用户管理",
    method: "PATCH",
    path: "/api/v1/users/:id/status",
    summary: "切换用户启用/禁用",
    auth: "jwt",
    pathParams: [
      {
        name: "id",
        type: "string",
        required: true,
      },
    ],
    body: {
      fields: [
        {
          name: "status",
          type: "number",
          required: true,
        },
      ],
    },
    contentType: "application/json",
  },
  {
    id: "user.delete",
    category: "用户管理",
    method: "DELETE",
    path: "/api/v1/users/:id",
    summary: "软删除用户",
    auth: "jwt",
    pathParams: [
      {
        name: "id",
        type: "string",
        required: true,
      },
    ],
  },
  {
    id: "user.resetPassword",
    category: "用户管理",
    method: "POST",
    path: "/api/v1/users/:id/reset-password",
    summary: "重置用户密码",
    auth: "jwt",
    pathParams: [
      {
        name: "id",
        type: "string",
        required: true,
      },
    ],
    body: {
      fields: [
        {
          name: "new_password",
          type: "string",
          required: true,
        },
      ],
    },
    contentType: "application/json",
  },
  {
    id: "user.syncDing",
    category: "用户管理",
    method: "POST",
    path: "/api/v1/users/:id/sync-dinginfo",
    summary: "按用户同步钉钉信息",
    auth: "jwt",
    pathParams: [
      {
        name: "id",
        type: "string",
        required: true,
      },
    ],
  },
  {
    id: "user.changePhone",
    category: "用户管理",
    method: "PATCH",
    path: "/api/v1/users/:id/phone",
    summary: "修改用户手机号",
    auth: "jwt",
    pathParams: [
      {
        name: "id",
        type: "string",
        required: true,
      },
    ],
    body: {
      fields: [
        {
          name: "phone",
          type: "string",
          required: true,
        },
      ],
    },
    contentType: "application/json",
  },
  {
    id: "dingtalk.listDepartments",
    category: "钉钉同步",
    method: "GET",
    path: "/api/v1/dingtalk-sync/departments",
    summary: "部门列表",
    auth: "admin",
    query: [
      {
        name: "include_inactive",
        type: "boolean",
        description: "true 含停用",
      },
    ],
  },
  {
    id: "dingtalk.listUserDepartments",
    category: "钉钉同步",
    method: "GET",
    path: "/api/v1/dingtalk-sync/users/:id/departments",
    summary: "用户所属部门",
    auth: "admin",
    pathParams: [
      {
        name: "id",
        type: "string",
        required: true,
      },
    ],
  },
  {
    id: "dingtalk.listLogs",
    category: "钉钉同步",
    method: "GET",
    path: "/api/v1/dingtalk-sync/logs",
    summary: "同步日志分页",
    auth: "admin",
    query: [
      {
        name: "sync_type",
        type: "string",
      },
      {
        name: "status",
        type: "string",
      },
      {
        name: "page",
        type: "number",
      },
      {
        name: "page_size",
        type: "number",
      },
    ],
  },
  {
    id: "dingtalk.status",
    category: "钉钉同步",
    method: "GET",
    path: "/api/v1/dingtalk-sync/status",
    summary: "当前同步状态",
    auth: "admin",
  },
  {
    id: "dingtalk.trigger",
    category: "钉钉同步",
    method: "POST",
    path: "/api/v1/dingtalk-sync/trigger",
    summary: "手动触发全量同步",
    auth: "admin",
  },
  {
    id: "dingtalk.deactivateInactive",
    category: "钉钉同步",
    method: "POST",
    path: "/api/v1/dingtalk-sync/deactivate-inactive",
    summary: "停用钉钉侧已离职用户",
    auth: "admin",
  },
  {
    id: "interp.syncBaseData",
    category: "判读中心(接入)",
    method: "POST",
    path: "/api/v1/platform/data/sync",
    summary: "卫星基础数据统一接入",
    auth: "jwt",
    body: {
      fields: [
        {
          name: "(root)",
          type: "array",
          required: true,
          description: "SyncSatelliteItem[]",
        },
      ],
    },
    contentType: "application/json",
  },
  {
    id: "interp.ingestFrames",
    category: "判读中心(接入)",
    method: "POST",
    path: "/api/v1/platform/telemetry/frame/batch",
    summary: "帧数据批量入库",
    auth: "jwt",
    body: {
      fields: [
        {
          name: "dataList",
          type: "array",
          required: true,
        },
      ],
    },
    contentType: "application/json",
  },
  {
    id: "interp.ingestPackages",
    category: "判读中心(接入)",
    method: "POST",
    path: "/api/v1/platform/telemetry/package/batch",
    summary: "遥测包数据批量入库",
    auth: "jwt",
    body: {
      fields: [
        {
          name: "dataList",
          type: "array",
          required: true,
        },
      ],
    },
    contentType: "application/json",
  },
  {
    id: "interp.ingestParams",
    category: "判读中心(接入)",
    method: "POST",
    path: "/api/v1/platform/telemetry/param/batch",
    summary: "遥测参数数据批量入库",
    auth: "jwt",
    body: {
      fields: [
        {
          name: "dataList",
          type: "array",
          required: true,
        },
      ],
    },
    contentType: "application/json",
  },
  {
    id: "interp.listSatellites",
    category: "判读中心(接入)",
    method: "GET",
    path: "/api/v1/platform/satellites",
    summary: "卫星列表",
    auth: "jwt",
    query: [
      {
        name: "keyword",
        type: "string",
      },
      {
        name: "source",
        type: "number",
      },
      {
        name: "page",
        type: "number",
      },
      {
        name: "page_size",
        type: "number",
      },
    ],
  },
  {
    id: "interp.getSatelliteTree",
    category: "判读中心(接入)",
    method: "GET",
    path: "/api/v1/platform/satellites/:id/tree",
    summary: "卫星包参数树",
    auth: "jwt",
    pathParams: [
      {
        name: "id",
        type: "string",
        required: true,
        description: "卫星雪花 ID，须原样字符串（勿用 Number）",
      },
    ],
  },
  {
    id: "interp.listPackages",
    category: "判读中心(接入)",
    method: "GET",
    path: "/api/v1/platform/packages",
    summary: "遥测包列表",
    auth: "jwt",
    query: [
      {
        name: "satellite_id",
        type: "string",
      },
      {
        name: "keyword",
        type: "string",
      },
      {
        name: "page",
        type: "number",
      },
      {
        name: "page_size",
        type: "number",
      },
    ],
  },
  {
    id: "interp.listParams",
    category: "判读中心(接入)",
    method: "GET",
    path: "/api/v1/platform/params",
    summary: "遥测参数列表",
    auth: "jwt",
    query: [
      {
        name: "package_id",
        type: "string",
      },
      {
        name: "satellite_id",
        type: "string",
      },
      {
        name: "keyword",
        type: "string",
      },
      {
        name: "para_type",
        type: "number",
      },
      {
        name: "proc_id",
        type: "number",
      },
      {
        name: "page",
        type: "number",
      },
      {
        name: "page_size",
        type: "number",
      },
    ],
  },
  {
    id: "interp.listInstructionGroups",
    category: "判读中心(接入)",
    method: "GET",
    path: "/api/v1/platform/instruction-groups",
    summary: "指令组列表",
    auth: "jwt",
    query: [
      {
        name: "satellite_id",
        type: "string",
      },
      {
        name: "keyword",
        type: "string",
      },
      {
        name: "page",
        type: "number",
      },
      {
        name: "page_size",
        type: "number",
      },
    ],
  },
  {
    id: "interp.listInstructions",
    category: "判读中心(接入)",
    method: "GET",
    path: "/api/v1/platform/instructions",
    summary: "指令列表",
    auth: "jwt",
    query: [
      {
        name: "ins_group_id",
        type: "string",
      },
      {
        name: "satellite_id",
        type: "string",
      },
      {
        name: "keyword",
        type: "string",
      },
      {
        name: "page",
        type: "number",
      },
      {
        name: "page_size",
        type: "number",
      },
    ],
  },
  {
    id: "interp.syncInstructions",
    category: "判读中心(接入)",
    method: "POST",
    path: "/api/v1/platform/satellite/instructions/sync",
    summary: "卫星指令全量同步",
    auth: "jwt",
    body: {
      fields: [
        {
          name: "satelliteName",
          type: "string",
          required: true,
        },
        {
          name: "satelliteCode",
          type: "string",
          required: true,
        },
        {
          name: "source",
          type: "number",
          required: true,
        },
        {
          name: "insGroups",
          type: "array",
          required: true,
        },
      ],
    },
    contentType: "application/json",
  },
  {
    id: "interp.listSyncLogs",
    category: "判读中心(接入)",
    method: "GET",
    path: "/api/v1/platform/sync-logs",
    summary: "同步日志列表",
    auth: "jwt",
    query: [
      {
        name: "status",
        type: "string",
      },
      {
        name: "sync_type",
        type: "number",
        description: "0参数/1指令",
      },
      {
        name: "page",
        type: "number",
      },
      {
        name: "page_size",
        type: "number",
      },
    ],
  },
  {
    id: "interp.getSyncLogDetail",
    category: "判读中心(接入)",
    method: "GET",
    path: "/api/v1/platform/sync-logs/:id",
    summary: "同步日志详情",
    auth: "jwt",
    pathParams: [
      {
        name: "id",
        type: "string",
        required: true,
      },
    ],
  },
  {
    id: "interp.classifyParams",
    category: "判读中心(接入)",
    method: "POST",
    path: "/api/v1/platform/satellites/:id/classify-params",
    summary: "AI 参数分类建议",
    auth: "jwt",
    pathParams: [
      {
        name: "id",
        type: "string",
        required: true,
      },
    ],
  },
  {
    id: "interp.applyClassification",
    category: "判读中心(接入)",
    method: "POST",
    path: "/api/v1/platform/params/apply-classification",
    summary: "应用参数分类结果",
    auth: "jwt",
    body: {
      fields: [
        {
          name: "items",
          type: "array",
          required: true,
        },
      ],
    },
    contentType: "application/json",
  },
  {
    id: "dc.listFrameData",
    category: "数据中心",
    method: "GET",
    path: "/api/v1/platform/datacenter/frame-data",
    summary: "帧数据按时间范围查询",
    auth: "jwt",
    query: [
      {
        name: "startTime",
        type: "string",
        required: true,
      },
      {
        name: "endTime",
        type: "string",
        required: true,
      },
      {
        name: "satelliteId",
        type: "string",
        required: true,
      },
      {
        name: "page",
        type: "number",
      },
      {
        name: "page_size",
        type: "number",
      },
    ],
  },
  {
    id: "dc.listPackageData",
    category: "数据中心",
    method: "GET",
    path: "/api/v1/platform/datacenter/package-data",
    summary: "遥测包数据查询",
    auth: "jwt",
    query: [
      {
        name: "startTime",
        type: "string",
        required: true,
      },
      {
        name: "endTime",
        type: "string",
        required: true,
      },
      {
        name: "packageId",
        type: "string",
        required: true,
      },
      {
        name: "type",
        type: "number",
      },
      {
        name: "page",
        type: "number",
      },
      {
        name: "page_size",
        type: "number",
      },
    ],
  },
  {
    id: "dc.listParamData",
    category: "数据中心",
    method: "GET",
    path: "/api/v1/platform/datacenter/param-data",
    summary: "遥测参数数据查询",
    auth: "jwt",
    query: [
      {
        name: "startTime",
        type: "string",
        required: true,
      },
      {
        name: "endTime",
        type: "string",
        required: true,
      },
      {
        name: "paramId",
        type: "string",
        required: true,
      },
      {
        name: "type",
        type: "number",
      },
      {
        name: "page",
        type: "number",
      },
      {
        name: "page_size",
        type: "number",
      },
    ],
  },
  {
    id: "dc.sendInstructionLog",
    category: "数据中心",
    method: "POST",
    path: "/api/v1/platform/datacenter/instruction-send",
    summary: "指令发送日志录入",
    auth: "jwt",
    body: {
      fields: [
        {
          name: "refWaterId",
          type: "string",
          required: true,
        },
        {
          name: "starCode",
          type: "string",
          required: true,
        },
        {
          name: "insGroupCode",
          type: "string",
          required: true,
        },
        {
          name: "userName",
          type: "string",
          required: true,
        },
        {
          name: "insCode",
          type: "string",
          required: true,
        },
        {
          name: "sendTime",
          type: "string",
          required: true,
          description: "yyyy-MM-dd HH:mm:ss",
        },
      ],
    },
    contentType: "application/json",
  },
  {
    id: "dc.listInstructionSendLogs",
    category: "数据中心",
    method: "GET",
    path: "/api/v1/platform/datacenter/instruction-send",
    summary: "指令发送日志分页",
    auth: "jwt",
    query: [
      {
        name: "satelliteCode",
        type: "string",
      },
      {
        name: "start",
        type: "string",
      },
      {
        name: "end",
        type: "string",
      },
      {
        name: "page",
        type: "number",
      },
      {
        name: "pageSize",
        type: "number",
      },
    ],
  },
  {
    id: "judge.health",
    category: "判读规则(judge)",
    method: "GET",
    path: "/api/v1/judge/health",
    summary: "判读模块健康检查",
    auth: "public",
  },
  {
    id: "judge.listRules",
    category: "判读规则(judge)",
    method: "GET",
    path: "/api/v1/judge/rules",
    summary: "判读规则列表",
    auth: "jwt",
    query: [
      {
        name: "keyword",
        type: "string",
      },
      {
        name: "status",
        type: "string",
      },
      {
        name: "paramCode",
        type: "string",
      },
      {
        name: "satelliteId",
        type: "number",
        description: "可选；按规则绑定的卫星主键精确过滤",
      },
      {
        name: "page",
        type: "number",
      },
      {
        name: "page_size",
        type: "number",
        description: "每页条数；默认 20，上限 100000",
      },
    ],
  },
  {
    id: "judge.createRule",
    category: "判读规则(judge)",
    method: "POST",
    path: "/api/v1/judge/rules",
    summary: "创建判读规则草稿",
    auth: "jwt",
    body: {
      fields: [
        {
          name: "ruleCode",
          type: "string",
        },
        {
          name: "ruleName",
          type: "string",
          required: true,
        },
        {
          name: "priority",
          type: "number",
        },
        {
          name: "missingDataPolicy",
          type: "string",
        },
        {
          name: "ruleTree",
          type: "object",
          required: true,
        },
        {
          name: "scope",
          type: "array",
        },
        {
          name: "satelliteCode",
          type: "string",
        },
      ],
    },
    contentType: "application/json",
  },
  {
    id: "judge.listRuleParams",
    category: "判读规则(judge)",
    method: "GET",
    path: "/api/v1/judge/rule-params",
    summary: "已发布规则参数编码列表",
    auth: "jwt",
  },
  {
    id: "judge.getRule",
    category: "判读规则(judge)",
    method: "GET",
    path: "/api/v1/judge/rules/:id",
    summary: "规则详情",
    auth: "jwt",
    pathParams: [
      {
        name: "id",
        type: "string",
        required: true,
      },
    ],
  },
  {
    id: "judge.updateRule",
    category: "判读规则(judge)",
    method: "PUT",
    path: "/api/v1/judge/rules/:id",
    summary: "覆盖更新规则草稿",
    auth: "jwt",
    pathParams: [
      {
        name: "id",
        type: "string",
        required: true,
      },
    ],
    body: {
      fields: [
        {
          name: "ruleName",
          type: "string",
          required: true,
        },
        {
          name: "priority",
          type: "number",
        },
        {
          name: "missingDataPolicy",
          type: "string",
        },
        {
          name: "ruleTree",
          type: "object",
          required: true,
        },
        {
          name: "scope",
          type: "array",
        },
        {
          name: "satelliteCode",
          type: "string",
        },
      ],
    },
    contentType: "application/json",
  },
  {
    id: "judge.deleteRule",
    category: "判读规则(judge)",
    method: "DELETE",
    path: "/api/v1/judge/rules/:id",
    summary: "软删除规则",
    auth: "jwt",
    pathParams: [
      {
        name: "id",
        type: "string",
        required: true,
      },
    ],
  },
  {
    id: "judge.publishRule",
    category: "判读规则(judge)",
    method: "POST",
    path: "/api/v1/judge/rules/:id/publish",
    summary: "发布规则",
    auth: "jwt",
    pathParams: [
      {
        name: "id",
        type: "string",
        required: true,
      },
    ],
  },
  {
    id: "judge.disableRule",
    category: "判读规则(judge)",
    method: "POST",
    path: "/api/v1/judge/rules/:id/disable",
    summary: "禁用规则",
    auth: "jwt",
    pathParams: [
      {
        name: "id",
        type: "string",
        required: true,
      },
    ],
  },
  {
    id: "judge.enableRule",
    category: "判读规则(judge)",
    method: "POST",
    path: "/api/v1/judge/rules/:id/enable",
    summary: "启用规则",
    auth: "jwt",
    pathParams: [
      {
        name: "id",
        type: "string",
        required: true,
      },
    ],
  },
  {
    id: "judge.publishDirect",
    category: "判读规则(judge)",
    method: "POST",
    path: "/api/v1/judge/rules/publish",
    summary: "一站式校验并发布",
    auth: "jwt",
    body: {
      fields: [
        {
          name: "ruleId",
          type: "string",
        },
        {
          name: "ruleCode",
          type: "string",
        },
        {
          name: "ruleName",
          type: "string",
          required: true,
        },
        {
          name: "priority",
          type: "number",
        },
        {
          name: "missingDataPolicy",
          type: "string",
        },
        {
          name: "ruleTree",
          type: "object",
          required: true,
        },
        {
          name: "scope",
          type: "array",
        },
        {
          name: "satelliteCode",
          type: "string",
        },
      ],
    },
    contentType: "application/json",
  },
  {
    id: "judge.simulate",
    category: "判读规则(judge)",
    method: "POST",
    path: "/api/v1/judge/rules/simulate",
    summary: "模拟运行（不写库）",
    auth: "jwt",
    body: {
      fields: [
        {
          name: "ruleCode",
          type: "string",
          required: true,
        },
        {
          name: "scope",
          type: "array",
        },
        {
          name: "missingDataPolicy",
          type: "string",
        },
        {
          name: "ruleTree",
          type: "object",
          required: true,
        },
        {
          name: "current",
          type: "object",
        },
        {
          name: "previous",
          type: "object",
        },
      ],
    },
    contentType: "application/json",
  },
  {
    id: "judge.listRevisions",
    category: "判读规则(judge)",
    method: "GET",
    path: "/api/v1/judge/rules/:id/revisions",
    summary: "规则历史版本",
    auth: "jwt",
    pathParams: [
      {
        name: "id",
        type: "string",
        required: true,
      },
    ],
  },
  {
    id: "judge.listEvaluations",
    category: "判读规则(judge)",
    method: "GET",
    path: "/api/v1/judge/evaluations",
    summary: "判读结果列表",
    auth: "jwt",
    query: [
      {
        name: "ruleId",
        type: "string",
      },
      {
        name: "deviceId",
        type: "string",
      },
      {
        name: "status",
        type: "string",
      },
      {
        name: "startTime",
        type: "string",
      },
      {
        name: "endTime",
        type: "string",
      },
      {
        name: "page",
        type: "number",
      },
      {
        name: "page_size",
        type: "number",
      },
    ],
  },
  {
    id: "dr.listConfigs",
    category: "每日报告",
    method: "GET",
    path: "/api/v1/daily-report/configs",
    summary: "报告配置列表",
    auth: "jwt",
    query: [
      {
        name: "styleCode",
        type: "string",
      },
      {
        name: "parentGUID",
        type: "string",
      },
    ],
  },
  {
    id: "dr.createConfig",
    category: "每日报告",
    method: "POST",
    path: "/api/v1/daily-report/configs",
    summary: "新建报告配置",
    auth: "jwt",
    body: {
      fields: [
        {
          name: "name",
          type: "string",
          required: true,
        },
        {
          name: "styleCode",
          type: "string",
          required: true,
        },
        {
          name: "parentGUID",
          type: "string",
          required: true,
        },
        {
          name: "satelliteName",
          type: "string",
        },
        {
          name: "remark",
          type: "string",
        },
        {
          name: "periodDays",
          type: "number",
        },
        {
          name: "owner",
          type: "string",
        },
      ],
    },
    contentType: "application/json",
  },
  {
    id: "dr.updateConfig",
    category: "每日报告",
    method: "PUT",
    path: "/api/v1/daily-report/configs/:id",
    summary: "更新报告配置",
    auth: "jwt",
    pathParams: [
      {
        name: "id",
        type: "string",
        required: true,
      },
    ],
    body: {
      fields: [
        {
          name: "name",
          type: "string",
        },
        {
          name: "remark",
          type: "string",
        },
        {
          name: "periodDays",
          type: "number",
        },
        {
          name: "owner",
          type: "string",
        },
      ],
    },
    contentType: "application/json",
  },
  {
    id: "dr.deleteConfig",
    category: "每日报告",
    method: "DELETE",
    path: "/api/v1/daily-report/configs/:id",
    summary: "删除报告配置",
    auth: "jwt",
    pathParams: [
      {
        name: "id",
        type: "string",
        required: true,
      },
    ],
  },
  {
    id: "dr.listItems",
    category: "每日报告",
    method: "GET",
    path: "/api/v1/daily-report/configs/:id/items",
    summary: "配置勾选项列表",
    auth: "jwt",
    pathParams: [
      {
        name: "id",
        type: "string",
        required: true,
      },
    ],
  },
  {
    id: "dr.saveItems",
    category: "每日报告",
    method: "PUT",
    path: "/api/v1/daily-report/configs/:id/items/batch",
    summary: "全量覆盖保存勾选项",
    auth: "jwt",
    pathParams: [
      {
        name: "id",
        type: "string",
        required: true,
      },
    ],
    body: {
      fields: [
        {
          name: "items",
          type: "array",
          required: true,
        },
      ],
    },
    contentType: "application/json",
  },
  {
    id: "dr.bulkAddItems",
    category: "每日报告",
    method: "POST",
    path: "/api/v1/daily-report/configs/:id/items/bulk-add",
    summary: "按条件批量添加勾选项",
    auth: "jwt",
    pathParams: [
      {
        name: "id",
        type: "string",
        required: true,
      },
    ],
    body: {
      fields: [
        {
          name: "keyword",
          type: "string",
        },
        {
          name: "paraClassGUID",
          type: "number",
        },
      ],
    },
    contentType: "application/json",
  },
  {
    id: "dr.listVersionItems",
    category: "每日报告",
    method: "GET",
    path: "/api/v1/daily-report/configs/:id/version-items",
    summary: "版本统计勾选项",
    auth: "jwt",
    pathParams: [
      {
        name: "id",
        type: "string",
        required: true,
      },
    ],
  },
  {
    id: "dr.saveVersionItems",
    category: "每日报告",
    method: "PUT",
    path: "/api/v1/daily-report/configs/:id/version-items/batch",
    summary: "全量覆盖保存版本统计项",
    auth: "jwt",
    pathParams: [
      {
        name: "id",
        type: "string",
        required: true,
      },
    ],
    body: {
      fields: [
        {
          name: "items",
          type: "array",
          required: true,
        },
      ],
    },
    contentType: "application/json",
  },
  {
    id: "dr.getTask",
    category: "每日报告",
    method: "GET",
    path: "/api/v1/daily-report/configs/:id/task",
    summary: "查询配置定时任务",
    auth: "jwt",
    pathParams: [
      {
        name: "id",
        type: "string",
        required: true,
      },
    ],
  },
  {
    id: "dr.saveTask",
    category: "每日报告",
    method: "PUT",
    path: "/api/v1/daily-report/configs/:id/task",
    summary: "保存定时任务",
    auth: "jwt",
    pathParams: [
      {
        name: "id",
        type: "string",
        required: true,
      },
    ],
    body: {
      fields: [
        {
          name: "cronExpr",
          type: "string",
          required: true,
        },
        {
          name: "enabled",
          type: "boolean",
        },
      ],
    },
    contentType: "application/json",
  },
  {
    id: "dr.triggerTask",
    category: "每日报告",
    method: "POST",
    path: "/api/v1/daily-report/configs/:id/task/trigger",
    summary: "手动触发任务",
    auth: "jwt",
    pathParams: [
      {
        name: "id",
        type: "string",
        required: true,
      },
    ],
  },
  {
    id: "dr.listRuns",
    category: "每日报告",
    method: "GET",
    path: "/api/v1/daily-report/runs",
    summary: "报告运行记录列表",
    auth: "jwt",
    query: [
      {
        name: "configId",
        type: "number",
      },
      {
        name: "limit",
        type: "number",
      },
    ],
  },
  {
    id: "dr.getRun",
    category: "每日报告",
    method: "GET",
    path: "/api/v1/daily-report/runs/:runId",
    summary: "运行记录详情",
    auth: "jwt",
    pathParams: [
      {
        name: "runId",
        type: "string",
        required: true,
      },
    ],
  },
  {
    id: "dr.saveRun",
    category: "每日报告",
    method: "PUT",
    path: "/api/v1/daily-report/runs/:runId/save",
    summary: "保存报告结论与明细备注",
    auth: "jwt",
    pathParams: [
      {
        name: "runId",
        type: "string",
        required: true,
      },
    ],
    body: {
      fields: [
        {
          name: "conclusion",
          type: "string",
        },
        {
          name: "itemRemarks",
          type: "array",
        },
      ],
    },
    contentType: "application/json",
  },
  {
    id: "dr.deleteRun",
    category: "每日报告",
    method: "DELETE",
    path: "/api/v1/daily-report/runs/:runId",
    summary: "删除运行记录",
    auth: "jwt",
    pathParams: [
      {
        name: "runId",
        type: "string",
        required: true,
      },
    ],
  },
  {
    id: "dr.listRunItems",
    category: "每日报告",
    method: "GET",
    path: "/api/v1/daily-report/runs/:runId/items",
    summary: "运行判读明细",
    auth: "jwt",
    pathParams: [
      {
        name: "runId",
        type: "string",
        required: true,
      },
    ],
  },
  {
    id: "dr.listRunVersionItems",
    category: "每日报告",
    method: "GET",
    path: "/api/v1/daily-report/runs/:runId/version-items",
    summary: "运行版本统计快照",
    auth: "jwt",
    pathParams: [
      {
        name: "runId",
        type: "string",
        required: true,
      },
    ],
  },
  {
    id: "dr.aux.styles",
    category: "每日报告辅助",
    method: "GET",
    path: "/api/v1/judge/styles",
    summary: "型号列表",
    auth: "jwt",
  },
  {
    id: "dr.aux.dataVersions",
    category: "每日报告辅助",
    method: "GET",
    path: "/api/v1/judge/data-versions",
    summary: "数据版本/批次列表",
    auth: "jwt",
    query: [
      {
        name: "styleCode",
        type: "string",
      },
    ],
  },
  {
    id: "dr.aux.paraClasses",
    category: "每日报告辅助",
    method: "GET",
    path: "/api/v1/judge/para-classes",
    summary: "参数包分组",
    auth: "jwt",
    query: [
      {
        name: "styleCode",
        type: "string",
      },
    ],
  },
  {
    id: "dr.aux.paramRules",
    category: "每日报告辅助",
    method: "GET",
    path: "/api/v1/judge/param-rules",
    summary: "参数判读规则分页",
    auth: "jwt",
    query: [
      {
        name: "styleCode",
        type: "string",
      },
      {
        name: "parentGUID",
        type: "number",
      },
      {
        name: "satelliteName",
        type: "string",
        description: "可选；parentGUID 为 PG 卫星 id 时，配合 styleCode(=卫星编码) 映射判读库 GUID",
      },
      {
        name: "paraClassGUID",
        type: "number",
      },
      {
        name: "keyword",
        type: "string",
      },
      {
        name: "page",
        type: "number",
      },
      {
        name: "pageSize",
        type: "number",
      },
    ],
  },
  {
    id: "dr.aux.algorithms",
    category: "每日报告辅助",
    method: "GET",
    path: "/api/v1/judge/algorithms",
    summary: "算法列表",
    auth: "jwt",
  },
  {
    id: "dr.aux.params",
    category: "每日报告辅助",
    method: "GET",
    path: "/api/v1/judge/params",
    summary: "遥测参数目录",
    auth: "jwt",
    query: [
      {
        name: "styleCode",
        type: "string",
      },
      {
        name: "parentGUID",
        type: "number",
      },
      {
        name: "paraClassGUID",
        type: "number",
      },
      {
        name: "keyword",
        type: "string",
      },
      {
        name: "versionOnly",
        type: "boolean",
      },
      {
        name: "softwareCategory",
        type: "string",
      },
      {
        name: "page",
        type: "number",
      },
      {
        name: "pageSize",
        type: "number",
      },
    ],
  },
  {
    id: "dr.aux.commandParams",
    category: "每日报告辅助",
    method: "GET",
    path: "/api/v1/judge/command-params",
    summary: "指令参数列表（stub）",
    auth: "jwt",
  },
  {
    id: "dr.aux.commandParamDetail",
    category: "每日报告辅助",
    method: "GET",
    path: "/api/v1/judge/command-params/:cmdGUID",
    summary: "指令详情（未实现）",
    auth: "jwt",
    pathParams: [
      {
        name: "cmdGUID",
        type: "string",
        required: true,
      },
    ],
  },
  {
    id: "dr.aux.monitorRules",
    category: "每日报告辅助",
    method: "GET",
    path: "/api/v1/judge/monitor-rules",
    summary: "监视规则（stub）",
    auth: "jwt",
  },
  {
    id: "dr.aux.versionChildren",
    category: "每日报告辅助",
    method: "GET",
    path: "/api/v1/judge/version-children",
    summary: "版本子项（stub）",
    auth: "jwt",
  },
  {
    id: "dr.aux.cmdClasses",
    category: "每日报告辅助",
    method: "GET",
    path: "/api/v1/judge/cmd-classes",
    summary: "指令分类（stub）",
    auth: "jwt",
  },
  {
    id: "dr.aux.authedSatellites",
    category: "每日报告辅助",
    method: "GET",
    path: "/api/v1/satellite/authed-satellites",
    summary: "授权卫星树",
    auth: "jwt",
  },
  {
    id: "ruleengine.telemetryPreview",
    category: "规则引擎",
    method: "GET",
    path: "/api/v1/ruleengine/telemetry/preview",
    summary: "遥测样本预览执行",
    auth: "public",
    query: [
      {
        name: "rule_id",
        type: "string",
        required: true,
      },
      {
        name: "table",
        type: "string",
      },
      {
        name: "param",
        type: "string",
      },
      {
        name: "start",
        type: "string",
      },
      {
        name: "end",
        type: "string",
      },
      {
        name: "limit",
        type: "number",
      },
    ],
  },
];

export const API_CATEGORIES: string[] = Array.from(
  new Set(API_CATALOG.map((e) => e.category)),
);
