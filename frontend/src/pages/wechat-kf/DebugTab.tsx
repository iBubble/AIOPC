import React, { useState } from 'react';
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
      <div className="grid grid-cols-1 gap-5 lg:grid-cols-12">
        <DebugChatPanel
          activeModel={activeModel}
          onNotice={setNotice}
          onVerified={() => setModelVerified(true)}
        />
        <DebugSimulatePanel activeModel={activeModel} onNotice={setNotice} />
        <DebugPreflightPanel
          channelConfig={channelConfig}
          modelVerified={modelVerified}
          onJumpTab={onJumpTab}
        />
      </div>
    </div>
  );
};
