import type { ReactNode } from 'react';
import { Button } from './Button';
import { Icon } from './Icon';

interface LoadingStateProps {
  label?: string;
}

export function LoadingState({ label = 'กำลังโหลด...' }: LoadingStateProps) {
  return (
    <div className="ui-state" role="status">
      <span className="ui-state__spinner" aria-hidden="true" />
      <p className="ui-state__description">{label}</p>
    </div>
  );
}

interface EmptyStateProps {
  title: string;
  description?: string;
  action?: ReactNode;
}

export function EmptyState({ title, description, action }: EmptyStateProps) {
  return (
    <div className="ui-state">
      <p className="ui-state__title">{title}</p>
      {description && <p className="ui-state__description">{description}</p>}
      {action}
    </div>
  );
}

interface ErrorStateProps {
  title?: string;
  description?: string;
  onRetry?: () => void;
  retryLabel?: string;
}

export function ErrorState({
  title = 'เกิดข้อผิดพลาด',
  description,
  onRetry,
  retryLabel = 'ลองอีกครั้ง',
}: ErrorStateProps) {
  return (
    <div className="ui-state" role="alert">
      <span className="ui-banner__icon" aria-hidden="true" style={{ color: 'var(--color-danger)' }}>
        <Icon name="alertTriangle" size={24} />
      </span>
      <p className="ui-state__title">{title}</p>
      {description && <p className="ui-state__description">{description}</p>}
      {onRetry && (
        <Button variant="outline" size="sm" onClick={onRetry}>
          <Icon name="refresh" size={16} />
          {retryLabel}
        </Button>
      )}
    </div>
  );
}
