/**
 * 判断元素是否为允许语音文字回填的非密码文本输入控件
 */
export function isTextInputTarget(el: Element | null): el is HTMLInputElement | HTMLTextAreaElement {
  if (!el) return false;
  if (el instanceof HTMLTextAreaElement) {
    return !el.disabled && !el.readOnly;
  }
  if (el instanceof HTMLInputElement) {
    const blocked = new Set(['password', 'file', 'checkbox', 'radio', 'submit', 'button', 'range', 'color', 'hidden']);
    return !blocked.has(el.type.toLowerCase()) && !el.disabled && !el.readOnly;
  }
  return false;
}

/**
 * 将语音转文字结果注入到当前焦点（或最近焦点）输入框，兼容 React 受控组件
 */
export function insertTextIntoInput(
  el: HTMLInputElement | HTMLTextAreaElement,
  text: string,
): boolean {
  const value = el.value ?? '';
  const start = el.selectionStart ?? value.length;
  const end = el.selectionEnd ?? value.length;
  const nextValue = `${value.slice(0, start)}${text}${value.slice(end)}`;

  const proto = el instanceof HTMLTextAreaElement ? HTMLTextAreaElement.prototype : HTMLInputElement.prototype;
  const setter = Object.getOwnPropertyDescriptor(proto, 'value')?.set;
  if (setter) {
    setter.call(el, nextValue);
  } else {
    el.value = nextValue;
  }

  el.dispatchEvent(new Event('input', { bubbles: true }));
  el.dispatchEvent(new Event('change', { bubbles: true }));
  const caret = start + text.length;
  try {
    el.focus();
    el.setSelectionRange(caret, caret);
  } catch {
    // 某些输入类型（如 email）不支持 setSelectionRange，忽略
  }
  return true;
}
