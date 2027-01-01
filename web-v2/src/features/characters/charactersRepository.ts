import { api } from '../../core/api/client';

/// Mirrors backend/internal/domain/character.go.
export interface CharacterAssetView {
  id: string;
  ownerId: string;
  name: string;
  sourceUri: string;
  voiceAudioUri?: string;
  status: string;
  version: number;
  consentVersion?: string;
  consentAcceptedAt?: string;
  createdAt: string;
  updatedAt: string;
  deletedAt?: string | null;
}

export interface CreateCharacterInput {
  name: string;
  sourceUri: string;
  voiceAudioUri?: string;
  consentAccepted: boolean;
  consentVersion: string;
}

export async function listCharacters(signal?: AbortSignal): Promise<CharacterAssetView[]> {
  const data = await api.get<Record<string, unknown>>('/v1/characters', signal);
  const items = (data.characters as unknown[] | undefined) ?? [];
  return items.filter(
    (c): c is CharacterAssetView => typeof c === 'object' && c !== null,
  );
}

export async function createCharacter(input: CreateCharacterInput): Promise<CharacterAssetView> {
  return api.post<CharacterAssetView>('/v1/characters', {
    name: input.name,
    sourceUri: input.sourceUri,
    ...(input.voiceAudioUri ? { voiceAudioUri: input.voiceAudioUri } : {}),
    consentAccepted: input.consentAccepted,
    consentVersion: input.consentVersion,
  });
}

export async function getCharacter(id: string, signal?: AbortSignal): Promise<CharacterAssetView> {
  return api.get<CharacterAssetView>(`/v1/characters/${encodeURIComponent(id)}`, signal);
}

export async function updateCharacter(
  id: string,
  patch: { name?: string; voiceAudioUri?: string },
): Promise<CharacterAssetView> {
  return api.patch<CharacterAssetView>(
    `/v1/characters/${encodeURIComponent(id)}`,
    patch,
  );
}

export async function renameCharacter(id: string, name: string): Promise<CharacterAssetView> {
  return updateCharacter(id, { name });
}

export async function deleteCharacter(id: string): Promise<void> {
  await api.delete<{ ok: boolean }>(`/v1/characters/${encodeURIComponent(id)}`);
}
