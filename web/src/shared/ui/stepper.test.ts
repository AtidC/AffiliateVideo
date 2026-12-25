import { describe, expect, it } from 'vitest';
import {
  CREATION_STEPS,
  getCreationStep,
  getStepStatuses,
} from './Stepper';
import { shouldShowBottomNav } from '../AppShell';

describe('getCreationStep', () => {
  it('maps legacy creation routes to steps 1-4', () => {
    expect(getCreationStep('/create')).toBe(1);
    expect(getCreationStep('/creative')).toBe(2);
    expect(getCreationStep('/progress')).toBe(3);
    expect(getCreationStep('/result')).toBe(4);
  });

  it('maps project sub-routes to steps 2-4', () => {
    expect(getCreationStep('/projects/p1/preview')).toBe(2);
    expect(getCreationStep('/projects/p1/runs/r1')).toBe(3);
    expect(getCreationStep('/projects/p1/result')).toBe(4);
  });

  it('returns null outside the creation flow', () => {
    expect(getCreationStep('/wallet')).toBeNull();
    expect(getCreationStep('/projects')).toBeNull();
    expect(getCreationStep('/characters')).toBeNull();
    expect(getCreationStep('/')).toBeNull();
  });
});

describe('getStepStatuses', () => {
  it('marks earlier steps done, current active, later pending', () => {
    expect(getStepStatuses(1)).toEqual(['active', 'pending', 'pending', 'pending']);
    expect(getStepStatuses(2)).toEqual(['done', 'active', 'pending', 'pending']);
    expect(getStepStatuses(3)).toEqual(['done', 'done', 'active', 'pending']);
    expect(getStepStatuses(4)).toEqual(['done', 'done', 'done', 'active']);
  });

  it('exposes the 4 Thai step labels in order', () => {
    expect(CREATION_STEPS).toEqual(['สินค้า', 'รีวิว Prompt', 'สร้างวิดีโอ', 'ผลลัพธ์']);
  });
});

describe('shouldShowBottomNav', () => {
  it('shows on the four main routes', () => {
    expect(shouldShowBottomNav('/create')).toBe(true);
    expect(shouldShowBottomNav('/projects')).toBe(true);
    expect(shouldShowBottomNav('/wallet')).toBe(true);
    expect(shouldShowBottomNav('/characters')).toBe(true);
  });

  it('hides on creation sub-routes', () => {
    expect(shouldShowBottomNav('/creative')).toBe(false);
    expect(shouldShowBottomNav('/progress')).toBe(false);
    expect(shouldShowBottomNav('/result')).toBe(false);
    expect(shouldShowBottomNav('/projects/p1/preview')).toBe(false);
    expect(shouldShowBottomNav('/projects/p1/runs/r1')).toBe(false);
    expect(shouldShowBottomNav('/projects/p1/result')).toBe(false);
  });
});
