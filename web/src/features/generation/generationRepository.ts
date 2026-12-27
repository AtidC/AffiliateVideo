import { api } from '../../core/api/client';

export interface GenerationSceneView {
  sceneId: string;
  status: string;
  durationSeconds?: number;
  outputUri?: string;
  errorMessage?: string;
}

export interface GenerationRunView {
  id: string;
  status: string;
  planRevision?: number;
  estimateSatang: number;
  actualSatang: number;
  createdAt?: string;
  scenes: GenerationSceneView[];
}

function sceneFromJson(json: Record<string, unknown>): GenerationSceneView {
  return {
    sceneId: String(json.sceneId ?? ''),
    status: String(json.status ?? 'queued'),
    durationSeconds:
      typeof json.durationSeconds === 'number' ? json.durationSeconds : undefined,
    outputUri: typeof json.outputUri === 'string' ? json.outputUri : undefined,
    errorMessage:
      typeof json.errorMessage === 'string' ? json.errorMessage : undefined,
  };
}

export function parseGenerationRun(json: Record<string, unknown>): GenerationRunView {
  const run = (json.run as Record<string, unknown> | undefined) ?? {};
  const scenes = ((json.scenes as unknown[] | undefined) ?? [])
    .filter((s): s is Record<string, unknown> => typeof s === 'object' && s !== null)
    .map(sceneFromJson);
  return {
    id: String(run.id ?? ''),
    status: String(run.status ?? 'queued'),
    planRevision:
      typeof run.planRevision === 'number' ? run.planRevision : undefined,
    estimateSatang: Number(run.estimate ?? 0),
    actualSatang: Number(run.actual ?? 0),
    createdAt: typeof run.createdAt === 'string' ? run.createdAt : undefined,
    scenes,
  };
}

export async function createGenerationRun(input: {
  projectId: string;
  planRevision: number;
  idempotencyKey: string;
  aspectRatio: string;
  resolution: string;
  generateAudio: boolean;
  durationSeconds: number;
  references: { type: string; url: string }[];
}): Promise<GenerationRunView> {
  const data = await api.post<Record<string, unknown>>(
    `/v1/projects/${input.projectId}/generation-runs`,
    {
      planRevision: input.planRevision,
      idempotencyKey: input.idempotencyKey,
      aspectRatio: input.aspectRatio,
      resolution: input.resolution,
      generateAudio: input.generateAudio,
      durationSeconds: input.durationSeconds,
      references: input.references,
    },
  );
  return parseGenerationRun({ run: data, scenes: [] });
}

export async function getRun(runId: string, signal?: AbortSignal): Promise<GenerationRunView> {
  return parseGenerationRun(
    await api.get<Record<string, unknown>>(
      `/v1/generation-runs/${encodeURIComponent(runId)}`,
      signal,
    ),
  );
}

export async function listProjectRuns(
  projectId: string,
  signal?: AbortSignal,
): Promise<GenerationRunView[]> {
  const data = await api.get<Record<string, unknown>>(
    `/v1/projects/${encodeURIComponent(projectId)}/generation-runs`,
    signal,
  );
  const items = Array.isArray(data.runs) ? data.runs : [];
  return items
    .filter((item): item is Record<string, unknown> => typeof item === 'object' && item !== null)
    .map(parseGenerationRun);
}

export async function syncRun(runId: string): Promise<GenerationRunView> {
  return parseGenerationRun(
    await api.post<Record<string, unknown>>(`/v1/generation-runs/${runId}/sync`),
  );
}

export async function retryScene(
  runId: string,
  sceneId: string,
): Promise<GenerationRunView> {
  return parseGenerationRun(
    await api.post<Record<string, unknown>>(
      `/v1/generation-runs/${runId}/scenes/${sceneId}/retry`,
    ),
  );
}
