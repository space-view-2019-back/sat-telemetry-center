"""
基于 FastAPI /openapi.json + 真实调用，生成 API Markdown 文档
- 字段类型从 anyOf/$ref 中正确解析
- 真实请求/响应样例（直接 POST 到服务）
"""
import json
import re
import urllib.request
from collections import defaultdict

OPENAPI_URL = "http://127.0.0.1:8002/openapi.json"
BASE_URL = "http://127.0.0.1:8002"
OUTPUT_PATH = r"c:/Users/wh/CodeBuddy/sat-telemetry-center/telemetry-analysis-service/API.md"


def http_post(path, payload):
    req = urllib.request.Request(
        f"{BASE_URL}{path}",
        data=json.dumps(payload).encode("utf-8"),
        headers={"Content-Type": "application/json"},
        method="POST",
    )
    try:
        with urllib.request.urlopen(req, timeout=30) as r:
            return r.status, r.read().decode("utf-8")
    except Exception as e:
        return -1, str(e)


def fetch_openapi():
    with urllib.request.urlopen(OPENAPI_URL) as r:
        return json.loads(r.read().decode("utf-8"))


def resolve_ref(spec, ref):
    if not ref.startswith("#/"):
        return None
    parts = ref[2:].split("/")
    cur = spec
    for p in parts:
        if not isinstance(cur, dict):
            return None
        cur = cur.get(p)
    return cur


def get_schema(spec, schema):
    if not isinstance(schema, dict):
        return {}
    if "$ref" in schema:
        return resolve_ref(spec, schema["$ref"]) or {}
    return schema


def short_type(spec, schema, wrap_array=True):
    """从 schema 中提取简短的字段类型字符串"""
    if not isinstance(schema, dict):
        return "any"
    if "type" in schema:
        t = schema["type"]
        if t == "array":
            items = get_schema(spec, schema.get("items", {})) or {}
            inner = short_type(spec, items, wrap_array=False)
            return f"array<{inner}>"
        if t == "integer":
            return "integer" + (f"({schema['format']})" if schema.get("format") else "")
        if t == "number":
            return "number" + (f"({schema['format']})" if schema.get("format") else "")
        if t == "boolean":
            return "boolean"
        if t == "string":
            return "string" + (f"({schema['format']})" if schema.get("format") else "")
        if t == "object":
            return "object"
    if "$ref" in schema:
        return schema["$ref"].split("/")[-1]
    if "anyOf" in schema:
        opts = []
        for s in schema["anyOf"]:
            resolved = get_schema(spec, s) or {}
            # 过滤掉 nullable 与 null
            if resolved.get("type") == "null":
                continue
            # 过滤 Pydantic 兜底的空 schema
            if not resolved and "$ref" not in s:
                continue
            opts.append(short_type(spec, s, wrap_array=False))
        return " | ".join(opts) if opts else "any"
    if "allOf" in schema:
        opts = [short_type(spec, s, wrap_array=False) for s in schema["allOf"]]
        return " & ".join(opts) if opts else "any"
    if "enum" in schema:
        return "enum"
    return "any"


def example_from_schema(spec, schema, depth=0, max_depth=4):
    if depth > max_depth:
        return None
    if not isinstance(schema, dict):
        return None
    if "example" in schema:
        return schema["example"]
    if "default" in schema:
        return schema["default"]
    if "enum" in schema and schema["enum"]:
        return schema["enum"][0]
    if "allOf" in schema:
        merged = {"type": "object", "properties": {}, "required": []}
        for sub in schema["allOf"]:
            sub = get_schema(spec, sub) or {}
            for k, v in (sub.get("properties") or {}).items():
                merged["properties"][k] = v
            for r in (sub.get("required") or []):
                if r not in merged["required"]:
                    merged["required"].append(r)
        return example_from_schema(spec, merged, depth + 1, max_depth)
    if "anyOf" in schema:
        opts = [s for s in schema["anyOf"] if get_schema(spec, s).get("type") != "null"]
        if opts:
            return example_from_schema(spec, opts[0], depth + 1, max_depth)
    t = schema.get("type")
    if t == "object" or "properties" in schema:
        obj = {}
        for k, v in (schema.get("properties") or {}).items():
            val = example_from_schema(spec, v, depth + 1, max_depth)
            if val is not None:
                obj[k] = val
        return obj
    if t == "array":
        items = schema.get("items", {})
        return [example_from_schema(spec, items, depth + 1, max_depth)]
    if t == "integer":
        return 0
    if t == "number":
        return 0.0
    if t == "boolean":
        return False
    if t == "string":
        fmt = schema.get("format", "")
        if fmt == "date-time":
            return "2026-08-04T08:00:00"
        if fmt == "date":
            return "2026-08-04"
        if fmt == "email":
            return "user@example.com"
        if fmt == "uri" or fmt == "url":
            return "https://example.com"
        return "string"
    return None


