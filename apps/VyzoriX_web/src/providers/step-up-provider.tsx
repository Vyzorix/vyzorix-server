import { useCallback, useEffect, useRef, useState } from 'react';
import { setStepUpHandler, type StepUpRequiredDetails } from '@/hooks/security/use-step-up';
import { StepUpModal } from '@/ui/components/shared/step-up-modal';

interface PendingStepUp {
  details: StepUpRequiredDetails;
  resolve: (satisfied: boolean) => void;
}

export function StepUpProvider() {
  const [pending, setPending] = useState<PendingStepUp | null>(null);
  const pendingRef = useRef<PendingStepUp | null>(null);

  useEffect(() => {
    const handler = (details: StepUpRequiredDetails) =>
      new Promise<boolean>((resolve) => {
        const next = { details, resolve };
        pendingRef.current = next;
        setPending(next);
      });

    setStepUpHandler(handler);
    return () => setStepUpHandler(null);
  }, []);

  const finish = useCallback((satisfied: boolean) => {
    const current = pendingRef.current;
    pendingRef.current = null;
    setPending(null);
    current?.resolve(satisfied);
  }, []);

  if (!pending) return null;

  return (
    <StepUpModal
      details={pending.details}
      onVerified={() => finish(true)}
      onCancel={() => finish(false)}
    />
  );
}
