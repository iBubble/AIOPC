import { api, getAuthToken } from '@/lib/api';
import { LINE_PREFIX_LANG_MAP } from './types';

export interface ParsedScriptChunk {
  text: string;
  language: string;
  label: string;
}

export interface StitchedAudioSegment {
  label: string;
  startSec: number;
}

export interface StitchedAudioClip {
  text: string;
  start: number;
  end: number;
  label?: string;
}

const LANG_LABEL_LOOKUP: Record<string, string> = {
  zh: '中文',
  en: '英语',
  ja: '日语',
  ko: '韩语',
  yue: '粤语',
  es: '西班牙语',
  fr: '法语',
  de: '德语',
  pt: '葡萄牙语',
  ru: '俄语',
  ar: '阿拉伯语',
  th: '泰语',
};

const CHUNK_CHAR_LIMIT: Record<string, number> = {
  zh: 72,
  yue: 72,
  ja: 70,
  ko: 90,
  th: 150,
  ar: 155,
  ru: 175,
};

function detectLanguageByText(text: string): string {
  if (/[\u0E00-\u0E7F]/.test(text)) return 'th';
  if (/[\u3040-\u30FF]/.test(text)) return 'ja';
  if (/[\uAC00-\uD7AF]/.test(text)) return 'ko';
  if (/[\u4E00-\u9FFF]/.test(text)) return 'zh';
  if (/[\u0400-\u04FF]/i.test(text)) return 'ru';
  if (/[\u0600-\u06FF]/.test(text)) return 'ar';
  return 'en';
}

function findLastIdx(arr: string[], re: RegExp): number {
  for (let i = arr.length - 1; i >= 0; i -= 1) {
    if (re.test(arr[i])) return i;
  }
  return -1;
}

/** 按行标签（中文：... / 英语：...）切分多语种混排文案并做长句标点分块 */
export function parseMultilingualLines(rawScript: string, lockedLang?: string): ParsedScriptChunk[] {
  const cleaned = rawScript.replace(/\\(?=\s*(?:\r?\n|[-•*]|$))/g, '');
  const prefixKeys = Object.keys(LINE_PREFIX_LANG_MAP).join('|');
  const inlineTagRe = new RegExp(`[-•*]?[ \\t]*(${prefixKeys})[ \\t]*[：:]`, 'g');
  const normalized = lockedLang ? cleaned : cleaned.replace(inlineTagRe, '\n$1：');
  const chunks: ParsedScriptChunk[] = [];
  let currentLang = lockedLang || '';

  for (const rawLine of normalized.split(/\r?\n/)) {
    const m = rawLine.match(/^\s*[-•*]?\s*([\u4e00-\u9fffA-Za-z]+)\s*[：:]\s*/);
    const matchedCode = !lockedLang && m ? LINE_PREFIX_LANG_MAP[m[1].trim()] : undefined;
    if (matchedCode) currentLang = matchedCode;
    const body = (matchedCode && m ? rawLine.slice(m[0].length) : rawLine).trim();
    if (!body) continue;

    const lang = lockedLang || currentLang || detectLanguageByText(body);
    const limit = CHUNK_CHAR_LIMIT[lang] || 200;
    const chars = Array.from(body);
    while (chars.length > 0) {
      let cut = Math.min(chars.length, limit);
      if (cut < chars.length) {
        const slice = chars.slice(0, cut);
        const sentIdx = findLastIdx(slice, /[。！？.!?；;]/);
        const commaIdx = findLastIdx(slice, /[，、,\s]/);
        cut = sentIdx >= cut / 3 ? sentIdx + 1 : commaIdx > 0 ? commaIdx + 1 : cut;
      }
      const part = chars.splice(0, cut).join('').trim();
      if (part) {
        chunks.push({ text: part, language: lang, label: LANG_LABEL_LOOKUP[lang] || lang });
      }
    }
  }
  return chunks;
}

function encodeMonoWav(sampleRate: number, samples: Float32Array, filename: string): File {
  const buf = new ArrayBuffer(44 + samples.length * 2);
  const view = new DataView(buf);
  const writeAscii = (offset: number, str: string) => {
    for (let i = 0; i < str.length; i++) view.setUint8(offset + i, str.charCodeAt(i));
  };
  writeAscii(0, 'RIFF');
  view.setUint32(4, buf.byteLength - 8, true);
  writeAscii(8, 'WAVE');
  writeAscii(12, 'fmt ');
  view.setUint32(16, 16, true);
  view.setUint16(20, 1, true);
  view.setUint16(22, 1, true);
  view.setUint32(24, sampleRate, true);
  view.setUint32(28, sampleRate * 2, true);
  view.setUint16(32, 2, true);
  view.setUint16(34, 16, true);
  writeAscii(36, 'data');
  view.setUint32(40, buf.byteLength - 44, true);
  for (let i = 0; i < samples.length; i++) {
    const clamped = Math.max(-1, Math.min(1, samples[i]));
    view.setInt16(44 + i * 2, Math.round(clamped * 32767), true);
  }
  return new File([buf], filename, { type: 'audio/wav' });
}

