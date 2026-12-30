import { useCallback, useEffect, useMemo, useRef, useState } from 'react';

export interface BatchSelectionResult {
  selectedIds: Set<string>;
  selectedList: string[];
  selectedCount: number;
  allCurrentSelected: boolean;
  someCurrentSelected: boolean;
  isSelected: (id: string) => boolean;
  toggleItem: (id: string, shiftKey?: boolean) => void;
  toggleAllCurrent: () => void;
  invertCurrent: () => void;
  clearSelection: () => void;
  replaceSelection: (ids: string[]) => void;
}

/**
 * 通用多选管理 Hook：支持单项切换、Shift 区间连选、当页全选/取消全选、反选与条件变更自动清空
 */
export function useBatchSelection(orderedIds: string[], resetKey?: string): BatchSelectionResult {
  const [selectedIds, setSelectedIds] = useState<Set<string>>(() => new Set());
  const lastAnchorRef = useRef<string | null>(null);
  const prevResetKeyRef = useRef<string | undefined>(resetKey);

  // 切换 Tab / 筛选条件 / 页码时自动清空选择，防止误操作不可见资产
  useEffect(() => {
    if (prevResetKeyRef.current !== resetKey) {
      prevResetKeyRef.current = resetKey;
      lastAnchorRef.current = null;
      setSelectedIds(new Set());
    }
  }, [resetKey]);

  // 列表更新后自动清理已不在当前列表中的僵尸 ID
  useEffect(() => {
    const validSet = new Set(orderedIds);
    if (lastAnchorRef.current && !validSet.has(lastAnchorRef.current)) {
      lastAnchorRef.current = null;
    }
    setSelectedIds((prev) => {
      if (prev.size === 0) return prev;
      let changed = false;
      const next = new Set<string>();
      prev.forEach((id) => {
        if (validSet.has(id)) {
          next.add(id);
        } else {
          changed = true;
        }
      });
      return changed ? next : prev;
    });
  }, [orderedIds]);

  const toggleItem = useCallback(
    (id: string, shiftKey = false) => {
      setSelectedIds((prev) => {
        const next = new Set(prev);
        const anchor = lastAnchorRef.current;
        if (shiftKey && anchor && anchor !== id) {
          const anchorIdx = orderedIds.indexOf(anchor);
          const targetIdx = orderedIds.indexOf(id);
          if (anchorIdx !== -1 && targetIdx !== -1) {
            const start = Math.min(anchorIdx, targetIdx);
            const end = Math.max(anchorIdx, targetIdx);
            const shouldSelect = !prev.has(id);
            for (let i = start; i <= end; i++) {
              const itemId = orderedIds[i];
              if (shouldSelect) next.add(itemId);
              else next.delete(itemId);
            }
            lastAnchorRef.current = id;
            return next;
          }
        }
        if (next.has(id)) next.delete(id);
        else next.add(id);
        lastAnchorRef.current = id;
        return next;
      });
    },
    [orderedIds],
  );

  const toggleAllCurrent = useCallback(() => {
    if (orderedIds.length === 0) return;
    setSelectedIds((prev) => {
      const allSelected = orderedIds.every((id) => prev.has(id));
      if (allSelected) {
        const next = new Set(prev);
        orderedIds.forEach((id) => next.delete(id));
        return next;
      }
      const next = new Set(prev);
      orderedIds.forEach((id) => next.add(id));
      return next;
    });
  }, [orderedIds]);

  const invertCurrent = useCallback(() => {
    if (orderedIds.length === 0) return;
    setSelectedIds((prev) => {
      const next = new Set(prev);
      orderedIds.forEach((id) => {
        if (next.has(id)) next.delete(id);
        else next.add(id);
      });
      return next;
    });
  }, [orderedIds]);

  const clearSelection = useCallback(() => {
    lastAnchorRef.current = null;
    setSelectedIds(new Set());
  }, []);

  const replaceSelection = useCallback((ids: string[]) => {
    lastAnchorRef.current = null;
    setSelectedIds(new Set(ids));
  }, []);

  const selectedList = useMemo(
    () => orderedIds.filter((id) => selectedIds.has(id)),
    [orderedIds, selectedIds],
  );

  const currentSelectedCount = selectedList.length;
  const allCurrentSelected = orderedIds.length > 0 && currentSelectedCount === orderedIds.length;
  const someCurrentSelected = currentSelectedCount > 0 && currentSelectedCount < orderedIds.length;

  const isSelected = useCallback((id: string) => selectedIds.has(id), [selectedIds]);

  return {
    selectedIds,
    selectedList,
    selectedCount: currentSelectedCount,
    allCurrentSelected,
    someCurrentSelected,
    isSelected,
    toggleItem,
    toggleAllCurrent,
    invertCurrent,
    clearSelection,
    replaceSelection,
  };
}
