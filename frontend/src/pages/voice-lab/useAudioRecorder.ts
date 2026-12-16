import { useCallback, useEffect, useRef, useState } from 'react';

export interface AudioRecorderResult {
  recording: boolean;
  elapsedSec: number;
  audioFile: File | null;
  previewUrl: string;
  durationSec: number | null;
  error: string;
  start: () => Promise<void>;
  stop: () => void;
  setExternalFile: (file: File) => Promise<void>;
  clear: () => void;
}

/** 探测本地音频文件精确时长（秒） */
export async function probeAudioDuration(file: Blob): Promise<number | null> {
  return new Promise((resolve) => {
    const url = URL.createObjectURL(file);
    const audio = new Audio();
    audio.preload = 'metadata';
    audio.onloadedmetadata = () => {
      const d = audio.duration;
      URL.revokeObjectURL(url);
      resolve(Number.isFinite(d) && d > 0 ? Math.round(d * 10) / 10 : null);
    };
    audio.onerror = () => {
      URL.revokeObjectURL(url);
      resolve(null);
    };
    audio.src = url;
  });
}

/** 通用浏览器麦克风录音 + 音频文件时长检测 Hook（供声音克隆与 STT 复用） */
export function useAudioRecorder(defaultFileName = 'recording.webm'): AudioRecorderResult {
  const [recording, setRecording] = useState(false);
  const [elapsedSec, setElapsedSec] = useState(0);
  const [audioFile, setAudioFile] = useState<File | null>(null);
  const [previewUrl, setPreviewUrl] = useState('');
  const [durationSec, setDurationSec] = useState<number | null>(null);
  const [error, setError] = useState('');

  const recorderRef = useRef<MediaRecorder | null>(null);
  const streamRef = useRef<MediaStream | null>(null);
  const chunksRef = useRef<BlobPart[]>([]);
  const startedAtRef = useRef<number>(0);

  useEffect(() => {
    if (!recording) return undefined;
    const timer = window.setInterval(() => {
      setElapsedSec(Math.round(((Date.now() - startedAtRef.current) / 1000) * 10) / 10);
    }, 100);
    return () => window.clearInterval(timer);
  }, [recording]);

  useEffect(() => {
    return () => {
      streamRef.current?.getTracks().forEach((t) => t.stop());
      if (previewUrl) URL.revokeObjectURL(previewUrl);
    };
  }, [previewUrl]);

  const replaceAudio = useCallback(async (file: File, fallbackDur?: number) => {
    setPreviewUrl((old) => {
      if (old) URL.revokeObjectURL(old);
      return URL.createObjectURL(file);
    });
    setAudioFile(file);
    setError('');
    const detected = await probeAudioDuration(file);
    setDurationSec(detected ?? fallbackDur ?? null);
  }, []);

  const start = useCallback(async () => {
    if (recording) return;
    if (!navigator.mediaDevices?.getUserMedia || typeof MediaRecorder === 'undefined') {
      setError('当前浏览器不支持麦克风录制，请改为上传音频文件');
      return;
    }
    setError('');
    try {
      const stream = await navigator.mediaDevices.getUserMedia({ audio: true });
      streamRef.current = stream;
      chunksRef.current = [];
      const rec = new MediaRecorder(stream);
      recorderRef.current = rec;
      startedAtRef.current = Date.now();
      setElapsedSec(0);

      rec.ondataavailable = (ev) => {
        if (ev.data.size > 0) chunksRef.current.push(ev.data);
      };
      rec.onstop = () => {
        const dur = Math.round(((Date.now() - startedAtRef.current) / 1000) * 10) / 10;
        stream.getTracks().forEach((t) => t.stop());
        streamRef.current = null;
        setRecording(false);
        const blob = new Blob(chunksRef.current, { type: rec.mimeType || 'audio/webm' });
        if (blob.size > 0) {
          const recordedFile = new File([blob], defaultFileName, { type: blob.type });
          void replaceAudio(recordedFile, dur);
        }
      };

      rec.start();
      setRecording(true);
    } catch {
      setError('无法访问麦克风，请检查浏览器权限或改用音频上传');
    }
  }, [defaultFileName, recording, replaceAudio]);

  const stop = useCallback(() => {
    const rec = recorderRef.current;
    if (rec && rec.state !== 'inactive') rec.stop();
  }, []);

  const clear = useCallback(() => {
    setAudioFile(null);
    setDurationSec(null);
    setElapsedSec(0);
    setError('');
    setPreviewUrl((old) => {
      if (old) URL.revokeObjectURL(old);
      return '';
    });
  }, []);

  return {
    recording,
    elapsedSec,
    audioFile,
    previewUrl,
    durationSec,
    error,
    start,
    stop,
    setExternalFile: replaceAudio,
    clear,
  };
}
