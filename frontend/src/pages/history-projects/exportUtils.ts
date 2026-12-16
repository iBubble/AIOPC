import { getAuthToken } from '@/lib/api';
import { formatDateTime, formatDuration, REPORT_TYPE_META, type HistoryReportItem } from './types';

/** 将一条或多条历史报告格式化为可读性良好的记忆 Markdown */
export function buildReportMarkdown(reports: HistoryReportItem[]): string {
  const lines: string[] = [
    '# AI-OPC 历史项目记忆导出',
    '',
    `> 导出时间：${new Date().toLocaleString('zh-CN', { hour12: false })} · 共 ${reports.length} 条记录`,
    '',
  ];

  reports.forEach((rpt, idx) => {
    const typeLabel = REPORT_TYPE_META[rpt.report_type]?.label || rpt.report_type;
    lines.push(`## ${idx + 1}. ${rpt.title}`);
    lines.push('');
    lines.push(`- **ID**：\`${rpt.id}\``);
    lines.push(`- **类型**：${typeLabel}`);
    lines.push(`- **时长 / 分辨率**：${formatDuration(rpt.duration_sec)} / ${rpt.resolution || '--'}`);
    lines.push(`- **创建时间**：${formatDateTime(rpt.created_at)}`);
    if (rpt.summary) {
      lines.push(`- **摘要**：${rpt.summary}`);
    }
    lines.push('');

    const payload = rpt.report_payload;
    if (payload?.director_thinking) {
      lines.push('### 导演思维');
      Object.entries(payload.director_thinking).forEach(([k, v]) => {
        if (v !== undefined && v !== null && String(v).trim() !== '') {
          lines.push(`- **${k}**：${typeof v === 'string' ? v : JSON.stringify(v)}`);
        }
      });
      lines.push('');
    }

    if (payload?.character_bible && payload.character_bible.length > 0) {
      lines.push('### 角色圣经');
      payload.character_bible.forEach((c) => {
        lines.push(`- **${c.name}**（${c.role || '角色'}）：${c.appearance || ''}`);
        if (c.front_prompt) lines.push(`  - 正面：${c.front_prompt}`);
        if (c.side_prompt) lines.push(`  - 侧面：${c.side_prompt}`);
        if (c.back_prompt) lines.push(`  - 背面：${c.back_prompt}`);
      });
      lines.push('');
    }

    if (payload?.storyboard && payload.storyboard.length > 0) {
      lines.push('### 分镜明细');
      payload.storyboard.forEach((s, sIdx) => {
        lines.push(
          `${s.shot_no ?? sIdx + 1}. [${s.time_range || '--'}] **${s.camera || '镜头'}** — ${s.visual || ''}`,
        );
        if (s.dialogue) lines.push(`   - 台词：${s.dialogue}`);
        if (s.prompt_en) lines.push(`   - EN Prompt：\`${s.prompt_en}\``);
      });
      lines.push('');
    }

    if (payload?.analysis_summary) {
      lines.push('### 分析摘要');
      lines.push('```json');
      lines.push(JSON.stringify(payload.analysis_summary, null, 2));
      lines.push('```');
      lines.push('');
    }

    lines.push('---');
    lines.push('');
  });

  return lines.join('\n');
}

/** 生成面向智能体微调/记忆检索的标准 JSONL */
export function buildReportJsonl(reports: HistoryReportItem[]): string {
  return reports
    .map((rpt) =>
      JSON.stringify({
        instruction: `还原并复用历史项目报告：${rpt.title}`,
        input: {
          report_id: rpt.id,
          report_type: rpt.report_type,
          duration_sec: rpt.duration_sec ?? 0,
          resolution: rpt.resolution ?? '',
        },
        output: {
          summary: rpt.summary ?? '',
          report_payload: rpt.report_payload ?? {},
        },
        metadata: {
          ref_id: rpt.ref_id ?? '',
          created_at: rpt.created_at ?? '',
        },
      }),
    )
    .join('\n');
}

export function triggerBlobDownload(blob: Blob, filename: string): void {
  const url = URL.createObjectURL(blob);
  const anchor = document.createElement('a');
  anchor.href = url;
  anchor.download = filename;
  document.body.appendChild(anchor);
  anchor.click();
  anchor.remove();
  window.setTimeout(() => URL.revokeObjectURL(url), 1500);
}

/**
 * 调用后端 GET /api/v1/history/export?format=md|jsonl&ids=... 下载真实 Blob，
 * 当后端不可用或返回非文件内容时自动降级前端合规生成并提示用户。
 */
export async function downloadHistoryExport(
  format: 'md' | 'jsonl',
  ids: string[],
  fallbackReports: HistoryReportItem[],
): Promise<{ fallback: boolean; message: string }> {
  const stamp = new Date().toISOString().slice(0, 10);
  const ext = format === 'md' ? 'md' : 'jsonl';
  const defaultFilename =
    ids.length === 1 ? `opc-memory-${ids[0]}.${ext}` : `opc-history-${stamp}.${ext}`;

  const params = new URLSearchParams({ format });
  if (ids.length > 0) {
    params.set('ids', ids.join(','));
  }

  try {
    const token = getAuthToken();
    const headers = new Headers();
    if (token) headers.set('Authorization', `Bearer ${token}`);

    const resp = await fetch(`/api/v1/history/export?${params.toString()}`, {
      method: 'GET',
      headers,
    });
    const contentType = resp.headers.get('content-type') || '';

    if (resp.ok && !contentType.includes('application/json')) {
      const blob = await resp.blob();
      const cd = resp.headers.get('content-disposition') || '';
      const match = cd.match(/filename\*?=(?:UTF-8'')?"?([^";]+)"?/i);
      const filename = match?.[1] ? decodeURIComponent(match[1]) : defaultFilename;
      triggerBlobDownload(blob, filename);
      return { fallback: false, message: `已从服务端导出 ${filename}` };
    }
  } catch {
    // 服务端离线或网络异常时进入本地回退导出
  }

  const targetReports =
    ids.length > 0 ? fallbackReports.filter((r) => ids.includes(r.id)) : fallbackReports;
  const content =
    format === 'md' ? buildReportMarkdown(targetReports) : buildReportJsonl(targetReports);
  const mime = format === 'md' ? 'text/markdown;charset=utf-8' : 'application/x-ndjson;charset=utf-8';
  triggerBlobDownload(new Blob([content], { type: mime }), defaultFilename);
  return {
    fallback: true,
    message: `服务端导出通道暂未就绪，已使用本地合规生成器导出 ${defaultFilename}`,
  };
}
