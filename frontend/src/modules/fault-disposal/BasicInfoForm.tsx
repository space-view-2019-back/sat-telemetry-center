/**
 * 故障基础信息表单（BasicInfoForm.tsx）
 *
 * 移植参考产物左栏「故障基础信息」区块：下拉预设 + 手动补充的组合字段，
 * 故障编号按「故障类型 + 三位流水号」自动生成。
 * 样式直接复用 styles.ts 注入的 GLOBAL_CSS（.section-title / .form-row / .inline …）。
 */

import React from 'react';
import type { FaultType } from './types';
import { useFaultDisposal } from './FaultDisposalContext';

const FAULT_TYPE_OPTIONS: { value: FaultType; label: string }[] = [
  { value: 'E', label: '紧急处置故障（E）' },
  { value: 'G', label: '一般处置故障（G）' },
];

const FAULT_LEVEL_OPTIONS = ['Ⅰ级', 'Ⅱ级', 'Ⅲ级', 'Ⅳ级'];
const SUBSYSTEM_OPTIONS = [
  '综合电子分系统',
  '测控分系统',
  '电源分系统',
  '热控分系统',
  '姿轨控分系统',
];
const HANDLING_OPTIONS = ['自动处置', '人工确认后处置', '人工处置'];
const USED_BEFORE_OPTIONS = ['否', '是', '未知'];
const PERIOD_OPTIONS = ['全时段', '在轨运行段', '入境前后', '任务执行期间'];
const PROCEDURE_OPTIONS = ['标准处置程序', '应急处置程序', '专项处置程序'];

/** 下拉预设 + 手动补充（等价 HTML 的 select + input + getCombined）。 */
const ComboField: React.FC<{
  options: string[];
  value: string;
  onChange: (value: string) => void;
  placeholder: string;
}> = ({ options, value, onChange, placeholder }) => {
  const isPreset = options.includes(value);
  return (
    <div className="inline">
      <select value={isPreset ? value : ''} onChange={(e) => onChange(e.target.value)}>
        {!isPreset && <option value="">— 选择 / 手动补充 —</option>}
        {options.map((opt) => (
          <option key={opt} value={opt}>
            {opt}
          </option>
        ))}
      </select>
      <input
        placeholder={placeholder}
        value={isPreset ? '' : value}
        onChange={(e) => onChange(e.target.value)}
      />
    </div>
  );
};

const BasicInfoForm: React.FC = () => {
  const { fault, updateFault, setFaultType, setFaultSeq } = useFaultDisposal();

  return (
    <>
      <div className="section-title">
        <h2>故障基础信息</h2>
        <span className="badge">自动同步</span>
      </div>
      <p className="hint">故障编号根据“故障类型 + 三位流水号”自动生成；下拉项均支持手动补充。</p>

      <div className="form-row">
        <label htmlFor="faultType">故障类型</label>
        <select
          id="faultType"
          value={fault.faultType}
          onChange={(e) => setFaultType(e.target.value as FaultType)}
        >
          {FAULT_TYPE_OPTIONS.map((opt) => (
            <option key={opt.value} value={opt.value}>
              {opt.label}
            </option>
          ))}
        </select>
      </div>

      <div className="form-row">
        <label htmlFor="faultSeq">流水号</label>
        <input
          id="faultSeq"
          type="number"
          min={1}
          max={999}
          value={fault.faultSeq}
          onChange={(e) => setFaultSeq(e.target.value)}
        />
      </div>

      <div className="form-row">
        <label htmlFor="faultNo">故障编号</label>
        <input id="faultNo" className="readonly" readOnly value={fault.faultNo} />
      </div>

      <div className="form-row">
        <label htmlFor="faultName">故障名称</label>
        <input
          id="faultName"
          placeholder="请输入故障名称"
          value={fault.faultName}
          onChange={(e) => updateFault({ faultName: e.target.value })}
        />
      </div>

      <div className="form-row">
        <label>故障等级</label>
        <ComboField
          options={FAULT_LEVEL_OPTIONS}
          value={fault.faultLevel}
          onChange={(v) => updateFault({ faultLevel: v })}
          placeholder="手动输入"
        />
      </div>

      <div className="form-row">
        <label>责任分系统</label>
        <ComboField
          options={SUBSYSTEM_OPTIONS}
          value={fault.subSystem}
          onChange={(v) => updateFault({ subSystem: v })}
          placeholder="手动输入"
        />
      </div>

      <div className="form-row">
        <label htmlFor="relatedSubsystem">相关分系统</label>
        <input
          id="relatedSubsystem"
          placeholder="请输入相关分系统"
          value={fault.relatedSubSystem}
          onChange={(e) => updateFault({ relatedSubSystem: e.target.value })}
        />
      </div>

      <div className="form-row">
        <label>处理方式</label>
        <ComboField
          options={HANDLING_OPTIONS}
          value={fault.handlingMethod}
          onChange={(v) => updateFault({ handlingMethod: v })}
          placeholder="手动输入"
        />
      </div>

      <div className="form-row">
        <label htmlFor="usedBefore">是否发生使用过</label>
        <select
          id="usedBefore"
          value={fault.usedBefore}
          onChange={(e) => updateFault({ usedBefore: e.target.value })}
        >
          {USED_BEFORE_OPTIONS.map((opt) => (
            <option key={opt} value={opt}>
              {opt}
            </option>
          ))}
        </select>
      </div>

      <div className="form-row">
        <label>发生时段</label>
        <ComboField
          options={PERIOD_OPTIONS}
          value={fault.occurPhase}
          onChange={(v) => updateFault({ occurPhase: v })}
          placeholder="手动输入"
        />
      </div>

      <div className="form-row">
        <label>处理程序</label>
        <ComboField
          options={PROCEDURE_OPTIONS}
          value={fault.handlingProcedure}
          onChange={(v) => updateFault({ handlingProcedure: v })}
          placeholder="手动输入"
        />
      </div>

      <div className="form-row">
        <label htmlFor="handlingRequirements">处理要求与注意事项</label>
        <textarea
          id="handlingRequirements"
          placeholder="请输入处置前提、通道要求、操作注意事项等"
          value={fault.handlingRequirements}
          onChange={(e) => updateFault({ handlingRequirements: e.target.value })}
        />
      </div>

      <div className="form-row">
        <label htmlFor="riskAnalysis">风险分析说明</label>
        <textarea
          id="riskAnalysis"
          placeholder="请输入处置风险、次生影响及规避措施"
          value={fault.riskAnalysis}
          onChange={(e) => updateFault({ riskAnalysis: e.target.value })}
        />
      </div>
    </>
  );
};

export default BasicInfoForm;