/** 浏览器 Web AudioContext 按 0.22s 静音间隔拼接多段音频为单条 24kHz WAV */
export async function stitchAudioBlobsToWav(blobs: Blob[], filename = '口播录音.wav', gapSec = 0.22): Promise<File> {
  const AudioCtx = window.AudioContext || (window as unknown as { webkitAudioContext: typeof AudioContext }).webkitAudioContext;
  const ctx = new AudioCtx({ sampleRate: 24000 });
  try {
    const decoded: AudioBuffer[] = [];
    for (const blob of blobs) {
      decoded.push(await ctx.decodeAudioData(await blob.arrayBuffer()));
    }
    const gapSamples = decoded.length > 1 ? Math.round(gapSec * ctx.sampleRate) : 0;
    const totalLen = decoded.reduce((acc, b) => acc + b.length, 0) + Math.max(0, decoded.length - 1) * gapSamples;
    const merged = ctx.createBuffer(1, Math.max(1, totalLen), ctx.sampleRate);
    const channel = merged.getChannelData(0);
    let offset = 0;
    for (const buf of decoded) {
      channel.set(buf.getChannelData(0), offset);
      offset += buf.length + gapSamples;
    }
    return encodeMonoWav(ctx.sampleRate, channel, filename);
  } finally {
    await ctx.close();
  }
}

export async function fetchBlobWithAuth(url: string): Promise<Blob> {
  const headers = new Headers();
  const token = getAuthToken();
  if (token && url.startsWith('/')) headers.set('Authorization', `Bearer ${token}`);
  const resp = await fetch(url, { headers, credentials: 'same-origin' });
  if (!resp.ok) throw new Error(`音频拉取失败（HTTP ${resp.status}）`);
  return resp.blob();
}

export async function synthesizeMultilineWav(opts: {
  script: string;
  lockedLang?: string;
  voiceId: string;
  onProgress?: (msg: string) => void;
}): Promise<{
  file: File;
  previewUrl: string;
  segments: StitchedAudioSegment[];
  clips: StitchedAudioClip[];
  durationSec: number;
}> {
  const chunks = parseMultilingualLines(opts.script, opts.lockedLang);
  if (chunks.length === 0) throw new Error('请输入有效口播文案或语言标签后内容');
  const blobs: Blob[] = [];
  const segments: StitchedAudioSegment[] = [];
  const rawClips: StitchedAudioClip[] = [];
  let cursorSec = 0;
  for (let i = 0; i < chunks.length; i++) {
    const chunk = chunks[i];
    opts.onProgress?.(`正在合成 ${chunk.label}（${i + 1}/${chunks.length}）...`);
    const res = await api.post<{ audio_url?: string; url?: string; duration_sec?: number }>('/api/v1/voices/tts', {
      voice_id: opts.voiceId,
      text: chunk.text,
      language: chunk.language,
      dialect: 'standard',
      auto_translate: true,
    });
    const audioUrl = res.audio_url || res.url;
    if (!audioUrl) throw new Error(`${chunk.label} 第 ${i + 1} 段合成未返回音频`);
    const blob = await fetchBlobWithAuth(audioUrl);
    blobs.push(blob);
    if (segments.length === 0 || segments[segments.length - 1].label !== chunk.label) {
      segments.push({ label: chunk.label, startSec: cursorSec });
    }
    const probed = await probeMediaDurationSec(blob);
    const dur = probed > 0 ? probed : typeof res.duration_sec === 'number' && res.duration_sec > 0 ? res.duration_sec : 2.5;
    rawClips.push({
      text: chunk.text,
      start: Number(cursorSec.toFixed(3)),
      end: Number((cursorSec + dur).toFixed(3)),
      label: chunk.label,
    });
    cursorSec += dur + 0.22;
  }
  const wavFile = await stitchAudioBlobsToWav(blobs, '口播录音.wav', 0.22);
  const realDurationSec = await probeMediaDurationSec(wavFile);
  const finalDur = realDurationSec > 0 ? realDurationSec : cursorSec;
  // 按实测成片总时长等比校准各分段边界，供台词智能编排精准对齐动作节拍
  const scale = cursorSec > 0 && realDurationSec > 0 ? realDurationSec / cursorSec : 1;
  const clips = rawClips.map((c) => ({
    ...c,
    start: Number((c.start * scale).toFixed(3)),
    end: Number((c.end * scale).toFixed(3)),
  }));
  return { file: wavFile, previewUrl: URL.createObjectURL(wavFile), segments, clips, durationSec: finalDur };
}

export function probeMediaDurationSec(file: Blob): Promise<number> {
  return new Promise((resolve) => {
    const url = URL.createObjectURL(file);
    const audio = document.createElement('audio');
    const finish = (sec: number) => {
      URL.revokeObjectURL(url);
      audio.removeAttribute('src');
      resolve(Number.isFinite(sec) && sec > 0 ? sec : 0);
    };
    audio.preload = 'metadata';
    audio.onloadedmetadata = () => finish(audio.duration);
    audio.onerror = () => finish(0);
    audio.src = url;
  });
}
