import { Component, type ErrorInfo, type ReactNode } from 'react';
import { classifyRenderError, reloadOnceForStaleChunk } from '@/lib/error';
import { useVyzorErrorStore } from '@/stores/vyzor-error-store';
import { VyzorErrorFallback, VyzorUpdatingSurface } from './vyzor-error-fallback';

interface VyzorErrorBoundaryProps {
  children: ReactNode;
  fallback?: ReactNode;
}

interface VyzorErrorBoundaryState {
  hasError: boolean;
  error: Error | null;
  reloading: boolean;
}

export class VyzorErrorBoundary extends Component<
  VyzorErrorBoundaryProps,
  VyzorErrorBoundaryState
> {
  override state: VyzorErrorBoundaryState = { hasError: false, error: null, reloading: false };

  static getDerivedStateFromError(error: Error): VyzorErrorBoundaryState {
    return { hasError: true, error, reloading: false };
  }

  override componentDidCatch(error: Error, _info: ErrorInfo): void {
    const classification = classifyRenderError(error);
    useVyzorErrorStore.getState().report(error, classification, 'render');

    if (classification.category === 'stale' && reloadOnceForStaleChunk()) {
      this.setState({ reloading: true });
    }
  }

  handleDismiss = (): void => {
    this.setState({ hasError: false, error: null, reloading: false });
  };

  override render(): ReactNode {
    if (this.state.hasError) {
      if (this.state.reloading) return <VyzorUpdatingSurface />;
      if (this.props.fallback) {
        return this.props.fallback;
      }
      return (
        <VyzorErrorFallback
          classification={classifyRenderError(this.state.error)}
          message={this.state.error?.message}
          onDismiss={this.handleDismiss}
        />
      );
    }
    return this.props.children;
  }
}
