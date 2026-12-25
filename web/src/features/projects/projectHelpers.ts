import type { ProjectSummary } from './projectsRepository';

export type ProjectStatusTone = 'neutral' | 'primary' | 'success' | 'danger';

/** Thai label for a project status. */
export function projectStatusLabel(status: string): string {
  switch (status) {
    case 'draft':
      return 'แบบร่าง';
    case 'generating':
      return 'กำลังสร้าง';
    case 'completed':
      return 'เสร็จแล้ว';
    case 'failed':
      return 'ล้มเหลว';
    default:
      return status;
  }
}

/** Badge tone for a project status. */
export function projectStatusTone(status: string): ProjectStatusTone {
  switch (status) {
    case 'draft':
      return 'neutral';
    case 'generating':
      return 'primary';
    case 'completed':
      return 'success';
    case 'failed':
      return 'danger';
    default:
      return 'neutral';
  }
}

export interface ProjectActionTarget {
  label: string;
  to: string;
}

/** Where the "continue" button should lead, based on the project status. */
export function projectActionTarget(project: ProjectSummary): ProjectActionTarget {
  const id = encodeURIComponent(project.id);
  switch (project.status) {
    case 'generating':
      if (project.latestRunId) {
        return {
          label: 'ดูความคืบหน้า',
          to: `/projects/${id}/runs/${encodeURIComponent(project.latestRunId)}`,
        };
      }
      return { label: 'เปิดรีวิว Prompt', to: `/projects/${id}/preview` };
    case 'completed':
      if (project.latestRunId) {
        return { label: 'ดูวิดีโอและใบเสร็จ', to: `/projects/${id}/result` };
      }
      return { label: 'เปิดรีวิว Prompt', to: `/projects/${id}/preview` };
    case 'failed':
      if (project.latestRunId) {
        return {
          label: 'ตรวจสอบ / ลองใหม่',
          to: `/projects/${id}/runs/${encodeURIComponent(project.latestRunId)}`,
        };
      }
      return { label: 'เปิดรีวิว Prompt', to: `/projects/${id}/preview` };
    default:
      return { label: 'เปิดรีวิว Prompt', to: `/projects/${id}/preview` };
  }
}
