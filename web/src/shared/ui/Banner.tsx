import type { ReactNode } from 'react';
import { Icon, type IconName } from './Icon';

export type BannerTone = 'info' | 'success' | 'warning' | 'danger';

interface BannerProps {
  tone?: BannerTone;
  title: string;
  description?: string;
  icon?: IconName;
  action?: ReactNode;
  onDismiss?: () => void;
}

export function Banner({
  tone = 'info',
  title,
  description,
  icon,
  action,
  onDismiss,
}: BannerProps) {
  return (
    <div
      className={`ui-banner ui-banner--${tone}`}
      role={tone === 'danger' ? 'alert' : 'status'}
    >
      {icon && (
        <span className="ui-banner__icon" aria-hidden="true">
          <Icon name={icon} size={20} />
        </span>
      )}
      <div className="ui-banner__body">
        <div className="ui-banner__title">{title}</div>
        {description && <div className="ui-banner__description">{description}</div>}
      </div>
      {action && <div className="ui-banner__action">{action}</div>}
      {onDismiss && (
        <button
          type="button"
          className="ui-banner__dismiss"
          aria-label="ปิดการแจ้งเตือน"
          onClick={onDismiss}
        >
          <Icon name="x" size={16} />
        </button>
      )}
    </div>
  );
}
