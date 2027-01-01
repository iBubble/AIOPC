import React, { useState } from 'react';
import { SplitScrollGrid, SplitScrollPane } from '@/components/common/SplitScrollLayout';
import { NoticeBanner } from './NoticeBanner';
import { DebugChatPanel } from './DebugChatPanel';
import { DebugPreflightPanel } from './DebugPreflightPanel';
import { DebugSimulatePanel } from './DebugSimulatePanel';
import type { KfChannelConfig, NoticeState, PrimaryTabId } from './types';

interface DebugTabProps {
  activeModel: string;
  channelConfig?: KfChannelConfig;
  onJumpTab?: (tab: PrimaryTabId) => void;
}

/** 02-8 联调测试：左「模型直连测试」+ 中「客服消息模拟」+ 右「上线前检查项」三栏 */
export const DebugTab: React.FC<DebugTabProps> = ({ activeModel, channelConfig, onJumpTab }) => {
  const [notice, setNotice] = useState<NoticeState | null>(null);
  const [modelVerified, setModelVerified] = useState(false);

  return (
    <div className="space-y-4">
      <NoticeBanner notice={notice} onClose={() => setNotice(null)} />
      <SplitScrollGrid breakpoint="lg" gap="5">
        <SplitScrollPane className="lg:col-span-4">
          <DebugChatPanel
            activeModel={activeModel}
            onNotice={setNotice}
            onVerified={() => setModelVerified(true)}
          />
        </SplitScrollPane>
        <SplitScrollPane className="lg:col-span-4">
          <DebugSimulatePanel activeModel={activeModel} onNotice={setNotice} />
        </SplitScrollPane>
        <SplitScrollPane className="lg:col-span-4">
          <DebugPreflightPanel
            channelConfig={channelConfig}
            modelVerified={modelVerified}
            onJumpTab={onJumpTab}
          />
        </SplitScrollPane>
      </SplitScrollGrid>
    </div>
  );
};
