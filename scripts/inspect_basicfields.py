p = r'frontend/src/modules/interpretation/JudgeRuleListPage.tsx'
s = open(p, encoding='utf-8').read()

old = (
    "}, []);\n"
    "\n"
    "  // 编辑回显时序问题修复：\n"
    "  //   - 弹窗打开时 antd Form 的 initialValues 已经写入 satelliteCode，但 satOptions 此时还是 []；\n"
    "  //   - Select 找不到对应 option 会\"丢弃\"value，UI 上看似空。\n"
    "  //   - 这里在 satOptions 就绪 + 表单值仍为空时，主动把应该回显的 satelliteCode 重新写一次。\n"
    "  // 同时，也响应父组件传入的 satelliteCode（用户在 RuleDesigner 切换卫星后回写 BasicFields）。\n"
    "// 挂载即根据 props 立刻 setFieldsValue（不依赖 satOptions），\n"
    "// 这样即便 satOptions 还在异步加载，Form 字段值先就位。\n"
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

# 看看实际的字节数
i0 = s.find("}, []);\n\n  // 编辑回显时序")
print('found at', i0)
if i0 >= 0:
    # 把不匹配的部分打印出来
    chunk = s[i0:i0+len(old)]
    for k in range(min(len(old), len(chunk))):
        if old[k] != chunk[k]:
            print(f'diff at offset {k}: old={old[k-3:k+10]!r} chunk={chunk[k-3:k+10]!r}')
            break