def _format_value(v):
    if isinstance(v, float):
        if v.is_integer():
            return str(int(v))
        return f"{v:g}"
    if isinstance(v, dict):
        return json.dumps(v, ensure_ascii=False)
    return str(v)


def render_table(headers, rows):
    lines = [
        "| " + " | ".join(headers) + " |",
        "| " + " | ".join(["---"] * len(headers)) + " |",
    ]
    for r in rows:
        cells = []
        for c in r:
            if c is None:
                cells.append("")
            else:
                cells.append(str(c).replace("|", "\\|").replace("\n", "<br>"))
        lines.append("| " + " | ".join(cells) + " |")
    return "\n".join(lines)


def build_param_rows(spec, params):
    rows = []
    for p in params:
        sch = get_schema(spec, p.get("schema", {})) or {}
        rows.append([
            p.get("name", ""),
            p.get("in", ""),
            short_type(spec, sch),
            "是" if p.get("required") else "否",
            (p.get("description") or sch.get("description") or "").strip(),
        ])
    return rows


def build_field_rows(spec, schema, required_set=None):
    rows = []
    sch = get_schema(spec, schema) or {}
    props = sch.get("properties") or {}
    req_set = set(required_set or sch.get("required") or [])
    for name, sub in props.items():
        sub = get_schema(spec, sub) or {}
        typ = short_type(spec, sub)
        # 提取 additionalProperties 的描述
        desc = (sub.get("description") or "").strip()
        if "enum" in sub and sub["enum"]:
            desc = (desc + " 枚举: " + ", ".join(map(_format_value, sub["enum"]))).strip()
        if "default" in sub:
            desc = (desc + f" 默认: {_format_value(sub['default'])}").strip()
        rows.append([name, typ, "是" if name in req_set else "否", desc])
    return rows


def render_example(label, obj_or_str):
    if isinstance(obj_or_str, str):
        return f"**{label}**\n\n```json\n{obj_or_str}\n```\n"
    body = json.dumps(obj_or_str, ensure_ascii=False, indent=2)
    return f"**{label}**\n\n```json\n{body}\n```\n"


