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

export async function generatePreview(input: GeneratePreviewInput): Promise<CreativePlan> {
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

export async function approvePlan(projectId: string): Promise<CreativePlan> {
  const data = await api.post<Record<string, unknown>>(
    `/v1/projects/${projectId}/approve`,
  );
  return creativePlanFromJson(data);
}
