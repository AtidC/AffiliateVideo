import { describe, expect, it } from 'vitest';
import {
  CREATION_STEPS,
  getCreationStep,
  getStepStatuses,
} from './Stepper';
import { resolveBackTarget, shouldShowBottomNav } from '../AppShell';

describe('getCreationStep', () => {
  it('maps canonical creation routes to steps 1-4', () => {
    expect(getCreationStep('/create')).toBe(1);
    expect(getCreationStep('/projects/p1/prompt')).toBe(2);
    expect(getCreationStep('/projects/p1/generate')).toBe(3);
    expect(getCreationStep('/projects/p1/runs/r1')).toBe(3);
    expect(getCreationStep('/projects/p1/result')).toBe(4);
  });

  it('returns null for removed legacy flat routes and outside the creation flow', () => {
    expect(getCreationStep('/creative')).toBeNull();
    expect(getCreationStep('/progress')).toBeNull();
    expect(getCreationStep('/result')).toBeNull();
    expect(getCreationStep('/projects/p1/preview')).toBeNull();
    expect(getCreationStep('/wallet')).toBeNull();
    expect(getCreationStep('/videos')).toBeNull();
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
    expect(shouldShowBottomNav('/videos')).toBe(true);
    expect(shouldShowBottomNav('/wallet')).toBe(true);
    expect(shouldShowBottomNav('/characters')).toBe(true);
    expect(shouldShowBottomNav('/projects')).toBe(false);
  });

  it('hides on creation sub-routes', () => {
    expect(shouldShowBottomNav('/projects/p1/prompt')).toBe(false);
    expect(shouldShowBottomNav('/projects/p1/generate')).toBe(false);
    expect(shouldShowBottomNav('/projects/p1/runs/r1')).toBe(false);
    expect(shouldShowBottomNav('/projects/p1/result')).toBe(false);
  });
});

describe('resolveBackTarget', () => {
  it('honors explicit location.state.from on /prompt', () => {
    expect(resolveBackTarget('/projects/p1/prompt', { from: '/create' })).toBe('/create');
    expect(resolveBackTarget('/projects/p1/prompt', { from: '/videos' })).toBe('/videos');
    expect(resolveBackTarget('/projects/p1/prompt', { from: '/videos?tab=drafts' })).toBe(
      '/videos?tab=drafts',
    );
    expect(resolveBackTarget('/projects/p1/prompt', { from: '/projects/p1/result' })).toBe(
      '/projects/p1/result',
    );
  });

  it('falls back to previousPathname when location.state.from is absent', () => {
    expect(resolveBackTarget('/projects/p1/prompt', null, '/create')).toBe('/create');
    expect(resolveBackTarget('/projects/p1/prompt', null, '/videos')).toBe('/videos');
    expect(resolveBackTarget('/projects/p1/prompt', null, '/projects/p1/result')).toBe(
      '/projects/p1/result',
    );
  });

  it('defaults to /videos on direct URL entry to /prompt', () => {
    expect(resolveBackTarget('/projects/p1/prompt', null, null)).toBe('/videos');
  });

  it('ignores unsafe external or self-referential from values', () => {
    expect(resolveBackTarget('/projects/p1/prompt', { from: 'https://evil.com' }, '/create')).toBe(
      '/create',
    );
    expect(resolveBackTarget('/projects/p1/prompt', { from: '//evil.com' }, null)).toBe(
      '/videos',
    );
    expect(resolveBackTarget('/projects/p1/prompt', { from: '/projects/p1/prompt' }, '/create')).toBe(
      '/create',
    );
    expect(resolveBackTarget('/projects/p1/prompt', { from: '/projects/p1/prompt?x=1' }, null)).toBe(
      '/videos',
    );
  });

  it('always returns /videos on /generate, /runs/:id and /result', () => {
    expect(resolveBackTarget('/projects/p1/generate', { from: '/create' }, '/create')).toBe(
      '/videos',
    );
    expect(resolveBackTarget('/projects/p1/runs/r1', { from: '/create' }, '/create')).toBe(
      '/videos',
    );
    expect(resolveBackTarget('/projects/p1/result', { from: '/projects/p1/prompt' }, '/create')).toBe(
      '/videos',
    );
  });
});
