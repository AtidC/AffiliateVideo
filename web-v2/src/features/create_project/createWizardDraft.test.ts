import { afterEach, describe, expect, it } from 'vitest';
import { createDefaultCastMember, createDefaultClipAudio } from './createProjectRules';
import {
  clearCreateWizardDraft,
  getCreateWizardDraft,
  hydrateDraftFromPlan,
  saveCreateWizardDraft,
} from './createWizardDraft';

afterEach(() => {
  clearCreateWizardDraft();
});

describe('createWizardDraft', () => {
  it('saves and retrieves draft by projectId', () => {
    saveCreateWizardDraft({
      projectId: 'proj-1',
      product: null,
      productTitle: 'เดรสผ้าฝ้าย',
      titleAutoCleaned: false,
      selectedImageIndexes: [0, 2],
      brief: 'คาเฟ่แสงบ่าย',
      selectedPresetId: 'product-demo',
      briefExpanded: true,
      targetDuration: 15,
      cast: [createDefaultCastMember({ id: 'c1', name: 'มิ้นท์', visualSource: 'saved', imageUrl: 'https://cdn.example.com/c.jpg' })],
      clipAudio: createDefaultClipAudio({ noSpeech: false }),
      videoReferences: [],
      sceneImageUrl: 'https://cdn.example.com/scene.jpg',
      sceneDescription: 'คาเฟ่',
    });

    expect(getCreateWizardDraft('other')).toBeNull();
    const got = getCreateWizardDraft('proj-1');
    expect(got).not.toBeNull();
    expect(got?.selectedImageIndexes).toEqual([0, 2]);
    expect(got?.selectedPresetId).toBe('product-demo');
    expect(got?.sceneImageUrl).toBe('https://cdn.example.com/scene.jpg');
    expect(got?.targetDuration).toBe(15);
  });

  it('hydrates draft cleanly from RestoreFromPlanPayload', () => {
    const draft = hydrateDraftFromPlan({
      projectId: 'proj-2',
      productTitle: 'เซรั่ม',
      productImages: ['https://cdn.example.com/p1.jpg', 'https://cdn.example.com/p2.jpg'],
      characterImageUrl: 'https://cdn.example.com/char.jpg',
      sceneImageUrl: 'https://cdn.example.com/room.jpg',
      sceneDescription: 'ห้องนอนแสงเช้า',
      presetId: 'allure-dance',
      durationSeconds: 18,
      brief: 'เน้นแสงธรรมชาติ',
    });

    expect(draft.projectId).toBe('proj-2');
    expect(draft.product?.images).toEqual([
      'https://cdn.example.com/p1.jpg',
      'https://cdn.example.com/p2.jpg',
    ]);
    expect(draft.selectedImageIndexes).toEqual([0, 1]);
    expect(draft.cast).toHaveLength(1);
    expect(draft.cast[0].imageUrl).toBe('https://cdn.example.com/char.jpg');
    expect(draft.sceneImageUrl).toBe('https://cdn.example.com/room.jpg');
    expect(draft.sceneDescription).toBe('ห้องนอนแสงเช้า');
    expect(draft.selectedPresetId).toBe('allure-dance');
    expect(draft.targetDuration).toBe(18);
    expect(draft.briefExpanded).toBe(true);
  });
});
