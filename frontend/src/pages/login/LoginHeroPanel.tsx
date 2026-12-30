import React from 'react';

interface LoginHeroPanelProps {
  brandName?: string;
}

const FEATURE_GROUPS = [
  '智能中枢',
  '视觉视频工坊',
  '数字人与音频',
  '复刻与运营矩阵',
  '资产与系统',
];

/**
 * 独立登录页左侧视觉区（复刻参考图一的浅紫科技画布排版、无限 TOKEN 霓虹标题与功能矩阵）
 */
export const LoginHeroPanel: React.FC<LoginHeroPanelProps> = ({ brandName }) => {
  const shortBrand = brandName?.includes('OPC') ? 'OPC' : brandName || 'OPC';

  return (
    <div className="relative flex flex-col justify-between py-2 lg:py-6">
      {/* 左上角品牌标识：L 型细折线角 + 圆角靛蓝竖条 + OPC | AI WORKSPACE */}
      <div className="relative inline-flex items-center gap-3.5 pl-3 pt-2.5 self-start">
        <span
          aria-hidden="true"
          className="pointer-events-none absolute left-0 top-0 h-5 w-5 border-l border-t border-[#94A3B8]/60"
        />
        <span className="h-6 w-1.5 rounded-full bg-gradient-to-b from-[#5B6CF9] to-[#4338CA]" />
        <span className="text-[22px] font-black tracking-tight text-[#111827]">{shortBrand}</span>
        <span className="h-5 w-px bg-[#CBD5E1]" />
        <span className="font-mono text-[11px] font-medium tracking-[0.28em] text-[#64748B] uppercase">
          AI WORKSPACE
        </span>
      </div>

      {/* 主视觉核心文案 */}
      <div className="my-10 lg:my-14">
        <h1
          className="select-none bg-gradient-to-r from-[#5A67F2] via-[#4F46E5] to-[#4338CA] bg-clip-text text-[46px] font-black leading-[1.08] tracking-tight text-transparent sm:text-[64px] xl:text-[72px]"
          style={{ filter: 'drop-shadow(0 8px 22px rgba(79, 70, 229, 0.24))' }}
        >
          无限 TOKEN
        </h1>
        <p className="mt-4 text-xl font-extrabold tracking-tight text-[#181B2C] sm:text-[26px] xl:text-[30px]">
          OPC社区软硬件一站式解决方案
        </p>

        {/* 双胶囊特性徽章 */}
        <div className="mt-6 flex flex-wrap items-center gap-3">
          <div className="inline-flex items-center gap-2 rounded-xl border border-[#D8DEFA] bg-white/80 px-3.5 py-1.5 text-sm font-semibold text-[#4F46E5] shadow-[0_4px_14px_rgba(79,70,229,0.08)] backdrop-blur-sm">
            <span className="h-3.5 w-[3px] rounded-full bg-[#4F46E5]" />
            <span>低功耗 · 高算力</span>
          </div>
          <div className="inline-flex items-center gap-2 rounded-xl border border-[#E2E6F5] bg-white/75 px-3.5 py-1.5 text-sm font-semibold text-[#1E293B] shadow-[0_4px_14px_rgba(15,23,42,0.05)] backdrop-blur-sm">
            <span className="h-3.5 w-[3px] rounded-full bg-[#64748B]" />
            <span>软件 + 硬件 · 开箱即用</span>
          </div>
        </div>

        {/* 渐隐紫蓝分割线 + 发光端点圆点 */}
        <div className="relative my-9 flex max-w-[560px] items-center">
          <div className="h-px flex-1 bg-gradient-to-r from-[#5B6CF9]/75 via-[#6366F1]/50 to-[#6366F1]/15" />
          <span className="h-2.5 w-2.5 shrink-0 rounded-full border border-indigo-200 bg-white shadow-[0_0_10px_rgba(99,102,241,0.55)]" />
        </div>

        {/* 主要功能 KEY FEATURES */}
        <div>
          <div className="flex items-center gap-2.5">
            <span className="h-4 w-1 rounded-full bg-[#4F46E5]" />
            <span className="text-[17px] font-extrabold tracking-tight text-[#1E293B]">主要功能</span>
            <span className="font-mono text-[11px] font-medium tracking-[0.26em] text-[#94A3B8] uppercase">
              KEY FEATURES
            </span>
          </div>
          <div className="mt-3.5 flex flex-wrap items-center gap-y-1.5 text-[13px] font-medium text-[#475569] sm:text-sm">
            {FEATURE_GROUPS.map((label, idx) => (
              <React.Fragment key={label}>
                {idx > 0 && <span className="mx-2.5 text-[#CBD5E1]">|</span>}
                <span>{label}</span>
              </React.Fragment>
            ))}
          </div>
        </div>
      </div>

      {/* 左下角页码装饰条：L 型细折角 + 5 段虚线 + 05 / 05 */}
      <div className="relative hidden lg:flex items-center gap-4 pl-3 pb-2.5 self-start">
        <span
          aria-hidden="true"
          className="pointer-events-none absolute left-0 bottom-0 h-5 w-5 border-b border-l border-[#6366F1]/45"
        />
        <div className="flex items-center gap-2.5">
          {[0, 1, 2, 3, 4].map((i) => (
            <span key={i} className="h-[1.5px] w-4 rounded-full bg-[#6366F1]/65" />
          ))}
        </div>
        <span className="font-mono text-[11px] tracking-[0.22em] text-[#94A3B8]">05 / 05</span>
      </div>
    </div>
  );
};
