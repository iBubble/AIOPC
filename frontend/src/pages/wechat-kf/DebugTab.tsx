import React, { useState } from 'react';
import { NoticeBanner } from './NoticeBanner';
import { DebugChatPanel } from './DebugChatPanel';
import { DebugSimulatePanel } from './DebugSimulatePanel';
import type { NoticeState } from './types';

interface DebugTabProps {
  activeModel: string;
}

/** 02-8 联调测试：左右双测试台容器 */
export const DebugTab: React.FC<DebugTabProps> = ({ activeModel }) => {
  const [notice, setNotice] = useState<NoticeState | null>(null);

  return (
    <div className="space-y-4">
      <NoticeBanner notice={notice} onClose={() => setNotice(null)} />
      <div className="grid grid-cols-1 gap-5 lg:grid-cols-12">
        <DebugChatPanel activeModel={activeModel} onNotice={setNotice} />
        <DebugSimulatePanel activeModel={activeModel} onNotice={setNotice} />
      </div>
    </div>
  );
};
