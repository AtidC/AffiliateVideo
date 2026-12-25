import { Icon } from './Icon';

export const CREATION_STEPS = [
  'สินค้า',
  'รีวิว Prompt',
  'สร้างวิดีโอ',
  'ผลลัพธ์',
] as const;

export type StepStatus = 'done' | 'active' | 'pending';

/**
 * Maps a pathname to the active creation step (1-based), or null when the
 * route is outside the 4-step creation flow.
 */
export function getCreationStep(pathname: string): number | null {
  if (pathname === '/create') return 1;
  if (pathname === '/creative') return 2;
  if (pathname === '/progress') return 3;
  if (pathname === '/result') return 4;
  if (pathname.startsWith('/projects/')) {
    if (pathname.includes('/preview')) return 2;
    if (pathname.includes('/runs/')) return 3;
    if (pathname.includes('/result')) return 4;
    return null;
  }
  return null;
}

/** Derives per-step statuses for the given active step (1-based). */
export function getStepStatuses(activeStep: number): StepStatus[] {
  return CREATION_STEPS.map((_, index) => {
    const step = index + 1;
    if (step < activeStep) return 'done';
    if (step === activeStep) return 'active';
    return 'pending';
  });
}

interface StepperProps {
  activeStep: number;
}

export function Stepper({ activeStep }: StepperProps) {
  const statuses = getStepStatuses(activeStep);
  return (
    <nav className="ui-stepper" aria-label="ขั้นตอนการสร้างวิดีโอ">
      {CREATION_STEPS.map((label, index) => {
        const status = statuses[index];
        const step = index + 1;
        return (
          <div key={label} className="ui-stepper__item">
            <span
              className={`ui-stepper__pill ui-stepper__pill--${status}`}
              aria-current={status === 'active' ? 'step' : undefined}
            >
              <span className="ui-stepper__num" aria-hidden="true">
                {status === 'done' ? <Icon name="check" size={12} /> : step}
              </span>
              <span>{label}</span>
            </span>
            {index < CREATION_STEPS.length - 1 && (
              <span className="ui-stepper__connector" aria-hidden="true" />
            )}
          </div>
        );
      })}
    </nav>
  );
}
