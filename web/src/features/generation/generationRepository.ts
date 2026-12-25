import { api } from '../../core/api/client';

export interface GenerationSceneView {
  sceneId: string;
  status: string;
  outputUri?: string;
  errorMessage?: string;
}

export interface GenerationRunView {
  id: string;
  status: string;
  estimateSatang: number;
  actualSatang: number;
  scenes: GenerationSceneView[];
}

function sceneFromJson(json: Record<string, unknown>): GenerationSceneView {
  return {
    sceneId: String(json.sceneId ?? ''),
    status: String(json.status ?? 'queued'),
    outputUri: typeof json.outputUri === 'string' ? json.outputUri : undefined,
    errorMessage:
      typeof json.errorMessage === 'string' ? json.errorMessage : undefined,
  };
}

export function generationRunFromJson(json: Record<string, unknown>): GenerationRunView {
  const run = (json.run as Record<string, unknown> | undefined) ?? {};
  const scenes = ((json.scenes as unknown[] | undefined) ?? [])
    .filter((s): s is Record<string, unknown> => typeof s === 'object' && s !== null)
    .map(sceneFromJson);
  return {
    id: String(run.id ?? ''),
    status: String(run.status ?? 'queued'),
    estimateSatang: Number(run.estimate ?? 0),
    actualSatang: Number(run.actual ?? 0),
    scenes,
  };
}

export async function confirmAndGenerate(input: {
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
    `/v1/projects/${input.projectId}/confirm-and-generate`,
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
  return generationRunFromJson({ run: data, scenes: [] });
}

export async function getRun(runId: string, signal?: AbortSignal): Promise<GenerationRunView> {
  return generationRunFromJson(
    await api.get<Record<string, unknown>>(
      `/v1/generation-runs/${encodeURIComponent(runId)}`,
      signal,
    ),
  );
}

export async function pollRun(runId: string): Promise<GenerationRunView> {
  return generationRunFromJson(
    await api.post<Record<string, unknown>>(`/v1/generation-runs/${runId}/poll`),
  );
}

export async function retryScene(
  runId: string,
  sceneId: string,
): Promise<GenerationRunView> {
  return generationRunFromJson(
    await api.post<Record<string, unknown>>(
      `/v1/generation-runs/${runId}/scenes/${sceneId}/retry`,
    ),
  );
}
