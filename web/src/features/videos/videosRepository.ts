import { api } from '../../core/api/client';
import {
  parseGenerationRun,
  type GenerationRunView,
} from '../generation/generationRepository';

export interface VideoTakeItem {
  id: string;
  projectId: string;
  projectTitle: string;
  thumbnailUrl: string;
  takeNumber: number;
  planRevision: number;
  status: string;
  videoUrl: string;
  resolution: string;
  aspectRatio: string;
  durationSeconds: number;
  actualSatang: number;
  estimateSatang: number;
  userNote: string;
  createdAt: string;
  expiresAt: string;
  expired: boolean;
  runView: GenerationRunView;
}

export interface DraftProjectItem {
  id: string;
  productTitle: string;
  thumbnailUrl: string;
  latestPlanRevision: number;
  status: string;
  updatedAt: string;
}

export interface VideosResponse {
  videos: VideoTakeItem[];
  drafts: DraftProjectItem[];
}

export async function listVideos(
  query?: string,
  signal?: AbortSignal,
): Promise<VideosResponse> {
  const params = new URLSearchParams();
  if (query && query.trim().length > 0) {
    params.set('q', query.trim());
  }
  const suffix = params.toString() ? `?${params.toString()}` : '';
  const data = await api.get<Record<string, unknown>>(`/v1/videos${suffix}`, signal);

  const rawVideos = Array.isArray(data.videos) ? data.videos : [];
  const videos: VideoTakeItem[] = rawVideos
    .filter((v): v is Record<string, unknown> => typeof v === 'object' && v !== null)
    .map((v) => ({
      id: String(v.id ?? ''),
      projectId: String(v.projectId ?? ''),
      projectTitle: String(v.projectTitle ?? ''),
      thumbnailUrl: String(v.thumbnailUrl ?? ''),
      takeNumber: Number(v.takeNumber ?? 1),
      planRevision: Number(v.planRevision ?? 0),
      status: String(v.status ?? ''),
      videoUrl: String(v.videoUrl ?? ''),
      resolution: String(v.resolution ?? ''),
      aspectRatio: String(v.aspectRatio ?? ''),
      durationSeconds: Number(v.durationSeconds ?? 0),
      actualSatang: Number(v.actualSatang ?? 0),
      estimateSatang: Number(v.estimateSatang ?? 0),
      userNote: String(v.userNote ?? ''),
      createdAt: String(v.createdAt ?? ''),
      expiresAt: String(v.expiresAt ?? ''),
      expired: Boolean(v.expired),
      runView: parseGenerationRun(v),
    }));

  const rawDrafts = Array.isArray(data.drafts) ? data.drafts : [];
  const drafts: DraftProjectItem[] = rawDrafts
    .filter((d): d is Record<string, unknown> => typeof d === 'object' && d !== null)
    .map((d) => ({
      id: String(d.id ?? ''),
      productTitle: String(d.productTitle ?? ''),
      thumbnailUrl: String(d.thumbnailUrl ?? ''),
      latestPlanRevision: Number(d.latestPlanRevision ?? 0),
      status: String(d.status ?? 'draft'),
      updatedAt: String(d.updatedAt ?? ''),
    }));

  return { videos, drafts };
}
