/**
 * 按《每日判读总结报告模板》结构导出 DOCX
 */
import {
  AlignmentType,
  BorderStyle,
  Document,
  HeadingLevel,
  Packer,
  Paragraph,
  Table,
  TableCell,
  TableRow,
  TextRun,
  WidthType,
  type TableRow as DocxTableRow,
} from 'docx';
import dayjs from 'dayjs';
import { formatRuleContent } from './ruleFormat';
import { formatReportWindow } from './reportWindow';
import type { ParamRuleItem } from './types';
import type { ReportConfig, ReportRun, ReportRunItem, ReportRunVersionItem } from './types';

export interface ExportDocxInput {
  run: ReportRun;
  items: ReportRunItem[];
  versionItems: ReportRunVersionItem[];
  config?: ReportConfig | null;
  /** 页面可编辑结论，传入则覆盖自动生成文案 */
  conclusion?: string;
}

const THIN_BORDER = {
  style: BorderStyle.SINGLE,
  size: 4,
  color: '000000',
};

const TABLE_BORDERS = {
  top: THIN_BORDER,
  bottom: THIN_BORDER,
  left: THIN_BORDER,
  right: THIN_BORDER,
  insideHorizontal: THIN_BORDER,
  insideVertical: THIN_BORDER,
};

function text(content: string, opts?: { bold?: boolean; size?: number }) {
  return new TextRun({
    text: content,
    bold: opts?.bold,
    size: opts?.size ?? 21, // 10.5pt
    font: '宋体',
  });
}

function p(content: string, opts?: { bold?: boolean; heading?: (typeof HeadingLevel)[keyof typeof HeadingLevel]; center?: boolean }) {
  return new Paragraph({
    heading: opts?.heading,
    alignment: opts?.center ? AlignmentType.CENTER : AlignmentType.LEFT,
    spacing: { after: 120 },
    children: [text(content, { bold: opts?.bold, size: opts?.heading ? 24 : 21 })],
  });
}

function listItem(content: string) {
  return new Paragraph({
    spacing: { after: 80 },
    indent: { left: 210 },
    children: [text(content)],
  });
}

function cell(content: string, opts?: { bold?: boolean; width?: number }) {
  return new TableCell({
    width: opts?.width ? { size: opts.width, type: WidthType.DXA } : undefined,
    borders: {
      top: THIN_BORDER,
      bottom: THIN_BORDER,
      left: THIN_BORDER,
      right: THIN_BORDER,
    },
    children: [
      new Paragraph({
        children: [text(content, { bold: opts?.bold, size: 18 })],
      }),
    ],
  });
}

function headerRow(labels: string[], widths: number[]) {
  return new TableRow({
    children: labels.map((label, i) => cell(label, { bold: true, width: widths[i] })),
  });
}

function dataRow(values: string[], widths: number[]) {
  return new TableRow({
    children: values.map((v, i) => cell(v || '', { width: widths[i] })),
  });
}

function makeTable(headers: string[], rows: string[][], widths: number[]) {
  const tableRows: DocxTableRow[] = [headerRow(headers, widths)];
  if (rows.length === 0) {
    tableRows.push(dataRow(headers.map(() => ''), widths));
  } else {
    rows.forEach((r) => tableRows.push(dataRow(r, widths)));
  }
  return new Table({
    width: { size: widths.reduce((a, b) => a + b, 0), type: WidthType.DXA },
    columnWidths: widths,
    rows: tableRows,
    borders: TABLE_BORDERS,
  });
}

function paraDisplayName(item: ReportRunItem): string {
  if (!item.paraName) return item.paraCode;
  return item.paraUnit ? `${item.paraName}（${item.paraUnit}）` : item.paraName;
}

function buildConclusion(input: {
  satelliteName: string;
  cmdFail: number;
  failCmdNames: string[];
  paramTotal: number;
  paramNormal: number;
  paramAbnormal: number;
}): string {
  const sat = input.satelliteName || '卫星';
  const rate =
    input.paramTotal > 0 ? Math.round((input.paramNormal / input.paramTotal) * 1000) / 10 : 100;
  if (input.cmdFail === 0 && input.paramAbnormal === 0) {
    return `${sat}关联判读异常 0 条，指令关联判读正确率 100%，重要参数监视结果 100% 正常。`;
  }
  const failNames = input.failCmdNames.slice(0, 5).join('、');
  const failPart =
    input.cmdFail > 0
      ? `关联判读异常 ${input.cmdFail} 条${failNames ? `（${failNames}${input.failCmdNames.length > 5 ? '等' : ''}）` : ''}`
      : '关联判读异常 0 条';
  const abnormalHint =
    input.paramAbnormal > 0 ? `，其中 ${input.paramAbnormal} 项参数超过正常范围` : '';
  return `${sat}${failPart}；重要参数监视结果 ${rate}% 正常${abnormalHint}。`;
}

