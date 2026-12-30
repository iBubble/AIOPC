import { ApiError, getAuthToken, notifyPointsChanged, notifyPointsInsufficient } from '@/lib/api';

export interface AudioActionResult {
  url: string;
  isBlobUrl: boolean;
  raw?: Record<string, unknown>;
}

/** 提取 JSON 响应体中的音频地址或 Base64 音频 */
export function extractAudioUrlFromJson(data: Record<string, unknown>): string {
  const direct = data.audio_url ?? data.output_url ?? data.url ?? data.sample_url ?? data.preview_url;
  if (typeof direct === 'string' && direct) return direct;
  const assetId = data.asset_id ?? data.output_asset_id ?? data.audio_asset_id;
  if (typeof assetId === 'string' && assetId) {
    return `/api/v1/assets/${encodeURIComponent(assetId)}/download`;
  }
  const b64 = data.audio_b64 ?? data.audio_base64;
  if (typeof b64 === 'string' && b64) {
    const mime = typeof data.mime_type === 'string' ? data.mime_type : 'audio/mpeg';
    return b64.startsWith('data:') ? b64 : `data:${mime};base64,${b64}`;
  }
  return '';
}

/**
 * 兼容调用返回 JSON 信封或音频二进制流（audio/* / application/octet-stream）的语音合成与变声接口
 */
export async function postAudioEndpoint(
  path: string,
  payload: FormData | Record<string, unknown>,
): Promise<AudioActionResult> {
  const headers = new Headers();
  const token = getAuthToken();
  if (token) headers.set('Authorization', `Bearer ${token}`);

  let body: BodyInit;
  if (payload instanceof FormData) {
    body = payload;
  } else {
    headers.set('Content-Type', 'application/json');
    body = JSON.stringify(payload);
  }

  const resp = await fetch(path, { method: 'POST', headers, body });
  const contentType = resp.headers.get('content-type') || '';

  if (contentType.includes('application/json')) {
    const envelope = (await resp.json()) as {
      code?: number;
      data?: Record<string, unknown>;
      message?: string;
    };
    if (!resp.ok || (typeof envelope.code === 'number' && envelope.code !== 0)) {
      if (envelope.code === 40201 || resp.status === 402) {
        const d = envelope.data ?? {};
        notifyPointsInsufficient({
          message: envelope.message || '当前账号积分不足，请先充值或兑换会员卡密',
          required_points: typeof d.required_points === 'number' ? d.required_points : undefined,
          current_balance: typeof d.current_balance === 'number' ? d.current_balance : undefined,
          shortfall: typeof d.shortfall === 'number' ? d.shortfall : undefined,
          pricing_key: typeof d.pricing_key === 'string' ? d.pricing_key : undefined,
          quantity: typeof d.quantity === 'number' ? d.quantity : undefined,
        });
      }
      throw new ApiError(envelope.message || `请求失败（HTTP ${resp.status}）`, envelope.code ?? resp.status, resp.status);
    }
    const data = envelope.data ?? (envelope as unknown as Record<string, unknown>);
    const url = extractAudioUrlFromJson(data);
    notifyPointsChanged();
    return { url, isBlobUrl: false, raw: data };
  }

  if (!resp.ok) {
    throw new ApiError(`音频服务返回异常（HTTP ${resp.status}）`, resp.status, resp.status);
  }

  const blob = await resp.blob();
  notifyPointsChanged();
  return { url: URL.createObjectURL(blob), isBlobUrl: true };
}
