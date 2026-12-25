import { api } from '../../core/api/client';
import { creativePlanFromJson, type CreativePlan } from './creativePlan';

export interface GeneratePreviewInput {
  projectId: string;
  productTitle: string;
  productFacts: string[];
  unknowns: string[];
  brief: string;
  format: string;
  character: string;
  productImages?: string[];
}

export const VIDEO_FORMAT = '9:16' as const;

export function buildPreviewRequest(
  input: Omit<GeneratePreviewInput, 'format'>,
): GeneratePreviewInput {
  return { ...input, format: VIDEO_FORMAT };
}

export async function generatePreview(
  input: GeneratePreviewInput,
  signal?: AbortSignal,
): Promise<CreativePlan> {
  const data = await api.post<Record<string, unknown>>(
    `/v1/projects/${input.projectId}/creative-preview`,
    {
      productTitle: input.productTitle,
      productFacts: input.productFacts,
      unknowns: input.unknowns,
      brief: input.brief,
      format: input.format,
      character: input.character,
      ...(input.productImages && input.productImages.length > 0
        ? { productImages: input.productImages }
        : {}),
    },
    signal,
  );
  return creativePlanFromJson(data);
}

export async function editComponent(input: {
  projectId: string;
  componentId: string;
  content: string;
  expectedVersion: number;
}): Promise<Record<string, unknown>> {
  return api.patch<Record<string, unknown>>(
    `/v1/projects/${input.projectId}/creative-components/${input.componentId}`,
    { content: input.content, expectedVersion: input.expectedVersion },
  );
}

export async function refinePrompt(
  projectId: string,
  feedback: string,
  signal?: AbortSignal,
): Promise<CreativePlan> {
  const data = await api.post<Record<string, unknown>>(
    `/v1/projects/${projectId}/refine`,
    { feedback },
    signal,
  );
  return creativePlanFromJson(data);
}

export async function getEstimate(
  input: {
    projectId: string;
    durationSeconds: number;
    resolution: '480p' | '720p';
  },
  signal?: AbortSignal,
): Promise<number> {
  const params = new URLSearchParams({
    durationSeconds: String(input.durationSeconds),
    resolution: input.resolution,
  });
  const data = await api.get<Record<string, unknown>>(
    `/v1/projects/${input.projectId}/estimate?${params.toString()}`,
    signal,
  );
  return Number(data.estimateSatang ?? 0);
}

export async function approvePlan(projectId: string): Promise<CreativePlan> {
  const data = await api.post<Record<string, unknown>>(
    `/v1/projects/${projectId}/approve`,
  );
  return creativePlanFromJson(data);
}

/// Mirrors backend/internal/domain/creative.go PromptQAReport.
export interface PromptQAIssueView {
  severity: string;
  category: string;
  shot?: string;
  message: string;
  suggestion?: string;
}

export interface PromptQAReportView {
  projectId: string;
  revision: number;
  status: string;
  summary: string;
  issues: PromptQAIssueView[];
  checkedAt: string;
  cached: boolean;
}

export async function getLatestPlan(
  projectId: string,
  signal?: AbortSignal,
): Promise<CreativePlan> {
  const data = await api.get<Record<string, unknown>>(
    `/v1/projects/${encodeURIComponent(projectId)}/creative-plans/latest`,
    signal,
  );
  return creativePlanFromJson(data);
}

export async function checkPromptQA(
  projectId: string,
  revision?: number,
  signal?: AbortSignal,
): Promise<PromptQAReportView> {
  const data = await api.post<Record<string, unknown>>(
    `/v1/projects/${encodeURIComponent(projectId)}/qa-check`,
    revision === undefined ? {} : { revision },
    signal,
  );
  // Go's `omitempty` on PromptQAReport.Issues means a passing report can
  // arrive without the field (or as null) — normalize to an empty array.
  const issues = Array.isArray(data.issues) ? data.issues : [];
  return { ...(data as unknown as PromptQAReportView), issues };
}