/** 生成并触发浏览器下载 DOCX */
export async function exportDailyReportDocx(input: ExportDocxInput): Promise<void> {
  const { run, items, versionItems, config, conclusion: conclusionOverride } = input;

  const failedItems = items.filter((it) => !it.passed && it.cmdCode);
  const paramNormal = items.filter((it) => it.passed).length;
  const paramAbnormal = items.length - paramNormal;
  const failCmdNames = Array.from(
    new Set(failedItems.map((it) => it.cmdName || it.cmdCode).filter(Boolean)),
  );

  const failRows = failedItems.map((it, idx) => [
    String(idx + 1),
    it.cmdCode || '-',
    it.cmdName || '-',
    it.eventTime
      ? dayjs(it.eventTime).isValid()
        ? dayjs(it.eventTime).format('YYYY年M月D日 HH:mm:ss')
        : it.eventTime
      : '-',
    it.message || '-',
  ]);

  const versionRows = versionItems.map((it, idx) => [
    String(idx + 1),
    it.softwareName || it.paraName || it.paraCode || '-',
    it.softwareCategory || 'CPU软件',
    it.actualValue || '无遥测',
    it.eventTime && dayjs(it.eventTime).isValid()
      ? dayjs(it.eventTime).format('YYYY年M月D日 HH:mm:ss')
      : '-',
  ]);

  const paramRows = items.map((it, idx) => [
    String(idx + 1),
    it.paraCode || '-',
    paraDisplayName(it),
    formatRuleContent(it as unknown as ParamRuleItem),
    it.actualValue || '-',
    it.passed ? '正常' : '异常',
    it.remark || '',
  ]);

  const title = `${run.satelliteName || run.configName || '卫星'}每日数据判读总结报告`;
  const testers = config?.owner || '-';
  const periodDays = config?.periodDays;
  const testStage =
    periodDays && periodDays > 0
      ? `每日判读（周期 ${periodDays} 天）`
      : run.configName || '每日判读';
  const workstation = run.satelliteName || '-';
  const testTime = formatReportWindow(run.startedAt, periodDays, 'YYYY年M月D日 HH:mm:ss');
  const conclusion =
    (conclusionOverride && conclusionOverride.trim()) ||
    buildConclusion({
      satelliteName: run.satelliteName || '卫星',
      cmdFail: failedItems.length,
      failCmdNames,
      paramTotal: items.length,
      paramNormal,
      paramAbnormal,
    });

  const children = [
    p(title, { bold: true, center: true }),
    p('基本情况', { heading: HeadingLevel.HEADING_2, bold: true }),
    listItem(`测试阶段：${testStage}；`),
    listItem(`测试人员：${testers}；`),
    listItem(`测试工位：${workstation}`),
    listItem(`测试时间：${testTime}`),
    p('测试内容', { heading: HeadingLevel.HEADING_2, bold: true }),
    listItem('（测试内容可由测试人员在导出后手工补充。）'),
    listItem(
      `本次自动判读：配置「${run.configName}」，勾选规则 ${run.enabledRules} / ${run.totalRules} 条；状态：${
        run.status === 'success' ? '已完成' : run.status === 'failed' ? '异常' : '进行中'
      }。`,
    ),
    ...(run.message
      ? [
          listItem(
            `运行摘要：${run.message
              .replace(/成功\s*(\d+)\s*条，失败\s*(\d+)\s*条/g, '正常 $1 条，异常 $2 条')
              .replace(/关联判读失败/g, '关联判读异常')
              .replace(/判读未通过/g, '判读异常')}`,
          ),
        ]
      : []),
    p('执行情况', { heading: HeadingLevel.HEADING_2, bold: true }),
    listItem(
      `指令关联判读统计：关联异常 ${failedItems.length} 条；重要参数监视正常 ${paramNormal} 条、异常 ${paramAbnormal} 条。`,
    ),
    listItem('指令关联判读异常结果详情：'),
    makeTable(
      ['序号', '指令代号', '指令名称', '异常时间', '异常原因'],
      failRows,
      [700, 1400, 1800, 2200, 3900],
    ),
    new Paragraph({ spacing: { after: 120 }, children: [] }),
    p('星上软件版本统计', { heading: HeadingLevel.HEADING_2, bold: true }),
    makeTable(
      ['序号', '软件名称', '软件类别', '版本号', '出现时间'],
      versionRows,
      [600, 2800, 1400, 1800, 2400],
    ),
    new Paragraph({ spacing: { after: 120 }, children: [] }),
    p('重要参数监视结果', { heading: HeadingLevel.HEADING_2, bold: true }),
    makeTable(
      ['序号', '参数代号', '参数名称', '正常范围', '实测范围', '状态', '备注'],
      paramRows,
      [600, 1200, 2200, 1600, 1600, 1000, 1800],
    ),
    new Paragraph({ spacing: { after: 120 }, children: [] }),
    p('测试异常情况及处理', { heading: HeadingLevel.HEADING_1, bold: true }),
    listItem('（测试人员手工填写当日测试异常概况及相关处理。）'),
    ...(paramAbnormal > 0 || failedItems.length > 0
      ? [
          listItem(
            `系统汇总：参数异常 ${paramAbnormal} 项，指令关联判读异常 ${failedItems.length} 条。详情见上文表格。`,
          ),
        ]
      : [listItem('系统汇总：本次运行未发现参数异常或指令关联判读异常。')]),
    p('测试结论', { heading: HeadingLevel.HEADING_1, bold: true }),
    p(conclusion),
  ];

  const doc = new Document({
    styles: {
      default: {
        document: {
          run: { font: '宋体', size: 21 },
        },
      },
    },
    sections: [
      {
        properties: {
          page: {
            margin: { top: 720, right: 720, bottom: 720, left: 720 },
          },
        },
        children,
      },
    ],
  });

  const blob = await Packer.toBlob(doc);
  const datePart = run.startedAt ? dayjs(run.startedAt).format('YYYYMMDD') : dayjs().format('YYYYMMDD');
  const safeName = (run.satelliteName || run.configName || 'report').replace(/[\\/:*?"<>|]/g, '_');
  const filename = `${safeName}_每日判读总结报告_${datePart}.docx`;

  const url = URL.createObjectURL(blob);
  const a = document.createElement('a');
  a.href = url;
  a.download = filename;
  document.body.appendChild(a);
  a.click();
  document.body.removeChild(a);
  URL.revokeObjectURL(url);
}
