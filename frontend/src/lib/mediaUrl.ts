/**
 * 将后端图片 URL 转为带 ?thumb=1 的轻量缩略图地址（≤480px JPEG 缓存），
 * 仅作用于列表/画廊/卡片缩略图；弹窗高清预览与原图下载必须继续使用原 URL。
 * 对 .svg、blob:、data: 及外部域名原样透传不改写。
 */
export function toThumbnailUrl(url?: string | null): string {
  if (!url) return '';
  const trimmed = url.trim();
  if (!trimmed) return '';
  if (trimmed.startsWith('blob:') || trimmed.startsWith('data:')) return trimmed;

  const lowerPath = trimmed.split('?')[0].split('#')[0].toLowerCase();
  if (lowerPath.endsWith('.svg')) return trimmed;
  if (/[?&]thumb=/.test(trimmed)) return trimmed;

  const isAssetDownload =
    /^\/api\/v1\/assets\/[^/]+\/download$/i.test(lowerPath);
  const isStaticRaster =
    (lowerPath.startsWith('/output/') || lowerPath.startsWith('/api/v1/static/output/')) &&
    /\.(png|jpe?g|webp)$/i.test(lowerPath);

  if (!isAssetDownload && !isStaticRaster) return trimmed;

  const sep = trimmed.includes('?') ? '&' : '?';
  if (isAssetDownload && !/[?&]inline=/.test(trimmed)) {
    return `${trimmed}${sep}inline=1&thumb=1`;
  }
  return `${trimmed}${sep}thumb=1`;
}

/** 安全释放前端临时创建的 blob: 对象 URL，防止反复生成导致内存泄漏 */
export function revokeBlobUrl(url?: string | null): void {
  if (typeof url === 'string' && url.startsWith('blob:')) {
    try {
      URL.revokeObjectURL(url);
    } catch {
      // ignore
    }
  }
}
