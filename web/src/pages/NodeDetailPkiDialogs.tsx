import { useState } from 'react';
import type { Schemas } from '@/api/types';
import { NodeJoinCommandDialog, useReverseJoinToken } from '@/modules/node-enrollment';
import { NodePkiRevokeDialog } from '@/modules/nodes';
import type { useNodePkiRevoke } from '@/modules/nodes';

export interface NodeDetailPkiDialogsProps {
  node: Schemas['NodeDTO'];
  mtlsCert: Schemas['NodeDetailDTO']['mtls_cert'];
  pkiRevoke: ReturnType<typeof useNodePkiRevoke>;
}

export function NodeDetailPkiDialogs({ node, mtlsCert, pkiRevoke }: NodeDetailPkiDialogsProps) {
  const [joinCommandOpen, setJoinCommandOpen] = useState(false);
  const joinToken = useReverseJoinToken();

  const isReverse = node.connection_mode === 'reverse';

  const handleCreateJoinToken = () => {
    joinToken.handleGenerate({ enabled: node.enabled }, [], () => {
      pkiRevoke.closeDialog();
      setJoinCommandOpen(true);
    });
  };

  return (
    <>
      <NodePkiRevokeDialog
        open={pkiRevoke.open}
        onOpenChange={pkiRevoke.handleOpenChange}
        node={node}
        mtlsCert={mtlsCert}
        reason={pkiRevoke.reason}
        onReasonChange={pkiRevoke.setReason}
        manualSerial={pkiRevoke.manualSerial}
        onManualSerialChange={pkiRevoke.setManualSerial}
        error={pkiRevoke.error}
        result={pkiRevoke.result}
        isPending={pkiRevoke.isPending}
        onConfirm={pkiRevoke.submit}
        onCreateJoinToken={isReverse && joinToken.tunnelEnabled ? handleCreateJoinToken : undefined}
        isGeneratingJoinToken={joinToken.isGenerating}
        reenrollError={joinToken.error}
      />

      <NodeJoinCommandDialog
        open={joinCommandOpen && Boolean(joinToken.generated)}
        onOpenChange={(next) => {
          setJoinCommandOpen(next);
          if (!next) {
            joinToken.clearGenerated();
          }
        }}
        generated={joinToken.generated}
        appliedPresetTags={joinToken.appliedPresetTags}
        remainingSec={joinToken.remainingSec}
        isExpired={joinToken.isExpired}
        copied={joinToken.copied}
        error={joinToken.error}
        isRevoking={joinToken.isRevoking}
        onCopy={joinToken.handleCopyCommand}
        onRevoke={() => {
          joinToken.handleRevoke();
          setJoinCommandOpen(false);
        }}
      />
    </>
  );
}