def main():
    spec = fetch_openapi()
    info = spec.get("info", {})
    title = info.get("title", "API 文档")
    version = info.get("version", "")
    description = info.get("description", "")

    paths = spec.get("paths", {})
    grouped = defaultdict(list)
    for path, methods in paths.items():
        for method, op in methods.items():
            if method.lower() not in ("get", "post", "put", "delete", "patch"):
                continue
            tag = (op.get("tags") or ["默认"])[0]
            grouped[tag].append((method.upper(), path, op))

    lines = []
    lines.append(f"# {title}\n")
    lines.append(f"**版本**: `{version}`  ")
    lines.append(f"**Base URL**: `http://127.0.0.1:8002`  ")
    lines.append(f"**OpenAPI**: `/openapi.json` · **Swagger UI**: `/docs` · **ReDoc**: `/redoc`\n")
    if description:
        lines.append(f"> {description}\n")

    # 总览
    lines.append("## 接口总览\n")
    overview_rows = []
    for tag in sorted(grouped.keys()):
        for method, path, op in grouped[tag]:
            overview_rows.append([tag, f"`{method}`", f"`{path}`", op.get("summary") or ""])
    lines.append(render_table(["分组", "方法", "路径", "简介"], overview_rows))
    lines.append("")

    # 公共枚举
    lines.append("## 公共枚举\n")
    lines.append("### ProcIdEnum（处理方法）\n")
    lines.append(render_table(["value", "display_name"], [
        ["67", "补码"], ["68", "双精度"], ["69", "曲线"], ["70", "浮点"],
        ["77", "描述"], ["82", "直读"], ["84", "温度"], ["87", "外挂处理"],
        ["88", "补码曲线"],
    ]))
    lines.append("")

    lines.append("### ParamTypeEnum（参数类型）\n")
    lines.append(render_table(
        ["值", "含义"],
        [
            ["数值类", "可量化的连续/离散数值"],
            ["状态类（二元状态）", "只取两种状态，proc_desc 为空或只含 1 个 '|' 分隔项"],
            ["状态类（多元状态）", "proc_desc 含多个 '|' 分隔项的状态"],
            ["状态类（健康状态）", "proc_desc 中包含至少 2 个健康/正常/异常等关键词"],
            ["状态类（无描述状态）", "状态/标志/结果等关键词命中但无 proc_desc"],
            ["内存类", "参数名含 内存"],
            ["时间类", "直读且参数名含 时间/秒值/计时 等关键词"],
            ["计数类（常规计数）", "直读且参数名含 计数/次数 等关键词，不含坏/错 等错误关键词"],
            ["计数类（错误计数）", "直读且参数名同时含 计数 与 坏/错/异常 等错误关键词"],
            ["系统类", "参数名含 版本/地址/指针/软件/事件 等关键词"],
            ["无用类", "参数名含 预留/备用/保留"],
        ],
    ))
    lines.append("")

    lines.append("### AnomalyDetectionAlgorithmEnum（异常检测算法）\n")
    lines.append(render_table(
        ["枚举值", "适用场景"],
        [
            ["3-sigma", "数据近似正态分布（p>0.05 且 |skewness|<0.5）"],
            ["iqr", "分布未知或轻度偏斜；数据量不足时默认使用"],
            ["mad", "数据偏态明显（|skewness|>=0.5）"],
        ],
    ))
    lines.append("")

    # 字段定义区
    lines.append("## 数据模型\n")
    lines.append("### BParam（参数模型）\n")
    lines.append(render_table(
        ["字段", "类型", "必填", "说明"],
        [
            ["id", "integer", "否", "参数主键 ID（用于分类结果的 key）"],
            ["para_code", "string", "否", "参数代号"],
            ["para_name", "string", "否", "参数名称（用于分类关键词匹配）"],
            ["para_len", "integer", "否", "字节长度"],
            ["para_offset", "integer", "否", "字节偏移量"],
            ["para_mask", "string", "否", "参数掩码"],
            ["proc_id", "integer", "否", "处理过程 ID（参考 ProcIdEnum）"],
            ["proc_desc", "string", "否", "处理过程描述（用于状态类子类型判定）"],
            ["update_time", "string(date-time)", "否", "更新时间"],
            ["para_unit", "string", "否", "工程单位"],
            ["satellite_id", "integer", "否", "卫星 ID"],
            ["pkg_id", "integer", "否", "所属包 ID"],
            ["sys_code", "string", "否", "系统代号"],
        ],
    ))
    lines.append("")

    lines.append("### BParamData（参数遥测数据）\n")
    lines.append(render_table(
        ["字段", "类型", "必填", "说明"],
        [
            ["raw_value", "string", "否", "源码值"],
            ["param_value", "number", "否", "工程值（异常检测核心使用）"],
            ["param_value_detail", "string", "否", "工程值带详情：描述类型带详情，非描述类型带符号"],
            ["delay_flag", "boolean", "否", "实时/延时标志（true=延时，false=实时）"],
            ["error_flag", "integer", "否", "异常标识：1-超出门限 2-状态错误 3-随时间变化错误 4-关联判读错误"],
            ["satellite_time", "string(date-time)", "否", "星上时间（yyyy-MM-dd HH:mm:ss.SSS），用于按时间排序"],
            ["corrected_satellite_time", "string(date-time)", "否", "校准后星上时间"],
            ["insert_time", "string(date-time)", "否", "入库时间"],
            ["param_id", "integer", "否", "BParam 表主键 ID（必填，分析按此分组）"],
            ["satellite_id", "integer", "否", "卫星 ID"],
            ["task_id", "integer", "否", "测控/数传任务 ID"],
            ["package_id", "integer", "否", "包 ID"],
            ["param", "BParam", "否", "关联的 BParam 对象（可选）"],
            ["para_name", "string", "否", "参数名（冗余字段）"],
            ["para_code", "string", "否", "参数代号（冗余字段）"],
            ["three_sigma_prediction", "object", "否", "3-Sigma 预测结果（可选）"],
            ["prophet_prediction", "object", "否", "Prophet 预测结果（可选）"],
        ],
    ))
    lines.append("")

    lines.append("### SmartAnomalyDetectionResult（异常检测结果）\n")
    lines.append("接口响应为 `Dict[int, SmartAnomalyDetectionResult]`，key 为 `param_id`。\n")
    lines.append(render_table(
        ["字段", "类型", "必填", "说明"],
        [
            ["recommendation.algorithm", "string(enum)", "是", "推荐的算法：3-sigma / iqr / mad"],
            ["recommendation.is_normal", "boolean", "是", "数据是否被判定为正态分布"],
            ["recommendation.reason", "string", "是", "推荐理由（含数据量、偏度等）"],
            ["normal_range.lower_bound", "number", "是", "正常值下界"],
            ["normal_range.upper_bound", "number", "是", "正常值上界"],
            ["normal_range.algorithm_name", "string(enum)", "是", "用于计算正常范围的算法"],
            ["normal_range.data_points_count", "integer", "是", "参与计算的数据点数量"],
            ["normal_range.additional_info", "object", "否", "算法特定附加信息（mean/std/quantiles/MAD 等）"],
        ],
    ))
    lines.append("")

    # 接口详情
    for tag in sorted(grouped.keys()):
        lines.append(f"## {tag}\n")
        for method, path, op in grouped[tag]:
            lines.append(f"### {method} {path}\n")
            if op.get("summary"):
                lines.append(f"**简介**: {op['summary']}  ")
            if op.get("description"):
                lines.append(f"**说明**: {op['description']}  ")
            if op.get("operationId"):
                lines.append(f"**operationId**: `{op['operationId']}`  ")

            # Query / Header 参数
            params = op.get("parameters") or []
            if params:
                lines.append("")
                lines.append("#### 请求参数\n")
                lines.append(render_table(
                    ["名称", "位置", "类型", "必填", "说明"],
                    build_param_rows(spec, params),
                ))

            # 请求体
            rb = op.get("requestBody")
            if rb:
                lines.append("")
                lines.append("#### 请求体 (Request Body)\n")
                content = rb.get("content", {})
                for ct, media in content.items():
                    sch = media.get("schema") or {}
                    sch_resolved = get_schema(spec, sch)
                    required = rb.get("required", False)
                    lines.append(f"**Content-Type**: `{ct}`  ")
                    lines.append(f"**是否必填**: {'是' if required else '否'}  ")

                    if sch_resolved.get("type") == "array":
                        items = get_schema(spec, sch_resolved.get("items", {})) or {}
                        lines.append(f"**结构**: `List[{short_type(spec, items, wrap_array=False)}]`\n")
                        lines.append("**字段说明（数组元素）**:\n")
                        lines.append(render_table(
                            ["字段", "类型", "必填", "说明"],
                            build_field_rows(spec, items),
                        ))
                    else:
                        lines.append(f"**结构**: `{short_type(spec, sch_resolved)}`\n")
                        lines.append("**字段说明**:\n")
                        lines.append(render_table(
                            ["字段", "类型", "必填", "说明"],
                            build_field_rows(spec, sch_resolved),
                        ))

            # 响应
            responses = op.get("responses") or {}
            if responses:
                lines.append("")
                lines.append("#### 响应\n")
                for code, resp in responses.items():
                    lines.append(f"**HTTP {code}**: {resp.get('description','')}  ")
                    content = resp.get("content", {})
                    for ct, media in content.items():
                        sch = media.get("schema", {})
                        sch_resolved = get_schema(spec, sch)
                        lines.append(f"- Content-Type: `{ct}` · Schema: `{short_type(spec, sch_resolved)}`")
                    lines.append("")

            # 真实请求/响应样例
            if method == "POST" and path in ("/analysis-hub/params/classify", "/analysis-hub/anomaly/analyze"):
                if path == "/analysis-hub/params/classify":
                    sample_payload = [
                        {
                            "id": 1,
                            "para_code": "TEMP_001",
                            "para_name": "蓄电池温度",
                            "para_len": 2,
                            "para_offset": 0,
                            "para_mask": "FFFF",
                            "proc_id": 84,
                            "proc_desc": "",
                            "update_time": "2026-08-04T08:00:00",
                            "para_unit": "℃",
                            "satellite_id": 1,
                            "pkg_id": 1,
                            "sys_code": "EPS",
                        },
                        {
                            "id": 2,
                            "para_code": "STAT_001",
                            "para_name": "太阳翼展开状态",
                            "para_len": 1,
                            "para_offset": 2,
                            "para_mask": "FF",
                            "proc_id": 77,
                            "proc_desc": "展开|未展开",
                            "update_time": "2026-08-04T08:00:00",
                            "para_unit": "",
                            "satellite_id": 1,
                            "pkg_id": 1,
                            "sys_code": "AOCS",
                        },
                        {
                            "id": 3,
                            "para_code": "CNT_001",
                            "para_name": "通信错误计数",
                            "para_len": 2,
                            "para_offset": 4,
                            "para_mask": "FFFF",
                            "proc_id": 82,
                            "proc_desc": "",
                            "update_time": "2026-08-04T08:00:00",
                            "para_unit": "次",
                            "satellite_id": 1,
                            "pkg_id": 1,
                            "sys_code": "COMM",
                        },
                        {
                            "id": 4,
                            "para_code": "MEM_001",
                            "para_name": "内存使用率",
                            "para_len": 1,
                            "para_offset": 6,
                            "para_mask": "FF",
                            "proc_id": 82,
                            "proc_desc": "",
                            "update_time": "2026-08-04T08:00:00",
                            "para_unit": "%",
                            "satellite_id": 1,
                            "pkg_id": 1,
                            "sys_code": "OBC",
                        },
                        {
                            "id": 5,
                            "para_code": "VER_001",
                            "para_name": "软件版本号",
                            "para_len": 4,
                            "para_offset": 8,
                            "para_mask": "FFFFFFFF",
                            "proc_id": 82,
                            "proc_desc": "",
                            "update_time": "2026-08-04T08:00:00",
                            "para_unit": "",
                            "satellite_id": 1,
                            "pkg_id": 1,
                            "sys_code": "OBC",
                        },
                    ]
                else:
                    # 异常检测样例：生成近似正态分布的 60 个数据点
                    import math
                    vals_a = [25.0 + 0.6 * math.sin(i / 5) + 0.1 * (i % 7) for i in range(60)]
                    vals_b = [10.0 + (i * 0.5) + (1 if i % 17 == 0 else 0) for i in range(60)]
                    sample_payload = []
                    for i, v in enumerate(vals_a):
                        sample_payload.append({
                            "param_id": 1,
                            "satellite_id": 1,
                            "param_value": v,
                            "satellite_time": f"2026-08-04T{(i // 60):02d}:{(i % 60):02d}:00.000",
                        })
                    for i, v in enumerate(vals_b):
                        sample_payload.append({
                            "param_id": 2,
                            "satellite_id": 1,
                            "param_value": v,
                            "satellite_time": f"2026-08-04T{(i // 60):02d}:{(i % 60):02d}:00.000",
                        })

                status, body = http_post(path, sample_payload)
                lines.append("#### 真实调用样例\n")
                lines.append(f"**调用**: `POST {BASE_URL}{path}`\n")
                lines.append(render_example("请求", sample_payload))
                if status == 200:
                    try:
                        resp_obj = json.loads(body)
                        lines.append(render_example(f"响应 (HTTP {status})", resp_obj))
                    except json.JSONDecodeError:
                        lines.append(render_example(f"响应 (HTTP {status})", body))
                else:
                    lines.append(f"> 调用失败：HTTP {status} · {body}\n")

            lines.append("")

    md = "\n".join(lines)
    with open(OUTPUT_PATH, "w", encoding="utf-8") as f:
        f.write(md)
    print(f"已生成: {OUTPUT_PATH} ({len(md)} 字符)")


if __name__ == "__main__":
    main()
