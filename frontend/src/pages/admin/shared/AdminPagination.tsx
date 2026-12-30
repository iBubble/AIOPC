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
  onChange: (nextPage: number) => void;
  onPageSizeChange?: (nextPageSize: number) => void;
}

/** 后台管理通用分页控件（支持每页数量选择、下拉跳页与翻页回顶） */
export const AdminPagination: React.FC<AdminPaginationProps> = ({
  page,
  pageSize,
  total,
  loading = false,
  pageSizeOptions,
  position = 'bottom',
  scrollToTopOnChange = true,
  onChange,
  onPageSizeChange,
}) => (
  <PaginationBar
    variant="card"
    position={position}
    scrollToTopOnChange={scrollToTopOnChange}
    page={page}
    pageSize={pageSize}
    total={total}
    loading={loading}
    pageSizeOptions={pageSizeOptions}
    onPageChange={onChange}
    onPageSizeChange={onPageSizeChange}
  />
);
