export interface CaretViewportRect {
  left: number;
  top: number;
  bottom: number;
  lineHeight: number;
}

const MIRROR_STYLES = [
  'boxSizing',
  'width',
  'fontFamily',
  'fontSize',
  'fontWeight',
  'fontStyle',
  'fontVariant',
  'letterSpacing',
  'lineHeight',
  'textTransform',
  'textIndent',
  'textRendering',
  'wordSpacing',
  'paddingTop',
  'paddingRight',
  'paddingBottom',
  'paddingLeft',
  'borderTopWidth',
  'borderRightWidth',
  'borderBottomWidth',
  'borderLeftWidth',
  'tabSize',
] as const;

/**
 * 通过镜像测量元素精准计算 textarea 中指定字符索引（如 `@` 位置）相对浏览器视口的坐标
 */
export function measureTextareaCaretViewportRect(
  textarea: HTMLTextAreaElement,
  charIndex: number,
): CaretViewportRect {
  const rect = textarea.getBoundingClientRect();
  const computed = window.getComputedStyle(textarea);
  const mirror = document.createElement('div');
  const style = mirror.style;

  style.position = 'fixed';
  style.top = '-9999px';
  style.left = '-9999px';
  style.visibility = 'hidden';
  style.pointerEvents = 'none';
  style.whiteSpace = 'pre-wrap';
  style.wordWrap = 'break-word';
  style.overflowWrap = 'break-word';
  style.overflow = 'hidden';

  for (const prop of MIRROR_STYLES) {
    style[prop] = computed[prop];
  }
  // 匹配实际内容宽度（含滚动条占位后的 clientWidth + 边框）
  style.width = `${rect.width}px`;

  const clamped = Math.max(0, Math.min(charIndex, textarea.value.length));
  mirror.textContent = textarea.value.slice(0, clamped);

  const marker = document.createElement('span');
  marker.textContent = textarea.value[clamped] || '\u200b';
  mirror.appendChild(marker);

  document.body.appendChild(mirror);
  const offsetLeft = marker.offsetLeft;
  const offsetTop = marker.offsetTop;
  const parsedLineHeight = Number.parseFloat(computed.lineHeight);
  const lineHeight =
    Number.isFinite(parsedLineHeight) && parsedLineHeight > 0
      ? parsedLineHeight
      : marker.offsetHeight || 20;
  mirror.remove();

  const left = rect.left + offsetLeft - textarea.scrollLeft;
  const top = rect.top + offsetTop - textarea.scrollTop;
  return {
    left: Math.max(rect.left, Math.min(left, rect.right)),
    top: Math.max(rect.top, Math.min(top, rect.bottom)),
    bottom: Math.max(rect.top, Math.min(top + lineHeight, rect.bottom)),
    lineHeight,
  };
}
