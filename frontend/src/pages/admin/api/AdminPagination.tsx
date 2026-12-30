import React from 'react';
import { PaginationBar } from '@/components/common/PaginationBar';

interface AdminPaginationProps {
  page: number;
  pageSize: number;
  total: number;
  loading?: boolean;
  pageSizeOptions?: number[];
  position?: 'top' | 'bottom';
  scrollToTopOnChange?: boolean;
  onPageChange: (nextPage: number) => void;
  onPageSizeChange?: (nextPageSize: number) => void;
}

/** 后台管理表格通用分页栏（支持每页数量选择、下拉跳页与翻页回顶） */
export const AdminPagination: React.FC<AdminPaginationProps> = ({
  page,
  pageSize,
  total,
  loading = false,
  pageSizeOptions = [10, 15, 20, 50, 100],
  position = 'bottom',
  scrollToTopOnChange = true,
  onPageChange,
  onPageSizeChange,
}) => (
  <PaginationBar
    variant="inline"
    position={position}
    scrollToTopOnChange={scrollToTopOnChange}
    page={page}
    pageSize={pageSize}
    total={total}
    loading={loading}
    pageSizeOptions={pageSizeOptions}
    onPageChange={onPageChange}
    onPageSizeChange={onPageSizeChange}
  />
);
