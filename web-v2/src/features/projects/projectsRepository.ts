import { api } from '../../core/api/client';

/// Mirrors backend/internal/domain/project.go.
export interface ProjectSummary {
  id: string;
  ownerId: string;
  productUrl: string;
  productTitle: string;
  productImage?: string;
  thumbnailUrl?: string;
  brief?: string;
  format: string;
  status: string;
  createdAt: string;
  updatedAt: string;
  referenceImages?: string[];
  characterId?: string;
  voiceAudioUrl?: string;
  latestPlanRevision?: number;
  latestRunId?: string;
}

export interface CreateProjectInput {
  productUrl?: string;
  productTitle: string;
  productImage?: string;
  referenceImages?: string[];
  brief?: string;
  format?: string;
  characterId?: string;
  voiceAudioUrl?: string;
}

export async function createProject(input: CreateProjectInput): Promise<ProjectSummary> {
  return api.post<ProjectSummary>('/v1/projects', {
    productUrl: input.productUrl,
    productTitle: input.productTitle,
    productImage: input.productImage,
    referenceImages: input.referenceImages,
    brief: input.brief,
    format: input.format,
    characterId: input.characterId,
    ...(input.voiceAudioUrl ? { voiceAudioUrl: input.voiceAudioUrl } : {}),
  });
}

export async function listProjects(
  filters?: { status?: string; q?: string },
  signal?: AbortSignal,
): Promise<ProjectSummary[]> {
  const params = new URLSearchParams();
  if (filters?.status) params.set('status', filters.status);
  if (filters?.q) params.set('q', filters.q);
  const qs = params.toString();
  const data = await api.get<Record<string, unknown>>(
    `/v1/projects${qs ? `?${qs}` : ''}`,
    signal,
  );
  const items = (data.projects as unknown[] | undefined) ?? [];
  return items.filter(
    (p): p is ProjectSummary => typeof p === 'object' && p !== null,
  );
}

export async function getProject(id: string, signal?: AbortSignal): Promise<ProjectSummary> {
  return api.get<ProjectSummary>(`/v1/projects/${encodeURIComponent(id)}`, signal);
}

export async function updateProject(
  id: string,
  patch: { referenceImages?: string[]; voiceAudioUrl?: string },
): Promise<ProjectSummary> {
  return api.patch<ProjectSummary>(`/v1/projects/${encodeURIComponent(id)}`, patch);
}

export async function updateProjectReferences(
  id: string,
  referenceImages: string[],
): Promise<ProjectSummary> {
  return updateProject(id, { referenceImages });
}
