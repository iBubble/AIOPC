import type {
  ActivationCardItem,
  PointsLedgerItem,
  PointsPricingRule,
  PointsUserAccount,
} from '@/types/admin';

export type {
  ActivationCardItem,
  PointsLedgerItem,
  PointsPricingRule,
  PointsUserAccount,
};

export interface PointsUsersQuery {
  page?: number;
  page_size?: number;
  q?: string;
}

export interface PointsAdjustPayload {
  user_id: string;
  delta: number;
  reason: string;
  allow_negative?: boolean;
}

export interface PointsAdjustResult {
  user_id: string;
  balance_after: number;
}

export interface PointsLedgerQuery {
  page?: number;
  page_size?: number;
  user_id?: string;
  change_type?: string;
  q?: string;
}

export interface PointsPricingResponse {
  billing_enabled: boolean;
  items: PointsPricingRule[];
  total: number;
}

export interface UpdatePointsPricingPayload {
  billing_enabled?: boolean;
  rules?: Array<{
    module_key: string;
    display_name?: string;
    cost_points: number;
    unit_desc?: string;
    enabled: boolean;
    description?: string;
  }>;
}

export interface CardsQuery {
  page?: number;
  page_size?: number;
  status?: string;
  q?: string;
}

export interface CreateCardsBatchPayload {
  count: number;
  tier: string;
  duration_days: number;
  points_value: number;
  prefix?: string;
}

export interface CreateCardsBatchResponse {
  items?: ActivationCardItem[];
  cards?: ActivationCardItem[];
  count?: number;
  batch_no?: string;
}
