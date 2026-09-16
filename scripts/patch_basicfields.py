p = r'frontend/src/modules/interpretation/JudgeRuleListPage.tsx'
s = open(p, encoding='utf-8').read()

# 老片段（精确）
old = (
    "}, []);\n"
    "\n"
    "  // 编辑回显时序问题修复：\n"
    "  //   - 弹窗打开时 antd Form 的 initialValues 已经写入 satelliteCode，但 satOptions 此时还是 []；\n"
    "  //   - Select 找不到对应 option 会\"丢弃\"value，UI 上看似空。\n"
    "  //   - 这里在 satOptions 就绪 + 表单值仍为空时，主动把应该回显的 satelliteCode 重新写一次。\n"
    "  // 同时，也响应父组件传入的 satelliteCode（用户在 RuleDesigner 切换卫星后回写 BasicFields）。\n"
    "// 挂载即根据 props 立刻 setFieldsValue（不依赖 satOptions），\n"
    "// 这样即便 satOptions 还在异步加载，Form 字段值已就位。\n"
    "useEffect(() => {\n"
    "  const want = satelliteCode || initial?.satelliteCode || '';\n"
    "  if (want && form.getFieldValue('satelliteCode') !== want) {\n"
    "    form.setFieldsValue({ satelliteCode: want });\n"
    "  }\n"
    "  // eslint-disable-next-line react-hooks/exhaustive-deps\n"
    "}, []);\n"
    "\n"
    "useEffect(() => {\n"
    "  // satOptions 加载完后，如果表单值不在 options 中，再写一次覆盖\"先写后丢\"问题。\n"
    "  if (satLoading) return;\n"
    "  if (satOptions.length === 0) return;\n"
    "  const want = satelliteCode || initial?.satelliteCode || '';\n"
    "  if (!want) return;\n"
    "  const current = form.getFieldValue('satelliteCode');\n"
    "  if (current === want && satOptions.some((o) => o.value === current)) return;\n"
    "  form.setFieldsValue({ satelliteCode: want });\n"
    "}, [satLoading, satOptions, satelliteCode, initial?.satelliteCode, form]);\n"
    "\n"
    "  return (\n"
)

# 新片段
new = (
    "}, []);\n"
    "\n"
    "  // 完全受控：本组件自行管理当前选中的 satelliteCode，\n"
    "  // 不再依赖 Form 字段值（绕开 antd Select \"options 为空时丢弃 value\" 的回显时序问题）。\n"
    "  // 提交时通过 hidden Form.Item 把值同步给 antd Form（submitEditor 用 values.satelliteCode）。\n"
    "  const [localSatCode, setLocalSatCode] = useState<string>(\n"
    "    satelliteCode || initial?.satelliteCode || '',\n"
    "  );\n"
    "  // 父组件 prop 变化（RuleDesigner 切换卫星后回写、initial 异步加载完成）时同步本地态。\n"
    "  useEffect(() => {\n"
    "    const want = satelliteCode || initial?.satelliteCode || '';\n"
    "    if (want && want !== localSatCode) {\n"
    "      setLocalSatCode(want);\n"
    "    }\n"
    "  }, [satelliteCode, initial?.satelliteCode]);\n"
    "\n"
    "  // 把 localSatCode 同步给 antd Form，submitEditor 通过 values.satelliteCode 读取。\n"
    "  useEffect(() => {\n"
    "    if (form.getFieldValue('satelliteCode') !== localSatCode) {\n"
    "      form.setFieldsValue({ satelliteCode: localSatCode });\n"
    "    }\n"
    "  }, [localSatCode, form]);\n"
    "\n"
    "  return (\n"
)

assert old in s, 'OLD not found'
s = s.replace(old, new, 1)
open(p, 'w', encoding='utf-8').write(s)
print('OK, replaced')