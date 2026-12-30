import React from 'react';
import type { UploadedMediaSlotItem } from '@/components/common/AtMentionComposer';
import { MethodResearchView } from './MethodResearchView';
import { WorksTabView } from './WorksTabView';
import type { DirectorCatalogData, DirectorTeachingWork, SegmentKeyframeState } from './types';

interface WorksMethodTabProps {
  catalog: DirectorCatalogData;
  view?: 'works' | 'method' | 'all';
  onUseForNewPlan: (preset: { title?: string; brief?: string; templateId?: string; attachedMedia?: UploadedMediaSlotItem[] }) => void;
  onSendWorkToConsole: (work: DirectorTeachingWork, keyframes?: Record<string, SegmentKeyframeState>) => void;
}

export const WorksMethodTab: React.FC<WorksMethodTabProps> = ({
  catalog,
  view = 'all',
  onUseForNewPlan,
  onSendWorkToConsole,
}) => (
  <div className="space-y-6">
    {(view === 'all' || view === 'works') && (
      <WorksTabView
        catalog={catalog}
        onUseForNewPlan={onUseForNewPlan}
        onSendWorkToConsole={onSendWorkToConsole}
      />
    )}
    {(view === 'all' || view === 'method') && (
      <MethodResearchView catalog={catalog} onUseForNewPlan={onUseForNewPlan} />
    )}
  </div>
);
