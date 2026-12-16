import { api, ApiError, getAuthToken } from './api';
import type { MediaAsset, UploadInitResponse } from '@/types/api';

const DEFAULT_CHUNK_SIZE = 10 * 1024 * 1024; // 10MB 固定分片大小
const MAX_CHUNK_RETRIES = 3;

export interface UploadProgress {
  uploadId: string;
  loadedBytes: number;
  totalBytes: number;
  percent: number;
  completedChunks: number;
  totalChunks: number;
}

export interface ChunkUploadOptions {
  file: File;
  category?: string;
  chunkSize?: number;
  signal?: AbortSignal;
  onProgress?: (progress: UploadProgress) => void;
}

function getResumeCacheKey(file: File, category: string): string {
  return `opc-upload:${category}:${file.name}:${file.size}:${file.lastModified}`;
}

function delay(ms: number): Promise<void> {
  return new Promise((resolve) => window.setTimeout(resolve, ms));
}

async function uploadSingleChunk(
  uploadId: string,
  index: number,
  chunk: Blob,
  signal?: AbortSignal,
): Promise<void> {
  const token = getAuthToken();
  const headers = new Headers({
    'Content-Type': 'application/octet-stream',
  });
  if (token) {
    headers.set('Authorization', `Bearer ${token}`);
  }

  let attempt = 0;
  while (attempt <= MAX_CHUNK_RETRIES) {
    if (signal?.aborted) {
      throw new DOMException('上传已取消', 'AbortError');
    }
    try {
      const resp = await fetch(`/api/v1/uploads/${encodeURIComponent(uploadId)}/chunks/${index}`, {
        method: 'PUT',
        headers,
        body: chunk,
        signal,
      });
      if (resp.ok) return;
      throw new ApiError(`分片 #${index} 上传失败（HTTP ${resp.status}）`, resp.status, resp.status);
    } catch (err) {
      if (signal?.aborted) throw err;
      attempt += 1;
      if (attempt > MAX_CHUNK_RETRIES) throw err;
      // 指数退避重试：500ms -> 1000ms -> 2000ms
      await delay(500 * Math.pow(2, attempt - 1));
    }
  }
}

/**
 * 10MB 分片上传 + 断点续传 + 指数退避重试
 * 对接 /api/v1/uploads/init -> /chunks/{index} -> /complete
 */
export async function uploadFileChunked(options: ChunkUploadOptions): Promise<MediaAsset> {
  const { file, category = 'general', chunkSize = DEFAULT_CHUNK_SIZE, signal, onProgress } = options;
  const cacheKey = getResumeCacheKey(file, category);

  // 初始化上传（服务端若支持同一文件指纹会返回已上传分片号列表实现断点续传）
  const cachedUploadId = window.sessionStorage.getItem(cacheKey) || undefined;
  const initRes = await api.post<UploadInitResponse>('/api/v1/uploads/init', {
    filename: file.name,
    size: file.size,
    mime_type: file.type || 'application/octet-stream',
    category,
    chunk_size: chunkSize,
    upload_id: cachedUploadId,
  });

  const activeChunkSize = initRes.chunk_size || chunkSize;
  const totalChunks = initRes.total_chunks || Math.max(1, Math.ceil(file.size / activeChunkSize));
  const uploadedSet = new Set<number>(initRes.uploaded_chunks || []);

  try {
    window.sessionStorage.setItem(cacheKey, initRes.upload_id);
  } catch {
    // 忽略存储配额限制
  }

  let completedChunks = uploadedSet.size;
  let loadedBytes = Math.min(file.size, completedChunks * activeChunkSize);

  const emitProgress = () => {
    const percent = file.size > 0 ? Math.min(100, Math.round((loadedBytes / file.size) * 100)) : 100;
    onProgress?.({
      uploadId: initRes.upload_id,
      loadedBytes,
      totalBytes: file.size,
      percent,
      completedChunks,
      totalChunks,
    });
  };
  emitProgress();

  for (let idx = 0; idx < totalChunks; idx += 1) {
    if (uploadedSet.has(idx)) continue;
    const start = idx * activeChunkSize;
    const end = Math.min(file.size, start + activeChunkSize);
    const slice = file.slice(start, end);

    await uploadSingleChunk(initRes.upload_id, idx, slice, signal);
    completedChunks += 1;
    loadedBytes = Math.min(file.size, loadedBytes + slice.size);
    emitProgress();
  }

  const asset = await api.post<MediaAsset>(
    `/api/v1/uploads/${encodeURIComponent(initRes.upload_id)}/complete`,
    { filename: file.name, category },
  );

  try {
    window.sessionStorage.removeItem(cacheKey);
  } catch {
    // 忽略清理异常
  }

  return asset;
}

/** 小文件直传接口（≤50MB） */
export async function uploadFileDirect(file: File, category = 'general'): Promise<MediaAsset> {
  const form = new FormData();
  form.append('file', file);
  form.append('category', category);
  return api.post<MediaAsset>('/api/v1/uploads/direct', form);
}
