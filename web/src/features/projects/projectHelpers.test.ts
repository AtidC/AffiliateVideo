import { describe, expect, it } from 'vitest';
import type { ProjectSummary } from './projectsRepository';
import {
  projectActionTarget,
  projectStatusLabel,
  projectStatusTone,
} from './projectHelpers';

function project(overrides: Partial<ProjectSummary> = {}): ProjectSummary {
  return {
    id: 'proj-1',
    ownerId: 'u1',
    productUrl: 'https://shopee.co.th/x',
    productTitle: 'Serum',
    format: '9:16',
    status: 'draft',
    createdAt: '2026-12-25T00:00:00Z',
    updatedAt: '2026-12-25T00:00:00Z',
    ...overrides,
  };
}

describe('projectStatusLabel', () => {
  it('maps statuses to Thai labels', () => {
    expect(projectStatusLabel('draft')).toBe('แบบร่าง');
    expect(projectStatusLabel('generating')).toBe('กำลังสร้าง');
    expect(projectStatusLabel('completed')).toBe('เสร็จแล้ว');
    expect(projectStatusLabel('failed')).toBe('ล้มเหลว');
  });

  it('falls back to the raw status for unknown values', () => {
    expect(projectStatusLabel('other')).toBe('other');
  });
});

describe('projectStatusTone', () => {
  it('maps statuses to badge tones', () => {
    expect(projectStatusTone('draft')).toBe('neutral');
    expect(projectStatusTone('generating')).toBe('primary');
    expect(projectStatusTone('completed')).toBe('success');
    expect(projectStatusTone('failed')).toBe('danger');
    expect(projectStatusTone('other')).toBe('neutral');
  });
});

describe('projectActionTarget', () => {
  it('routes generating projects with a run to the run page', () => {
    const target = projectActionTarget(project({ status: 'generating', latestRunId: 'run-9' }));
    expect(target.label).toBe('ดูความคืบหน้า');
    expect(target.to).toBe('/projects/proj-1/runs/run-9');
  });

  it('routes completed projects with a run to the result page', () => {
    const target = projectActionTarget(project({ status: 'completed', latestRunId: 'run-9' }));
    expect(target.label).toBe('ดูวิดีโอและใบเสร็จ');
    expect(target.to).toBe('/projects/proj-1/result');
  });

  it('routes failed projects with a run back to the run page', () => {
    const target = projectActionTarget(project({ status: 'failed', latestRunId: 'run-9' }));
    expect(target.label).toBe('ตรวจสอบ / ลองใหม่');
    expect(target.to).toBe('/projects/proj-1/runs/run-9');
  });

  it('falls back to the preview page when no run exists', () => {
    for (const status of ['generating', 'completed', 'failed', 'draft']) {
      const target = projectActionTarget(project({ status }));
      expect(target.label).toBe('เปิดรีวิว Prompt');
      expect(target.to).toBe('/projects/proj-1/preview');
    }
  });

  it('escapes special characters in ids', () => {
    const target = projectActionTarget(project({ id: 'p:a&b=1', status: 'draft' }));
    expect(target.to).toBe('/projects/p%3Aa%26b%3D1/preview');
  });
});
