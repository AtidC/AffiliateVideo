import type { HTMLAttributes } from 'react';

export type CardVariant = 'default' | 'subtle' | 'flat';
export type CardPadding = 'sm' | 'md' | 'lg';

interface CardProps extends HTMLAttributes<HTMLDivElement> {
  variant?: CardVariant;
  padding?: CardPadding;
}

export function Card({
  variant = 'default',
  padding = 'md',
  className,
  ...rest
}: CardProps) {
  const classes = [
    'ui-card',
    variant === 'subtle' ? 'ui-card--subtle' : '',
    variant === 'flat' ? 'ui-card--flat' : '',
    `ui-card--pad-${padding}`,
    className ?? '',
  ]
    .filter(Boolean)
    .join(' ');

  return <div className={classes} {...rest} />;
}
