import { setStepUpHandler, type StepUpRequiredDetails } from '@vyzorix/api-client';
import {
  usePostAuthStepUpRequest,
  usePostAuthStepUpVerify,
} from '@/generated-rq/step-up/step-up';

export { setStepUpHandler };
export type { StepUpRequiredDetails };

export function useStepUp() {
  const request = usePostAuthStepUpRequest();
  const verify = usePostAuthStepUpVerify();

  return {
    request: request.mutateAsync,
    verify: verify.mutateAsync,
    isRequesting: request.isPending,
    isVerifying: verify.isPending,
  };
}
