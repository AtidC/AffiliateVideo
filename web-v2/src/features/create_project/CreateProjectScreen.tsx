import { useEffect, useMemo, useRef, useState } from 'react';
import { useLocation, useNavigate } from 'react-router-dom';
import { ApiException } from '../../core/api/client';
import { prepareVoiceAudioWav } from '../../core/audio/wavEncoder';
import { Icon } from '../../shared/ui';
import {
  createCharacter,
  listCharacters,
  type CharacterAssetView,
} from '../characters/charactersRepository';
import { CHARACTER_CONSENT_VERSION } from '../characters/characterValidation';
import { usePromptStudio } from '../prompt_studio/PromptStudioContext';
import { generateVideoPrompt, type GeneratePromptInput } from '../prompt_studio/promptRepository';
import {
  deriveVoiceModeFromCast,
  formatSecondsMMSS,
  type BGMMode,
  type CastMemberSpec,
  type CharacterReferenceTrait,
  type ClipAudioSpec,
  type ProductImageEditMode,
  type VideoReferenceItem,
  type VisualSource,
  type VoiceSource,
} from '../prompt_studio/videoPromptPlan';
import { createProject, type ProjectSummary } from '../projects/projectsRepository';
import {
  getCreateWizardDraft,
  hydrateDraftFromPlan,
  saveCreateWizardDraft,
  type CreateWizardDraft,
  type RestoreFromPlanPayload,
} from './createWizardDraft';
import {
  BRIEF_PRESETS,
  type BriefPreset,
  type BriefVisualKey,
} from './briefPresets';
import {
  BGM_MODE_LABELS,
  DEFAULT_CHARACTER_REFERENCE_TRAITS,
  MAX_CAST_MEMBERS,
  MAX_REFERENCE_VIDEOS,
  VOICE_SOURCE_LABELS,
  canSelectMoreProductImages,
  createDefaultCastMember,
  createDefaultClipAudio,
  createPresetCastState,
  hasDisallowedTitleChars,
  hasImageBackedCast,
  isSupportedShopeeSnapshotUrl,
  resolveAutoCharacterName,
  resolveGalleryImageSrc,
  sanitizeShopeeTitle,
  validateCastAndClipAudioSubmission,
  validateProductInputSubmission,
  type DraftCastMember,
  type DraftClipAudio,
} from './createProjectRules';
import { ShopeeSyncCard } from './components/ShopeeSyncCard';
import { ExtensionBanner } from './ExtensionBanner';
import {
  createShopeeExtensionBridge,
  snapshotSignature,
  snapshotToProduct,
  type ShopeeExtensionSnapshot,
} from './extensionBridge';
import {
  detectFacesInImageUrl,
  renderFaceHiddenBlob,
  resolveEffectiveFaceHideMode,
  type FaceHideMode,
  type FaceHidePlan,
} from './faceHideProcessor';
import { filterProductImages } from './imageFilter';
import type { ShopeeProduct } from './shopeeClientExtractor';
import {
  uploadAudioViaPresignedUrl,
  uploadImageViaPresignedUrl,
  uploadVideoViaPresignedUrl,
} from './uploadApi';

interface ProductInputState {
  brief: string;
  cast: DraftCastMember[];
  clipAudio: DraftClipAudio;
  videoReferences: VideoReferenceItem[];
  sceneImageUrl: string | null;
  sceneDescription: string;
  product: ShopeeProduct | null;
  productTitle: string;
  titleAutoCleaned: boolean;
  selectedImageIndexes: Set<number>;
  error: string | null;
  isExtracting: boolean;
  targetDuration: number;
}

const initialState: ProductInputState = {
  brief: '',
  cast: [
    createDefaultCastMember({
      id: 'cast-default-1',
      name: 'ตัวละครหลัก',
      visualSource: 'ai',
      voiceSource: 'ai',
    }),
  ],
  clipAudio: createDefaultClipAudio(),
  videoReferences: [],
  sceneImageUrl: null,
  sceneDescription: '',
  product: null,
  productTitle: '',
  titleAutoCleaned: false,
  selectedImageIndexes: new Set<number>(),
  error: null,
  isExtracting: false,
  targetDuration: 15,
};

export function CreateProjectScreen() {
  const navigate = useNavigate();
  const location = useLocation();
  const preview = usePromptStudio();

  const initialRestoreRef = useRef<{ step: 1 | 2; draft: CreateWizardDraft | null } | null>(null);
  if (initialRestoreRef.current === null) {
    const locState = location.state as {
      step?: number;
      fromPromptProjectId?: string;
      restoreFromPlan?: RestoreFromPlanPayload;
    } | null;
    if (locState?.step === 2) {
      const draft =
        getCreateWizardDraft(locState.fromPromptProjectId) ??
        (locState.restoreFromPlan ? hydrateDraftFromPlan(locState.restoreFromPlan) : null);
      initialRestoreRef.current = { step: 2, draft };
    } else {
      initialRestoreRef.current = { step: 1, draft: null };
    }
  }
  const restoredDraft = initialRestoreRef.current.draft;

  const [state, setState] = useState<ProductInputState>(() =>
    restoredDraft
      ? {
          brief: restoredDraft.brief,
          cast: restoredDraft.cast,
          clipAudio: restoredDraft.clipAudio,
          videoReferences: restoredDraft.videoReferences,
          product: restoredDraft.product,
          productTitle: restoredDraft.productTitle,
          titleAutoCleaned: restoredDraft.titleAutoCleaned,
          selectedImageIndexes: new Set(restoredDraft.selectedImageIndexes),
          error: null,
          isExtracting: false,
          targetDuration: restoredDraft.targetDuration,
          sceneImageUrl: restoredDraft.sceneImageUrl,
          sceneDescription: restoredDraft.sceneDescription,
        }
      : initialState,
  );
  const [wizardStep, setWizardStep] = useState<1 | 2>(initialRestoreRef.current.step);
  const [selectedPresetId, setSelectedPresetId] = useState<string | null>(
    restoredDraft?.selectedPresetId ?? null,
  );
  const [briefExpanded, setBriefExpanded] = useState(restoredDraft?.briefExpanded ?? false);
  const [savedCharacters, setSavedCharacters] = useState<CharacterAssetView[]>([]);
  const [editingCastId, setEditingCastId] = useState<string | null>(null);
  const [galleryIndex, setGalleryIndex] = useState<number | null>(null);
  const [galleryContext, setGalleryContext] = useState<'step1' | 'step2'>('step1');
  const [previewVideoUrl, setPreviewVideoUrl] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const [detectingFaces, setDetectingFaces] = useState(false);
  const [facePlansByUrl, setFacePlansByUrl] = useState<Record<string, FaceHidePlan>>({});
  const [faceModeByUrl, setFaceModeByUrl] = useState<Record<string, FaceHideMode>>({});
  const [processedPreviewByUrl, setProcessedPreviewByUrl] = useState<Record<string, string>>({});

  const extractSeqRef = useRef(0);
  const lastSnapshotKeyRef = useRef('');
  const userEditedTitleRef = useRef(Boolean(restoredDraft));
  const castCustomizedRef = useRef(Boolean(restoredDraft));
  const wizardStepRef = useRef<1 | 2>(wizardStep);
  wizardStepRef.current = wizardStep;
  const stateRef = useRef(state);
  stateRef.current = state;
  const pendingFilesRef = useRef<Map<string, File>>(new Map());
  const uploadedUrlsRef = useRef<Map<string, string>>(new Map());
  const facePlansRef = useRef<Record<string, FaceHidePlan>>({});
  const faceModeRef = useRef<Record<string, FaceHideMode>>({});
  const faceProcessingRef = useRef<Map<string, Promise<Blob>>>(new Map());
  const facePreviewUrlsRef = useRef<Map<string, string>>(new Map());
  const facePreviewModeRef = useRef<Map<string, 'crop_head' | 'blur_face'>>(new Map());
  const castImageFilesRef = useRef<Map<string, File>>(new Map());
  const castImageBlobsRef = useRef<Map<string, string>>(new Map());
  const castAudioFilesRef = useRef<Map<string, File>>(new Map());
  const castAudioBlobsRef = useRef<Map<string, string>>(new Map());
  const savedCharacterIdRef = useRef<Map<string, string>>(new Map());
  const uploadedAudioUrlRef = useRef<Map<string, string>>(new Map());
  const narratorAudioFileRef = useRef<File | null>(null);
  const narratorAudioBlobRef = useRef<string | null>(null);
  const bgmAudioFileRef = useRef<File | null>(null);
  const bgmAudioBlobRef = useRef<string | null>(null);
  const castCharFileInputRef = useRef<HTMLInputElement | null>(null);
  const castAudioInputRef = useRef<HTMLInputElement | null>(null);
  const narratorAudioInputRef = useRef<HTMLInputElement | null>(null);
  const bgmAudioInputRef = useRef<HTMLInputElement | null>(null);
  const sceneImageInputRef = useRef<HTMLInputElement | null>(null);
  const sceneImageFileRef = useRef<File | null>(null);
  const sceneImageBlobRef = useRef<string | null>(null);
  const uploadedSceneImageRef = useRef<Map<string, string>>(new Map());
  const pendingVideoFilesRef = useRef<Map<string, File>>(new Map());
  const uploadedVideoUrlsRef = useRef<Map<string, string>>(new Map());

  useEffect(() => {
    const controller = new AbortController();
    void listCharacters(controller.signal)
      .then((res) => setSavedCharacters(res))
      .catch(() => {});
    return () => controller.abort();
  }, []);

  useEffect(() => {
    const bridge = createShopeeExtensionBridge();
    const disconnect = bridge.connect(
      (snapshot: ShopeeExtensionSnapshot) => {
        if (wizardStepRef.current === 2) return;
        if (!isSupportedShopeeSnapshotUrl(snapshot.url)) {
          lastSnapshotKeyRef.current = '';
          userEditedTitleRef.current = false;
          setState((prev) => ({
            ...prev,
            product: null,
            productTitle: '',
            titleAutoCleaned: false,
            isExtracting: false,
            error: 'รองรับเฉพาะโดเมน Shopee (shopee.co.th / s.shopee.co.th)',
          }));
          return;
        }
        const sig = snapshotSignature(snapshot);
        if (sig === lastSnapshotKeyRef.current) return;
        lastSnapshotKeyRef.current = sig;
        const seq = ++extractSeqRef.current;
        const incoming = snapshotToProduct(snapshot);
        const existing = stateRef.current.product;
        const isSameProduct =
          existing !== null &&
          existing.shopId === incoming.shopId &&
          existing.itemId === incoming.itemId &&
          existing.shopId !== '' &&
          existing.itemId !== '';

        if (isSameProduct) {
          if (incoming.title !== existing.title || (incoming.videos && incoming.videos.length > 0)) {
            const cleanedNext = sanitizeShopeeTitle(incoming.title);
            setState((prev) => {
              if (!prev.product || prev.product.shopId !== incoming.shopId || prev.product.itemId !== incoming.itemId) {
                return prev;
              }
              const seenVids = new Set(prev.product.videos ?? []);
              const extraVids = (incoming.videos ?? []).filter((u) => !seenVids.has(u));
              return {
                ...prev,
                product: {
                  ...prev.product,
                  title: incoming.title,
                  ...(extraVids.length > 0 ? { videos: [...(prev.product.videos ?? []), ...extraVids] } : {}),
                },
                ...(incoming.title !== existing.title && !userEditedTitleRef.current
                  ? { productTitle: cleanedNext, titleAutoCleaned: cleanedNext !== incoming.title.trim() }
                  : {}),
              };
            });
          }
          void filterProductImages(incoming).then((filtered) => {
            if (seq !== extractSeqRef.current) return;
            setState((prev) => {
              if (!prev.product || prev.product.shopId !== filtered.shopId || prev.product.itemId !== filtered.itemId) {
                return prev;
              }
              const seen = new Set(prev.product.images);
              const extras = filtered.images.filter((url) => !seen.has(url));
              if (extras.length === 0) return prev;
              return { ...prev, product: { ...prev.product, images: [...prev.product.images, ...extras] } };
            });
          });
          return;
        }

        const cleanedTitle = sanitizeShopeeTitle(incoming.title);
        userEditedTitleRef.current = false;
        revokePendingBlobs();
        resetFaceHideState();
        setState((prev) => ({
          ...prev,
          product: incoming,
          productTitle: cleanedTitle,
          titleAutoCleaned: cleanedTitle !== incoming.title.trim(),
          isExtracting: true,
          error: null,
          selectedImageIndexes: new Set(),
        }));
        void filterProductImages(incoming).then((filtered) => {
          if (seq !== extractSeqRef.current) return;
          setState((prev) => ({ ...prev, product: filtered, isExtracting: false }));
        });
      },
      (error) => {
        setState((prev) => ({ ...prev, error: `เชื่อมต่อ Chrome Extension ไม่สำเร็จ: ${error}` }));
      },
    );
    return () => {
      disconnect();
      revokePendingBlobs();
      revokeFaceHidePreviewUrls();
      revokeAllCastBlobs();
      revokeNarratorBlob();
      revokeBgmBlob();
      revokeSceneBlob();
      revokeVideoBlobs();
    };
  }, []);

  function revokePendingBlobs() {
    for (const blobUrl of pendingFilesRef.current.keys()) URL.revokeObjectURL(blobUrl);
    pendingFilesRef.current.clear();
    uploadedUrlsRef.current.clear();
  }

  function revokeFacePreviewForUrl(url: string) {
    const existing = facePreviewUrlsRef.current.get(url);
    if (existing) {
      URL.revokeObjectURL(existing);
      facePreviewUrlsRef.current.delete(url);
    }
    facePreviewModeRef.current.delete(url);
  }

  function revokeFaceHidePreviewUrls() {
    for (const objectUrl of facePreviewUrlsRef.current.values()) {
      URL.revokeObjectURL(objectUrl);
    }
    facePreviewUrlsRef.current.clear();
    facePreviewModeRef.current.clear();
    faceProcessingRef.current.clear();
  }

  function resetFaceHideState() {
    revokeFaceHidePreviewUrls();
    facePlansRef.current = {};
    faceModeRef.current = {};
    setFacePlansByUrl({});
    setFaceModeByUrl({});
    setProcessedPreviewByUrl({});
  }

  function ensureFaceHideRendered(
    url: string,
    plan: FaceHidePlan,
    mode: 'crop_head' | 'blur_face',
  ): Promise<Blob> {
    const cacheKey = `${url}#${mode}`;
    const existing = faceProcessingRef.current.get(cacheKey);
    if (existing) return existing;
    const task = renderFaceHiddenBlob(url, plan, mode).catch((err) => {
      faceProcessingRef.current.delete(cacheKey);
      throw err;
    });
    faceProcessingRef.current.set(cacheKey, task);
    return task;
  }

  async function applyFacePreview(
    url: string,
    plan: FaceHidePlan,
    mode: 'crop_head' | 'blur_face',
    seq: number,
  ) {
    try {
      const blob = await ensureFaceHideRendered(url, plan, mode);
      if (seq !== extractSeqRef.current) return;
      const effectiveMode = resolveEffectiveFaceHideMode(
        url,
        { ...facePlansRef.current, [url]: plan },
        stateRef.current.cast,
        faceModeRef.current,
      );
      if (effectiveMode !== mode) return;
      const objectUrl = URL.createObjectURL(blob);
      revokeFacePreviewForUrl(url);
      facePreviewUrlsRef.current.set(url, objectUrl);
      facePreviewModeRef.current.set(url, mode);
      setProcessedPreviewByUrl((prev) => ({ ...prev, [url]: objectUrl }));
    } catch {
      // Graceful fallback: keep original image preview if rendering fails
    }
  }

  function triggerFaceDetection(url: string) {
    const seq = extractSeqRef.current;
    void detectFacesInImageUrl(url).then((plan) => {
      if (seq !== extractSeqRef.current) return;
      if (plan.faces.length === 0) return;
      facePlansRef.current = { ...facePlansRef.current, [url]: plan };
      setFacePlansByUrl((prev) => (prev[url] ? prev : { ...prev, [url]: plan }));
    });
  }

  function handleSetFaceMode(url: string, nextMode: FaceHideMode) {
    const plan = facePlansRef.current[url];
    if (!plan || plan.faces.length === 0) return;
    const resolvedMode: FaceHideMode =
      nextMode === 'crop_head' && !plan.canCropHead ? 'blur_face' : nextMode;
    faceModeRef.current = { ...faceModeRef.current, [url]: resolvedMode };
    setFaceModeByUrl((prev) => ({ ...prev, [url]: resolvedMode }));
    if (resolvedMode === 'original' || resolvedMode === 'none') {
      revokeFacePreviewForUrl(url);
      setProcessedPreviewByUrl((prev) => {
        if (!(url in prev)) return prev;
        const next = { ...prev };
        delete next[url];
        return next;
      });
    }
  }

  function revokeCastImageBlob(castId: string) {
    const existing = castImageBlobsRef.current.get(castId);
    if (existing) {
      URL.revokeObjectURL(existing);
      uploadedUrlsRef.current.delete(existing);
      castImageBlobsRef.current.delete(castId);
    }
    castImageFilesRef.current.delete(castId);
  }

  function revokeCastAudioBlob(castId: string) {
    const existing = castAudioBlobsRef.current.get(castId);
    if (existing) {
      URL.revokeObjectURL(existing);
      uploadedAudioUrlRef.current.delete(existing);
      castAudioBlobsRef.current.delete(castId);
    }
    castAudioFilesRef.current.delete(castId);
  }

  function revokeAllCastBlobs() {
    for (const id of [...castImageBlobsRef.current.keys()]) revokeCastImageBlob(id);
    for (const id of [...castAudioBlobsRef.current.keys()]) revokeCastAudioBlob(id);
  }

  function revokeNarratorBlob() {
    if (narratorAudioBlobRef.current) {
      URL.revokeObjectURL(narratorAudioBlobRef.current);
      uploadedAudioUrlRef.current.delete(narratorAudioBlobRef.current);
      narratorAudioBlobRef.current = null;
    }
    narratorAudioFileRef.current = null;
  }

  function revokeBgmBlob() {
    if (bgmAudioBlobRef.current) {
      URL.revokeObjectURL(bgmAudioBlobRef.current);
      uploadedAudioUrlRef.current.delete(bgmAudioBlobRef.current);
      bgmAudioBlobRef.current = null;
    }
    bgmAudioFileRef.current = null;
  }

  function revokeSceneBlob() {
    if (sceneImageBlobRef.current) {
      URL.revokeObjectURL(sceneImageBlobRef.current);
      uploadedSceneImageRef.current.delete(sceneImageBlobRef.current);
      sceneImageBlobRef.current = null;
    }
    sceneImageFileRef.current = null;
  }

  function handleSceneImageFile(file: File | undefined) {
    if (!file) return;
    const previewUrl = URL.createObjectURL(file);
    revokeSceneBlob();
    sceneImageFileRef.current = file;
    sceneImageBlobRef.current = previewUrl;
    setState((prev) => ({ ...prev, sceneImageUrl: previewUrl, error: null }));
    if (sceneImageInputRef.current) sceneImageInputRef.current.value = '';
  }

  function revokeVideoBlobs() {
    for (const blobUrl of pendingVideoFilesRef.current.keys()) URL.revokeObjectURL(blobUrl);
    pendingVideoFilesRef.current.clear();
    uploadedVideoUrlsRef.current.clear();
  }

  function updateCastMember(castId: string, updater: (member: DraftCastMember) => DraftCastMember) {
    castCustomizedRef.current = true;
    setState((prev) => ({
      ...prev,
      cast: prev.cast.map((member) => (member.id === castId ? updater(member) : member)),
      error: null,
    }));
  }

  function handleAddCastMember() {
    if (stateRef.current.cast.length >= MAX_CAST_MEMBERS) return;
    castCustomizedRef.current = true;
    const nextNum = stateRef.current.cast.length + 1;
    const nextMember = createDefaultCastMember({
      name: nextNum === 2 ? 'คู่สนทนา' : `ตัวละครที่ ${nextNum}`,
      visualSource: 'ai',
      voiceSource: 'ai',
    });
    setState((prev) => ({
      ...prev,
      cast: [...prev.cast, nextMember],
      error: null,
    }));
    setEditingCastId(nextMember.id);
  }

  function handleRemoveCastMember(castId: string) {
    castCustomizedRef.current = true;
    revokeCastImageBlob(castId);
    revokeCastAudioBlob(castId);
    setState((prev) => ({
      ...prev,
      cast: prev.cast.filter((member) => member.id !== castId),
      error: null,
    }));
    setEditingCastId(null);
  }

  function handleCastImageFile(castId: string, file: File | undefined) {
    if (!file) return;
    const previewUrl = URL.createObjectURL(file);
    revokeCastImageBlob(castId);
    castImageFilesRef.current.set(castId, file);
    castImageBlobsRef.current.set(castId, previewUrl);
    updateCastMember(castId, (member) => ({
      ...member,
      visualSource: 'upload',
      characterId: null,
      imageUrl: previewUrl,
      imageFileName: file.name,
    }));
    if (castCharFileInputRef.current) castCharFileInputRef.current.value = '';
  }

  function handleCastAudioFile(castId: string, file: File | undefined) {
    if (!file) return;
    const previewUrl = URL.createObjectURL(file);
    revokeCastAudioBlob(castId);
    castAudioFilesRef.current.set(castId, file);
    castAudioBlobsRef.current.set(castId, previewUrl);
    updateCastMember(castId, (member) => ({
      ...member,
      voiceSource: member.voiceSource === 'ai' ? 'voice_reference' : member.voiceSource,
      audioUrl: previewUrl,
      audioFileName: file.name,
      hasNewAudioFile: true,
      voiceConsent: false,
    }));
    if (castAudioInputRef.current) castAudioInputRef.current.value = '';
  }

  function handleNarratorAudioFile(file: File | undefined) {
    if (!file) return;
    const previewUrl = URL.createObjectURL(file);
    revokeNarratorBlob();
    narratorAudioFileRef.current = file;
    narratorAudioBlobRef.current = previewUrl;
    castCustomizedRef.current = true;
    setState((prev) => ({
      ...prev,
      clipAudio: {
        ...prev.clipAudio,
        narrator: {
          ...prev.clipAudio.narrator,
          enabled: true,
          source: prev.clipAudio.narrator.source === 'ai' ? 'voice_reference' : prev.clipAudio.narrator.source,
          audioUrl: previewUrl,
          audioFileName: file.name,
          hasNewAudioFile: true,
          voiceConsent: false,
        },
      },
      error: null,
    }));
    if (narratorAudioInputRef.current) narratorAudioInputRef.current.value = '';
  }

  function handleBgmAudioFile(file: File | undefined) {
    if (!file) return;
    const previewUrl = URL.createObjectURL(file);
    revokeBgmBlob();
    bgmAudioFileRef.current = file;
    bgmAudioBlobRef.current = previewUrl;
    castCustomizedRef.current = true;
    setState((prev) => ({
      ...prev,
      clipAudio: {
        ...prev.clipAudio,
        bgm: {
          ...prev.clipAudio.bgm,
          mode: 'bgm_reference',
          audioUrl: previewUrl,
          audioFileName: file.name,
          hasNewAudioFile: true,
          voiceConsent: false,
        },
      },
      error: null,
    }));
    if (bgmAudioInputRef.current) bgmAudioInputRef.current.value = '';
  }

  function handleSaveVideoRef(item: VideoReferenceItem) {
    setState((prev) => {
      const existsIdx = prev.videoReferences.findIndex((v) => v.url === item.url);
      if (existsIdx >= 0) {
        return {
          ...prev,
          videoReferences: prev.videoReferences.map((v, i) => (i === existsIdx ? item : v)),
          error: null,
        };
      }
      if (prev.videoReferences.length >= MAX_REFERENCE_VIDEOS) {
        return { ...prev, error: `เลือกวิดีโออ้างอิงได้สูงสุด ${MAX_REFERENCE_VIDEOS} คลิป` };
      }
      return {
        ...prev,
        videoReferences: [...prev.videoReferences, item],
        error: null,
      };
    });
  }

  function handleRemoveVideoRefByUrl(videoUrl: string) {
    setState((prev) => ({
      ...prev,
      videoReferences: prev.videoReferences.filter((v) => v.url !== videoUrl),
    }));
  }

  function handleToggleShopeeVideoRef(videoUrl: string) {
    setState((prev) => {
      if (prev.videoReferences.some((v) => v.url === videoUrl)) {
        return { ...prev, videoReferences: prev.videoReferences.filter((v) => v.url !== videoUrl) };
      }
      if (prev.videoReferences.length >= MAX_REFERENCE_VIDEOS) return prev;
      return {
        ...prev,
        videoReferences: [
          ...prev.videoReferences,
          { url: videoUrl, startSec: 0, endSec: 0, purpose: 'demo_action', note: '', timingHint: '' },
        ],
        error: null,
      };
    });
  }

  function handleFilesSelected(files: File[]) {
    if (files.length === 0) return;
    const product = stateRef.current.product;
    if (!product) return;
    const images = [...product.images];
    const next = new Set(stateRef.current.selectedImageIndexes);
    const urlsToDetect: string[] = [];
    for (const file of files) {
      const blobUrl = URL.createObjectURL(file);
      pendingFilesRef.current.set(blobUrl, file);
      images.push(blobUrl);
      if (canSelectMoreProductImages(next.size)) {
        next.add(images.length - 1);
        urlsToDetect.push(blobUrl);
      }
    }
    setState((prev) => ({ ...prev, product: { ...prev.product!, images }, selectedImageIndexes: next }));
    for (const url of urlsToDetect) triggerFaceDetection(url);
  }

  function toggleImage(index: number) {
    const currentProduct = stateRef.current.product;
    const prevSelected = stateRef.current.selectedImageIndexes;
    const urlToDetect =
      currentProduct &&
      index >= 0 &&
      index < currentProduct.images.length &&
      !prevSelected.has(index) &&
      canSelectMoreProductImages(prevSelected.size)
        ? currentProduct.images[index]
        : null;
    setState((prev) => {
      const next = new Set(prev.selectedImageIndexes);
      if (next.has(index)) next.delete(index);
      else if (canSelectMoreProductImages(next.size)) next.add(index);
      return { ...prev, selectedImageIndexes: next };
    });
    if (urlToDetect) triggerFaceDetection(urlToDetect);
  }

  function setTargetDuration(value: number) {
    if (!Number.isFinite(value)) return;
    setState((prev) => ({ ...prev, targetDuration: Math.min(45, Math.max(2, Math.round(value))) }));
  }

  function handleSelectPreset(preset: BriefPreset) {
    if (selectedPresetId === preset.id) {
      setSelectedPresetId(null);
      return;
    }
    setSelectedPresetId(preset.id);
    setState((prev) => {
      const nextDefaults = castCustomizedRef.current ? null : createPresetCastState(preset.id);
      return {
        ...prev,
        targetDuration: Math.min(45, Math.max(2, preset.recommendedSeconds)),
        ...(nextDefaults ? { cast: nextDefaults.cast, clipAudio: nextDefaults.clipAudio } : {}),
      };
    });
  }

  function selectedImages(): string[] {
    const p = state.product;
    if (!p || p.images.length === 0) return [];
    return [...state.selectedImageIndexes]
      .filter((i) => i >= 0 && i < p.images.length)
      .sort((a, b) => a - b)
      .map((i) => p.images[i]);
  }

  async function handleSubmit() {
    const current = stateRef.current;
    const baseError = validateProductInputSubmission({
      hasProduct: current.product !== null,
      productTitle: current.productTitle,
      selectedImageCount: current.selectedImageIndexes.size,
      characterMode: 'ai',
      faceConsent: false,
      hasCharacterImage: false,
      videoReferences: current.videoReferences,
    });
    if (baseError !== null) {
      setState((prev) => ({ ...prev, error: baseError }));
      return;
    }
    const castError = validateCastAndClipAudioSubmission(current.cast, current.clipAudio);
    if (castError !== null) {
      setState((prev) => ({ ...prev, error: castError }));
      return;
    }

    const chosenImages = selectedImages();
    setSubmitting(true);
    setState((prev) => ({ ...prev, error: null }));

    const needsFaceDetection =
      hasImageBackedCast(current.cast) &&
      current.cast.some(
        (m) =>
          (m.visualSource === 'saved' || m.visualSource === 'upload') &&
          Boolean(m.imageUrl?.trim()) &&
          m.referenceTraits.includes('face'),
      );

    if (needsFaceDetection && chosenImages.length > 0) {
      const seq = extractSeqRef.current;
      setDetectingFaces(true);
      let timeoutId: ReturnType<typeof setTimeout> | undefined;
      try {
        const detectionTask = Promise.allSettled(
          chosenImages.map(async (url) => {
            const plan = await detectFacesInImageUrl(url);
            if (seq === extractSeqRef.current && plan.faces.length > 0) {
              facePlansRef.current = { ...facePlansRef.current, [url]: plan };
            }
            return plan;
          }),
        );
        const timeoutTask = new Promise<void>((resolve) => {
          timeoutId = setTimeout(resolve, 4000);
        });
        await Promise.race([detectionTask, timeoutTask]);
        if (seq === extractSeqRef.current) {
          const snapshotPlans = { ...facePlansRef.current };
          if (Object.keys(snapshotPlans).length > 0) {
            setFacePlansByUrl((prev) => ({ ...prev, ...snapshotPlans }));
          }
        }
      } finally {
        if (timeoutId !== undefined) clearTimeout(timeoutId);
        setDetectingFaces(false);
      }
    }

    const uploadProductImages = async (): Promise<{
      resolvedImages: string[];
      productImageEdits: ProductImageEditMode[];
    }> => {
      try {
        const resolvedEntries = await Promise.all(
          chosenImages.map(async (url): Promise<{ url: string; edit: ProductImageEditMode }> => {
            const plan = facePlansRef.current[url];
            const effectiveMode = resolveEffectiveFaceHideMode(
              url,
              facePlansRef.current,
              current.cast,
              faceModeRef.current,
            );
            if (
              plan &&
              plan.faces.length > 0 &&
              (effectiveMode === 'crop_head' || effectiveMode === 'blur_face')
            ) {
              const cacheKey = `${url}#${effectiveMode}`;
              const cachedProcessed = uploadedUrlsRef.current.get(cacheKey);
              if (cachedProcessed) return { url: cachedProcessed, edit: effectiveMode };
              let processedBlob: Blob | null = null;
              try {
                processedBlob = await ensureFaceHideRendered(url, plan, effectiveMode);
              } catch {
                processedBlob = null;
              }
              if (processedBlob) {
                const publicUrl = await uploadImageViaPresignedUrl(processedBlob, 'image/jpeg');
                uploadedUrlsRef.current.set(cacheKey, publicUrl);
                return { url: publicUrl, edit: effectiveMode };
              }
            }
            const cached = uploadedUrlsRef.current.get(url);
            if (cached) return { url: cached, edit: 'none' };
            const file = pendingFilesRef.current.get(url);
            if (!file) return { url, edit: 'none' };
            const publicUrl = await uploadImageViaPresignedUrl(file, file.type || 'image/jpeg');
            uploadedUrlsRef.current.set(url, publicUrl);
            return { url: publicUrl, edit: 'none' };
          }),
        );
        return {
          resolvedImages: resolvedEntries.map((entry) => entry.url),
          productImageEdits: resolvedEntries.map((entry) => entry.edit),
        };
      } catch (e) {
        throw new Error(
          e instanceof Error ? `อัปโหลดรูปไม่สำเร็จ: ${e.message}` : 'อัปโหลดรูปไม่สำเร็จ',
        );
      }
    };

    const uploadCastMembers = async (): Promise<CastMemberSpec[]> => {
      return Promise.all(
        current.cast.map(async (member, i): Promise<CastMemberSpec> => {
          const uploadMemberImage = async (): Promise<string | undefined> => {
            if (member.visualSource === 'upload' && member.imageUrl) {
              const cached = uploadedUrlsRef.current.get(member.imageUrl);
              if (cached) return cached;
              const imgFile = castImageFilesRef.current.get(member.id);
              if (imgFile) {
                try {
                  const uploadedUrl = await uploadImageViaPresignedUrl(
                    imgFile,
                    imgFile.type || 'image/jpeg',
                  );
                  uploadedUrlsRef.current.set(member.imageUrl, uploadedUrl);
                  return uploadedUrl;
                } catch (e) {
                  throw new Error(
                    e instanceof Error
                      ? `อัปโหลดรูปใบหน้าของ ${member.name} ไม่สำเร็จ: ${e.message}`
                      : 'อัปโหลดรูปใบหน้าไม่สำเร็จ',
                  );
                }
              }
              return member.imageUrl;
            }
            if (member.visualSource === 'saved' && member.imageUrl) {
              return member.imageUrl;
            }
            return undefined;
          };

          const uploadMemberAudio = async (): Promise<string | undefined> => {
            if (!current.clipAudio.noSpeech && member.voiceSource !== 'ai' && member.audioUrl) {
              const cachedAud = uploadedAudioUrlRef.current.get(member.audioUrl);
              if (cachedAud) return cachedAud;
              const audFile = castAudioFilesRef.current.get(member.id);
              if (audFile) {
                try {
                  const prepared = await prepareVoiceAudioWav(audFile);
                  const uploadedUrl = await uploadAudioViaPresignedUrl(prepared.blob);
                  uploadedAudioUrlRef.current.set(member.audioUrl, uploadedUrl);
                  return uploadedUrl;
                } catch (e) {
                  throw new Error(
                    e instanceof Error
                      ? `อัปโหลดไฟล์เสียงของ ${member.name} ไม่สำเร็จ: ${e.message}`
                      : 'อัปโหลดไฟล์เสียงไม่สำเร็จ',
                  );
                }
              }
              if (!member.audioUrl.startsWith('blob:')) {
                return member.audioUrl;
              }
            }
            return undefined;
          };

          const [resolvedImg, resolvedAudio] = await Promise.all([
            uploadMemberImage(),
            uploadMemberAudio(),
          ]);

          let resolvedCharId: string | undefined =
            member.visualSource === 'saved' ? member.characterId ?? undefined : undefined;
          if (member.visualSource === 'upload' && resolvedImg && member.faceConsent) {
            const cachedCharId = savedCharacterIdRef.current.get(resolvedImg);
            if (cachedCharId) {
              resolvedCharId = cachedCharId;
            } else {
              try {
                // Save strictly THIS character's image and OWN audio (never narrator/BGM/another cast member's audio).
                const created = await createCharacter({
                  name: resolveAutoCharacterName(
                    member.name,
                    castImageFilesRef.current.get(member.id)?.name,
                  ),
                  sourceUri: resolvedImg,
                  voiceAudioUri: resolvedAudio,
                  consentAccepted: true,
                  consentVersion: CHARACTER_CONSENT_VERSION,
                });
                savedCharacterIdRef.current.set(resolvedImg, created.id);
                resolvedCharId = created.id;
                setSavedCharacters((prev) =>
                  prev.some((c) => c.id === created.id) ? prev : [created, ...prev],
                );
              } catch {
                // Non-blocking
              }
            }
          }

          return {
            id: member.id,
            name: member.name.trim() || `ตัวละครที่ ${i + 1}`,
            visualSource: member.visualSource,
            ...(member.visualSource === 'ai' && member.visualTraits.trim()
              ? { visualTraits: member.visualTraits.trim() }
              : {}),
            ...(member.visualSource === 'saved' || member.visualSource === 'upload'
              ? { referenceTraits: [...member.referenceTraits] }
              : {}),
            ...(resolvedCharId ? { characterId: resolvedCharId } : {}),
            ...(member.visualSource !== 'offscreen' && resolvedImg ? { imageUrl: resolvedImg } : {}),
            voiceSource: current.clipAudio.noSpeech ? 'ai' : member.voiceSource,
            ...(!current.clipAudio.noSpeech &&
            member.voiceSource === 'ai' &&
            member.voiceTraits.trim()
              ? { voiceTraits: member.voiceTraits.trim() }
              : {}),
            ...(resolvedAudio ? { audioUrl: resolvedAudio } : {}),
          };
        }),
      );
    };

    const uploadNarratorAudio = async (): Promise<string | undefined> => {
      if (
        !current.clipAudio.noSpeech &&
        current.clipAudio.narrator.enabled &&
        current.clipAudio.narrator.source !== 'ai' &&
        current.clipAudio.narrator.audioUrl
      ) {
        const cached = uploadedAudioUrlRef.current.get(current.clipAudio.narrator.audioUrl);
        if (cached) return cached;
        if (narratorAudioFileRef.current) {
          try {
            const prepared = await prepareVoiceAudioWav(narratorAudioFileRef.current);
            const uploadedUrl = await uploadAudioViaPresignedUrl(prepared.blob);
            uploadedAudioUrlRef.current.set(current.clipAudio.narrator.audioUrl, uploadedUrl);
            return uploadedUrl;
          } catch (e) {
            throw new Error(
              e instanceof Error
                ? `อัปโหลดเสียงผู้บรรยายไม่สำเร็จ: ${e.message}`
                : 'อัปโหลดเสียงผู้บรรยายไม่สำเร็จ',
            );
          }
        }
        if (!current.clipAudio.narrator.audioUrl.startsWith('blob:')) {
          return current.clipAudio.narrator.audioUrl;
        }
      }
      return undefined;
    };

    const uploadBgmAudio = async (): Promise<string | undefined> => {
      if (current.clipAudio.bgm.mode === 'bgm_reference' && current.clipAudio.bgm.audioUrl) {
        const cached = uploadedAudioUrlRef.current.get(current.clipAudio.bgm.audioUrl);
        if (cached) return cached;
        if (bgmAudioFileRef.current) {
          try {
            const prepared = await prepareVoiceAudioWav(bgmAudioFileRef.current);
            const uploadedUrl = await uploadAudioViaPresignedUrl(prepared.blob);
            uploadedAudioUrlRef.current.set(current.clipAudio.bgm.audioUrl, uploadedUrl);
            return uploadedUrl;
          } catch (e) {
            throw new Error(
              e instanceof Error
                ? `อัปโหลดไฟล์เพลงประกอบไม่สำเร็จ: ${e.message}`
                : 'อัปโหลดไฟล์เพลงประกอบไม่สำเร็จ',
            );
          }
        }
        if (!current.clipAudio.bgm.audioUrl.startsWith('blob:')) {
          return current.clipAudio.bgm.audioUrl;
        }
      }
      return undefined;
    };

    const uploadVideoRefs = async (): Promise<VideoReferenceItem[]> => {
      if (current.videoReferences.length === 0) return [];
      try {
        return await Promise.all(
          current.videoReferences.map(async (vr) => {
            const cached = uploadedVideoUrlsRef.current.get(vr.url);
            if (cached) return { ...vr, url: cached };
            const file = pendingVideoFilesRef.current.get(vr.url);
            if (!file) return vr;
            const publicUrl = await uploadVideoViaPresignedUrl(file);
            uploadedVideoUrlsRef.current.set(vr.url, publicUrl);
            return { ...vr, url: publicUrl };
          }),
        );
      } catch (e) {
        throw new Error(
          e instanceof Error
            ? `อัปโหลดวิดีโออ้างอิงไม่สำเร็จ: ${e.message}`
            : 'อัปโหลดวิดีโออ้างอิงไม่สำเร็จ',
        );
      }
    };

    const uploadSceneImage = async (): Promise<string | undefined> => {
      if (!current.sceneImageUrl) return undefined;
      const cached = uploadedSceneImageRef.current.get(current.sceneImageUrl);
      if (cached) return cached;
      if (sceneImageFileRef.current) {
        try {
          const sceneFile = sceneImageFileRef.current;
          const uploadedUrl = await uploadImageViaPresignedUrl(
            sceneFile,
            sceneFile.type || 'image/jpeg',
          );
          uploadedSceneImageRef.current.set(current.sceneImageUrl, uploadedUrl);
          return uploadedUrl;
        } catch (e) {
          throw new Error(
            e instanceof Error
              ? `อัปโหลดรูปฉากไม่สำเร็จ: ${e.message}`
              : 'อัปโหลดรูปฉากไม่สำเร็จ',
          );
        }
      }
      if (!current.sceneImageUrl.startsWith('blob:')) {
        return current.sceneImageUrl;
      }
      return undefined;
    };

    let resolvedImages: string[];
    let productImageEdits: ProductImageEditMode[];
    let resolvedCast: CastMemberSpec[];
    let resolvedNarratorAudio: string | undefined;
    let resolvedBgmAudio: string | undefined;
    let resolvedVideoReferences: VideoReferenceItem[];
    let resolvedSceneImageUrl: string | undefined;
    try {
      const [
        productResult,
        castResult,
        narratorResult,
        bgmResult,
        videoResult,
        sceneResult,
      ] = await Promise.all([
        uploadProductImages(),
        uploadCastMembers(),
        uploadNarratorAudio(),
        uploadBgmAudio(),
        uploadVideoRefs(),
        uploadSceneImage(),
      ]);
      resolvedImages = productResult.resolvedImages;
      productImageEdits = productResult.productImageEdits;
      resolvedCast = castResult;
      resolvedNarratorAudio = narratorResult;
      resolvedBgmAudio = bgmResult;
      resolvedVideoReferences = videoResult;
      resolvedSceneImageUrl = sceneResult;
    } catch (e) {
      setSubmitting(false);
      setState((prev) => ({
        ...prev,
        error: e instanceof Error ? e.message : 'อัปโหลดไฟล์ไม่สำเร็จ',
      }));
      return;
    }

    const resolvedClipAudio: ClipAudioSpec = {
      noSpeech: current.clipAudio.noSpeech,
      narrator: {
        enabled: !current.clipAudio.noSpeech && current.clipAudio.narrator.enabled,
        source:
          !current.clipAudio.noSpeech && current.clipAudio.narrator.enabled
            ? current.clipAudio.narrator.source
            : 'ai',
        ...(!current.clipAudio.noSpeech &&
        current.clipAudio.narrator.enabled &&
        current.clipAudio.narrator.source === 'ai' &&
        current.clipAudio.narrator.voiceTraits.trim()
          ? { voiceTraits: current.clipAudio.narrator.voiceTraits.trim() }
          : {}),
        ...(resolvedNarratorAudio ? { audioUrl: resolvedNarratorAudio } : {}),
      },
      bgm: {
        mode: current.clipAudio.bgm.mode,
        ...(current.clipAudio.bgm.mode === 'ai' && current.clipAudio.bgm.prompt.trim()
          ? { prompt: current.clipAudio.bgm.prompt.trim() }
          : {}),
        ...(resolvedBgmAudio ? { audioUrl: resolvedBgmAudio } : {}),
      },
    };

    const firstOnScreenChar = resolvedCast.find((m) => m.visualSource !== 'offscreen' && m.imageUrl);
    const firstOnScreenCharId = resolvedCast.find((m) => m.visualSource !== 'offscreen' && m.characterId)?.characterId;
    const voiceMode = deriveVoiceModeFromCast(resolvedCast, resolvedClipAudio);
    const legacyVoiceUrls: string[] = [];
    if (!resolvedClipAudio.noSpeech) {
      for (const m of resolvedCast) {
        if (m.voiceSource !== 'ai' && m.audioUrl) {
          legacyVoiceUrls.push(m.audioUrl);
        }
      }
      if (resolvedClipAudio.narrator.enabled && resolvedClipAudio.narrator.source !== 'ai' && resolvedClipAudio.narrator.audioUrl) {
        legacyVoiceUrls.push(resolvedClipAudio.narrator.audioUrl);
      }
    }
    const effectiveVoiceUrl = legacyVoiceUrls[0] ?? null;
    const effectiveSecondaryVoiceUrl = legacyVoiceUrls[1] ?? null;
    const activePresetForSubmit = BRIEF_PRESETS.find((p) => p.id === selectedPresetId) ?? null;
    const effectivePresetId = activePresetForSubmit?.id ?? '';
    const effectiveArchetype = activePresetForSubmit?.archetype ?? (voiceMode === 'none' ? 'visual_asmr' : 'presenter');

    let project: ProjectSummary;
    try {
      project = await createProject({
        productUrl:
          current.product?.shopId && current.product?.itemId
            ? `https://shopee.co.th/product/${current.product.shopId}/${current.product.itemId}`
            : '',
        productTitle: current.productTitle.trim(),
        referenceImages: resolvedImages,
        brief: current.brief,
        format: '9:16',
        characterId: firstOnScreenCharId,
        voiceAudioUrl: effectiveVoiceUrl ?? undefined,
      });
    } catch (e) {
      setSubmitting(false);
      setState((prev) => ({
        ...prev,
        error: e instanceof ApiException ? e.message : 'สร้างโปรเจกต์ไม่สำเร็จ',
      }));
      return;
    }

    const controller = new AbortController();
    preview.registerPromptAbort(controller);
    const cleanTitle = current.productTitle.trim();
    preview.beginPromptGeneration(
      resolvedImages,
      firstOnScreenChar?.imageUrl ?? null,
      cleanTitle,
      effectiveVoiceUrl,
      voiceMode,
      effectiveSecondaryVoiceUrl,
      resolvedVideoReferences,
      resolvedCast,
      resolvedClipAudio,
    );
    preview.setGenerationSettings(current.targetDuration, preview.resolution);
    saveCreateWizardDraft({
      projectId: project.id,
      product: current.product
        ? { ...current.product, images: resolvedImages }
        : {
            shopId: '',
            itemId: '',
            title: cleanTitle,
            images: resolvedImages,
            media: resolvedImages.map((url) => ({ hash: url, url })),
          },
      productTitle: cleanTitle,
      titleAutoCleaned: current.titleAutoCleaned,
      selectedImageIndexes: resolvedImages.map((_, idx) => idx),
      brief: current.brief,
      selectedPresetId: effectivePresetId || null,
      briefExpanded: briefExpanded || Boolean(current.brief.trim()),
      targetDuration: current.targetDuration,
      cast: resolvedCast.map((m, idx) =>
        createDefaultCastMember({
          id: m.id || `cast-saved-${idx + 1}`,
          name: m.name,
          visualSource: m.visualSource,
          characterId: m.characterId ?? null,
          imageUrl: m.imageUrl ?? null,
          visualTraits: m.visualTraits ?? '',
          referenceTraits:
            m.referenceTraits && m.referenceTraits.length > 0
              ? [...m.referenceTraits]
              : [...DEFAULT_CHARACTER_REFERENCE_TRAITS],
          faceConsent: m.visualSource === 'upload' && Boolean(m.imageUrl),
          voiceSource: m.voiceSource,
          voiceTraits: m.voiceTraits ?? '',
          audioUrl: m.audioUrl ?? null,
          hasNewAudioFile: false,
          voiceConsent: false,
        }),
      ),
      clipAudio: createDefaultClipAudio({
        noSpeech: Boolean(resolvedClipAudio.noSpeech),
        narrator: {
          enabled: resolvedClipAudio.narrator.enabled,
          source: resolvedClipAudio.narrator.source,
          voiceTraits: resolvedClipAudio.narrator.voiceTraits ?? '',
          audioUrl: resolvedClipAudio.narrator.audioUrl ?? null,
          hasNewAudioFile: false,
          voiceConsent: false,
        },
        bgm: {
          mode: resolvedClipAudio.bgm.mode,
          prompt: resolvedClipAudio.bgm.prompt ?? '',
          audioUrl: resolvedClipAudio.bgm.audioUrl ?? null,
          hasNewAudioFile: false,
          voiceConsent: false,
        },
      }),
      videoReferences: resolvedVideoReferences,
      sceneImageUrl: resolvedSceneImageUrl ?? null,
      sceneDescription: current.sceneDescription,
    });
    navigate(`/projects/${encodeURIComponent(project.id)}/prompt`, {
      state: { from: '/create' },
    });

    const hasAnyProductImageEdit = productImageEdits.some((edit) => edit !== 'none');
    const promptInput: GeneratePromptInput = {
      projectId: project.id,
      productTitle: cleanTitle,
      productFacts: [],
      unknowns: [],
      brief: current.brief,
      format: '9:16',
      character:
        resolvedCast.length === 0
          ? 'No on-screen presenter (product-focused / hands-only visual demo).'
          : resolvedCast.map((m) => `${m.name} (${m.visualSource})`).join('; '),
      productImages: resolvedImages,
      ...(hasAnyProductImageEdit ? { productImageEdits } : {}),
      durationSeconds: current.targetDuration,
      characterImageUrl: firstOnScreenChar?.imageUrl,
      voiceAudioUrl: effectiveVoiceUrl ?? undefined,
      secondaryVoiceAudioUrl: effectiveSecondaryVoiceUrl ?? undefined,
      voiceMode,
      cast: resolvedCast,
      clipAudio: resolvedClipAudio,
      presetId: effectivePresetId || undefined,
      archetype: effectiveArchetype,
      videoReferences: resolvedVideoReferences.length > 0 ? resolvedVideoReferences : undefined,
      ...(resolvedSceneImageUrl ? { sceneImageUrl: resolvedSceneImageUrl } : {}),
      ...(current.sceneDescription.trim()
        ? { sceneDescription: current.sceneDescription.trim() }
        : {}),
    };
    preview.setLastGenerateInput(promptInput);

    try {
      const plan = await generateVideoPrompt(promptInput, controller.signal);
      preview.completePromptGeneration(plan);
    } catch (e) {
      if (e instanceof DOMException && e.name === 'AbortError') return;
      preview.failPromptGeneration(
        e instanceof ApiException ? e.message : 'สร้าง Video Prompt ไม่สำเร็จ กรุณาลองอีกครั้ง',
      );
    } finally {
      setDetectingFaces(false);
      setSubmitting(false);
    }
  }

  const product = state.product;
  const selectedProductUrls = useMemo(() => {
    if (!product || product.images.length === 0) return [];
    return [...state.selectedImageIndexes]
      .filter((i) => i >= 0 && i < product.images.length)
      .sort((a, b) => a - b)
      .map((i) => product.images[i]);
  }, [product, state.selectedImageIndexes]);

  const faceStatusSummary = useMemo(() => {
    if (!hasImageBackedCast(state.cast)) {
      return { visible: false, detectedCount: 0, hiddenCount: 0, firstFaceIndex: -1 };
    }
    let detectedCount = 0;
    let hiddenCount = 0;
    let firstFaceIndex = -1;
    selectedProductUrls.forEach((url, idx) => {
      const plan = facePlansByUrl[url];
      if (!plan || plan.faces.length === 0) return;
      detectedCount += 1;
      if (firstFaceIndex === -1) firstFaceIndex = idx;
      const mode = resolveEffectiveFaceHideMode(url, facePlansByUrl, state.cast, faceModeByUrl);
      if (mode === 'crop_head' || mode === 'blur_face') {
        hiddenCount += 1;
      }
    });
    return {
      visible: detectedCount > 0,
      detectedCount,
      hiddenCount,
      firstFaceIndex,
    };
  }, [selectedProductUrls, facePlansByUrl, state.cast, faceModeByUrl]);

  useEffect(() => {
    const selectedSet = new Set(selectedProductUrls);
    const urlsToRevoke: string[] = [];
    for (const url of facePreviewUrlsRef.current.keys()) {
      const effectiveMode = resolveEffectiveFaceHideMode(
        url,
        facePlansByUrl,
        state.cast,
        faceModeByUrl,
      );
      if (
        !selectedSet.has(url) ||
        (effectiveMode !== 'crop_head' && effectiveMode !== 'blur_face')
      ) {
        urlsToRevoke.push(url);
      }
    }
    if (urlsToRevoke.length > 0) {
      for (const url of urlsToRevoke) {
        revokeFacePreviewForUrl(url);
      }
      setProcessedPreviewByUrl((prev) => {
        let changed = false;
        const next = { ...prev };
        for (const url of urlsToRevoke) {
          if (url in next) {
            delete next[url];
            changed = true;
          }
        }
        return changed ? next : prev;
      });
    }

    if (wizardStep !== 2) return;
    const seq = extractSeqRef.current;
    for (const url of selectedProductUrls) {
      const plan = facePlansByUrl[url];
      if (!plan || plan.faces.length === 0) continue;
      const effectiveMode = resolveEffectiveFaceHideMode(
        url,
        facePlansByUrl,
        state.cast,
        faceModeByUrl,
      );
      if (effectiveMode !== 'crop_head' && effectiveMode !== 'blur_face') continue;
      if (
        facePreviewUrlsRef.current.has(url) &&
        facePreviewModeRef.current.get(url) === effectiveMode
      ) {
        continue;
      }
      void applyFacePreview(url, plan, effectiveMode, seq);
    }
  }, [wizardStep, selectedProductUrls, facePlansByUrl, state.cast, faceModeByUrl]);

  const canProceedStep1 =
    product !== null &&
    state.selectedImageIndexes.size > 0 &&
    state.productTitle.trim().length > 0 &&
    !hasDisallowedTitleChars(state.productTitle);
  const editingCast = editingCastId ? state.cast.find((m) => m.id === editingCastId) ?? null : null;

  return (
    <div className="m-screen">
      <header className="m-topbar">
        <button
          type="button"
          className="m-icon-btn plain"
          aria-label={wizardStep === 1 ? 'ปิด' : 'ย้อนกลับ'}
          onClick={() => (wizardStep === 1 ? navigate('/videos') : setWizardStep(1))}
        >
          {wizardStep === 1 ? (
            <Icon name="x" size={20} />
          ) : (
            <Icon name="chevronLeft" size={20} />
          )}
        </button>
        <div className="m-step-dots" aria-label={`ขั้นตอนที่ ${wizardStep} จาก 3`}>
          <i className={wizardStep === 1 ? 'active' : 'done'} />
          <i className={wizardStep === 2 ? 'active' : ''} />
          <i />
        </div>
        <span style={{ width: 34 }} aria-hidden="true" />
      </header>

      {wizardStep === 1 ? (
        <>
          <div className="m-scroll m-scroll--with-cta">
            <div
              style={{
                display: 'flex',
                alignItems: 'center',
                justifyContent: 'space-between',
                gap: 10,
                marginBottom: 10,
              }}
            >
              <h1 className="m-topbar-title" style={{ flexShrink: 0 }}>สินค้า</h1>
              {product !== null ? (
                <span
                  style={{
                    fontSize: 12,
                    fontWeight: 700,
                    color: '#34c759',
                    textAlign: 'right',
                  }}
                >
                  เชื่อมกับสินค้าใน shopee แล้ว
                </span>
              ) : (
                <span
                  style={{
                    fontSize: 11.5,
                    color: '#9898a0',
                    textAlign: 'right',
                    lineHeight: 1.3,
                  }}
                >
                  ระบบจะดึงสินค้าเข้ามา อัตโนมัติ เมื่อเปิดดูสินค้าใน shopee
                </span>
              )}
            </div>
            <ExtensionBanner />
            <ShopeeSyncCard
              product={product}
              productTitle={state.productTitle}
              titleAutoCleaned={state.titleAutoCleaned}
              onTitleChange={(nextTitle) => {
                userEditedTitleRef.current = true;
                setState((prev) => ({ ...prev, productTitle: nextTitle, titleAutoCleaned: false }));
              }}
              extracting={state.isExtracting}
              error={state.error}
              selectedIndexes={state.selectedImageIndexes}
              onToggleImage={toggleImage}
              onOpenLightbox={(index) => {
                setGalleryContext('step1');
                setGalleryIndex(index);
              }}
              videoReferences={state.videoReferences}
              onToggleVideo={handleToggleShopeeVideoRef}
              onOpenVideoPreview={setPreviewVideoUrl}
              onFilesSelected={handleFilesSelected}
            />
          </div>
          <div className="m-sticky-cta">
            <button
              type="button"
              className="m-cta-lg"
              disabled={!canProceedStep1}
              onClick={() => setWizardStep(2)}
            >
              ถัดไป
            </button>
          </div>
        </>
      ) : (
        <>
          <div className="m-scroll m-scroll--with-cta">
            <div
              style={{
                display: 'flex',
                alignItems: 'center',
                justifyContent: 'space-between',
                gap: 10,
                marginBottom: 10,
              }}
            >
              <h1 className="m-topbar-title" style={{ flexShrink: 0 }}>สไตล์</h1>
              <button
                type="button"
                style={{ background: 'none', border: 'none', color: '#ffc400', fontSize: 12, fontWeight: 600, cursor: 'pointer', padding: 0 }}
                onClick={() => setBriefExpanded((v) => !v)}
              >
                {briefExpanded ? 'ซ่อนบรีฟ' : '+ บรีฟเพิ่มเติม'}
              </button>
            </div>
            <div className="style-preset-strip">
              {BRIEF_PRESETS.map((preset) => {
                const active = selectedPresetId === preset.id;
                return (
                  <button
                    key={preset.id}
                    type="button"
                    aria-pressed={active}
                    className={`style-preset-card${active ? ' style-preset-card--active' : ''}`}
                    onClick={() => handleSelectPreset(preset)}
                  >
                    <span className="style-preset-card__bg" aria-hidden="true">
                      <StylePresetArtwork visualKey={preset.visualKey} />
                    </span>
                    <span className="style-preset-card__scrim" aria-hidden="true" />
                    <span className="style-preset-card__check" aria-hidden="true">
                      {active ? '✓' : ''}
                    </span>
                    <span className="style-preset-card__label">{preset.shortLabel}</span>
                  </button>
                );
              })}
            </div>
            {briefExpanded && (
              <textarea
                className="m-field-input"
                rows={2}
                style={{ marginTop: 8 }}
                placeholder="บอกแนวคลิปเพิ่มเติม..."
                value={state.brief}
                onChange={(e) => setState((prev) => ({ ...prev, brief: e.target.value }))}
              />
            )}

            <div className="m-section-head">
              ความยาว <span className="m-dur-val">{state.targetDuration} วินาที</span>
            </div>
            <div className="m-dur-card">
              <input
                className="studio-range"
                type="range"
                min={2}
                max={45}
                value={state.targetDuration}
                onChange={(e) => setTargetDuration(Number(e.target.value))}
                aria-label="ความยาวคลิปเป็นวินาที"
              />
              <div className="m-dur-ticks">
                <span>2s</span>
                <span>15s</span>
                <span>30s</span>
                <span>45s</span>
              </div>
            </div>

            <div className="m-section-head">
              ตัวละคร <span>{state.cast.length}/{MAX_CAST_MEMBERS}</span>
            </div>
            <div className="m-cast-box">
              <div className="m-cast-row">
                {state.cast.length === 0 ? (
                  <div className="m-cast-empty">ไม่มีคนในจอ</div>
                ) : (
                  state.cast.map((member) => {
                    const hasBoundVoice =
                      member.voiceSource !== 'ai' && Boolean(member.audioUrl);
                    return (
                      <button
                        key={member.id}
                        type="button"
                        className="m-cast-card"
                        onClick={() => setEditingCastId(member.id)}
                      >
                        <span className="m-cast-avatar">
                          {member.visualSource === 'offscreen' ? (
                            <Icon name="mic" size={24} />
                          ) : (member.visualSource === 'saved' || member.visualSource === 'upload') && member.imageUrl ? (
                            <img src={member.imageUrl} alt={member.name} />
                          ) : (
                            <span>AI</span>
                          )}
                        </span>
                        {hasBoundVoice && (
                          <span className="m-cast-mic-dot" aria-label="มีไฟล์เสียงผูกอยู่">
                            <Icon name="mic" size={10} />
                          </span>
                        )}
                        <div className="m-cast-name">{member.name || 'ตัวละคร'}</div>
                      </button>
                    );
                  })
                )}
                {state.cast.length < MAX_CAST_MEMBERS && (
                  <button
                    type="button"
                    className="m-cast-add-card"
                    onClick={handleAddCastMember}
                  >
                    <span className="m-cast-add-icon" aria-hidden="true">+</span>
                    <span>เพิ่ม</span>
                  </button>
                )}
              </div>
            </div>
            {faceStatusSummary.visible && (
              <div className="m-face-status-strip" role="status" aria-live="polite">
                <span className="m-face-status-strip__text">
                  {faceStatusSummary.hiddenCount > 0
                    ? `ซ่อนหน้านางแบบบนรูปสินค้า ${faceStatusSummary.hiddenCount} รูปตามการตั้งค่าตัวละคร`
                    : `พบบุคคลบนรูปสินค้า ${faceStatusSummary.detectedCount} รูป (ใช้ต้นฉบับ)`}
                </span>
                <button
                  type="button"
                  className="m-face-status-strip__btn"
                  onClick={() => {
                    setGalleryContext('step2');
                    setGalleryIndex(
                      faceStatusSummary.firstFaceIndex >= 0 ? faceStatusSummary.firstFaceIndex : 0,
                    );
                  }}
                >
                  ปรับรายรูป ›
                </button>
              </div>
            )}

            <div className="m-section-head">
              ฉาก / สถานที่
              <span className="m-scene-badge">
                {state.sceneImageUrl || state.sceneDescription.trim() ? 'กำหนดเอง' : 'AI ออกแบบเอง'}
              </span>
            </div>
            <div className="m-scene-card">
              <input
                ref={sceneImageInputRef}
                type="file"
                accept="image/jpeg,image/png,image/webp"
                hidden
                onChange={(e) => handleSceneImageFile(e.target.files?.[0])}
              />
              <div className="m-scene-thumb-wrap">
                <button
                  type="button"
                  className={`m-scene-thumb-btn${state.sceneImageUrl ? ' has-img' : ''}`}
                  aria-label={state.sceneImageUrl ? 'เปลี่ยนรูปฉาก' : 'อัปโหลดรูปฉาก'}
                  title={state.sceneImageUrl ? 'แตะเพื่อเปลี่ยนรูปฉาก' : 'อัปโหลดรูปฉาก (ไม่บังคับ)'}
                  onClick={() => sceneImageInputRef.current?.click()}
                >
                  {state.sceneImageUrl ? (
                    <img
                      src={state.sceneImageUrl}
                      alt="รูปฉากอ้างอิง"
                      className="m-scene-thumb-img"
                    />
                  ) : (
                    <Icon name="upload" size={18} />
                  )}
                </button>
                {state.sceneImageUrl && (
                  <button
                    type="button"
                    className="m-scene-thumb-clear"
                    aria-label="ลบรูปฉาก"
                    onClick={() => {
                      revokeSceneBlob();
                      setState((prev) => ({ ...prev, sceneImageUrl: null }));
                    }}
                  >
                    <Icon name="x" size={11} />
                  </button>
                )}
              </div>
              <input
                type="text"
                className="m-field-input m-scene-input"
                placeholder="ระบุฉากเอง หรือเว้นว่างให้ AI คิดเอง"
                value={state.sceneDescription}
                onChange={(e) =>
                  setState((prev) => ({ ...prev, sceneDescription: e.target.value }))
                }
              />
            </div>

            <div className="m-section-head">
              เสียงบรรยาย &amp; เพลงประกอบ
            </div>
            <div className="m-clip-audio-card">
              <div className="m-toggle-row" style={{ padding: 0, background: 'transparent' }}>
                <div>
                  <div style={{ fontSize: 13, fontWeight: 700, color: '#f5f5f7' }}>
                    ไม่มีเสียงคนพูดทั้งคลิป
                  </div>
                  <div style={{ fontSize: 11, color: '#9898a0' }}>
                    {state.clipAudio.noSpeech
                      ? 'เน้นภาพ / SFX / เพลง — ไปพากย์เองใน Editor ได้'
                      : 'ปิดไว้เพื่อให้ AI หรือไฟล์เสียงพากย์/พูดได้'}
                  </div>
                </div>
                <button
                  type="button"
                  role="switch"
                  aria-checked={state.clipAudio.noSpeech}
                  aria-label="ไม่มีเสียงคนพูดทั้งคลิป"
                  className={`m-switch${state.clipAudio.noSpeech ? ' on' : ''}`}
                  onClick={() => {
                    castCustomizedRef.current = true;
                    setState((prev) => ({
                      ...prev,
                      clipAudio: {
                        ...prev.clipAudio,
                        noSpeech: !prev.clipAudio.noSpeech,
                      },
                      error: null,
                    }));
                  }}
                />
              </div>

              <div className="m-clip-audio-divider" />

              {state.clipAudio.noSpeech ? (
                <div style={{ fontSize: 11.5, color: '#9898a0', lineHeight: 1.45 }}>
                  ไม่สร้างเสียงคนพูดทั้งคลิป (เน้นภาพ / SFX / เพลง — ไปพากย์เองใน Editor ได้)
                </div>
              ) : (
                <>
                  <div className="m-toggle-row" style={{ padding: 0, background: 'transparent' }}>
                    <div>
                      <div style={{ fontSize: 13, fontWeight: 700, color: '#f5f5f7' }}>
                        เสียงผู้บรรยาย (Narrator)
                      </div>
                      <div style={{ fontSize: 11, color: '#9898a0' }}>
                        เสียงพากย์ทับภาพ แยกจากตัวละครในจอ
                      </div>
                    </div>
                    <button
                      type="button"
                      role="switch"
                      aria-checked={state.clipAudio.narrator.enabled}
                      aria-label="เปิดปิดเสียงผู้บรรยาย"
                      className={`m-switch${state.clipAudio.narrator.enabled ? ' on' : ''}`}
                      onClick={() => {
                        castCustomizedRef.current = true;
                        setState((prev) => ({
                          ...prev,
                          clipAudio: {
                            ...prev.clipAudio,
                            narrator: {
                              ...prev.clipAudio.narrator,
                              enabled: !prev.clipAudio.narrator.enabled,
                            },
                          },
                          error: null,
                        }));
                      }}
                    />
                  </div>

                  {state.clipAudio.narrator.enabled && (
                <div className="m-clip-audio-sub">
                  <div className="m-voice-src-row" role="radiogroup" aria-label="แหล่งเสียงผู้บรรยาย">
                    {(['ai', 'voice_reference', 'vocal_track'] as VoiceSource[]).map((src) => {
                      const active = state.clipAudio.narrator.source === src;
                      return (
                        <button
                          key={src}
                          type="button"
                          role="radio"
                          aria-checked={active}
                          className={`m-voice-src-pill${active ? ' active' : ''}`}
                          onClick={() => {
                            castCustomizedRef.current = true;
                            setState((prev) => ({
                              ...prev,
                              clipAudio: {
                                ...prev.clipAudio,
                                narrator: { ...prev.clipAudio.narrator, source: src },
                              },
                              error: null,
                            }));
                          }}
                        >
                          {VOICE_SOURCE_LABELS[src]}
                        </button>
                      );
                    })}
                  </div>

                  {state.clipAudio.narrator.source === 'ai' ? (
                    <input
                      type="text"
                      className="m-field-input"
                      placeholder="โทนเสียงผู้บรรยาย เช่น ชายวัย 30 ทุ้มนุ่ม อ่านสบาย ๆ"
                      value={state.clipAudio.narrator.voiceTraits}
                      onChange={(e) => {
                        castCustomizedRef.current = true;
                        const val = e.target.value;
                        setState((prev) => ({
                          ...prev,
                          clipAudio: {
                            ...prev.clipAudio,
                            narrator: { ...prev.clipAudio.narrator, voiceTraits: val },
                          },
                        }));
                      }}
                    />
                  ) : (
                    <>
                      <input
                        ref={narratorAudioInputRef}
                        type="file"
                        accept="audio/*,.wav,.mp3,.m4a,.ogg,.webm"
                        hidden
                        onChange={(e) => handleNarratorAudioFile(e.target.files?.[0])}
                      />
                      {state.clipAudio.narrator.audioUrl ? (
                        <div style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
                          <audio controls src={state.clipAudio.narrator.audioUrl} style={{ width: '100%' }} />
                          <div style={{ display: 'flex', gap: 8 }}>
                            <button type="button" className="m-pill-btn" onClick={() => narratorAudioInputRef.current?.click()}>
                              เปลี่ยนไฟล์
                            </button>
                            <button
                              type="button"
                              className="m-pill-btn ghost"
                              onClick={() => {
                                revokeNarratorBlob();
                                castCustomizedRef.current = true;
                                setState((prev) => ({
                                  ...prev,
                                  clipAudio: {
                                    ...prev.clipAudio,
                                    narrator: {
                                      ...prev.clipAudio.narrator,
                                      audioUrl: null,
                                      audioFileName: '',
                                      hasNewAudioFile: false,
                                      voiceConsent: false,
                                    },
                                  },
                                }));
                              }}
                            >
                              ลบ
                            </button>
                          </div>
                        </div>
                      ) : (
                        <button
                          type="button"
                          className="m-pill-btn"
                          style={{ height: 38, width: '100%' }}
                          onClick={() => narratorAudioInputRef.current?.click()}
                        >
                          + เลือกไฟล์เสียงผู้บรรยาย
                        </button>
                      )}
                      {state.clipAudio.narrator.hasNewAudioFile && (
                        <label style={{ display: 'flex', gap: 8, alignItems: 'flex-start', fontSize: 12, color: '#d6d6dc' }}>
                          <input
                            type="checkbox"
                            checked={state.clipAudio.narrator.voiceConsent}
                            onChange={(e) => {
                              const checked = e.target.checked;
                              setState((prev) => ({
                                ...prev,
                                clipAudio: {
                                  ...prev.clipAudio,
                                  narrator: { ...prev.clipAudio.narrator, voiceConsent: checked },
                                },
                              }));
                            }}
                            style={{ marginTop: 2, accentColor: '#ffc400' }}
                          />
                          <span>ฉันมีสิทธิ์ใช้ไฟล์เสียงนี้และยินยอมให้ประมวลผล</span>
                        </label>
                      )}
                    </>
                  )}
                </div>
              )}
                </>
              )}

              <div className="m-clip-audio-divider" />

              <div className="m-toggle-row" style={{ padding: 0, background: 'transparent' }}>
                <div>
                  <div style={{ fontSize: 13, fontWeight: 700, color: '#f5f5f7' }}>
                    เพลงประกอบ (BGM)
                  </div>
                  <div style={{ fontSize: 11, color: '#9898a0' }}>
                    {state.clipAudio.bgm.mode !== 'none'
                      ? 'เปิดเพลงประกอบคลอในคลิป'
                      : 'เน้นเสียงจริงและบรรยากาศธรรมชาติ ไม่มีเพลงประกอบ'}
                  </div>
                </div>
                <button
                  type="button"
                  role="switch"
                  aria-checked={state.clipAudio.bgm.mode !== 'none'}
                  aria-label="เปิดปิดเพลงประกอบ"
                  className={`m-switch${state.clipAudio.bgm.mode !== 'none' ? ' on' : ''}`}
                  onClick={() => {
                    castCustomizedRef.current = true;
                    setState((prev) => ({
                      ...prev,
                      clipAudio: {
                        ...prev.clipAudio,
                        bgm: {
                          ...prev.clipAudio.bgm,
                          mode:
                            prev.clipAudio.bgm.mode !== 'none'
                              ? 'none'
                              : prev.clipAudio.bgm.audioUrl
                                ? 'bgm_reference'
                                : 'ai',
                        },
                      },
                      error: null,
                    }));
                  }}
                />
              </div>

              {state.clipAudio.bgm.mode !== 'none' && (
                <div className="m-clip-audio-sub">
                  <div className="m-bgm-seg" role="radiogroup" aria-label="แหล่งเพลงประกอบ">
                    {(['ai', 'bgm_reference'] as BGMMode[]).map((mode) => {
                      const active = state.clipAudio.bgm.mode === mode;
                      return (
                        <button
                          key={mode}
                          type="button"
                          role="radio"
                          aria-checked={active}
                          className={active ? 'active' : ''}
                          onClick={() => {
                            castCustomizedRef.current = true;
                            setState((prev) => ({
                              ...prev,
                              clipAudio: {
                                ...prev.clipAudio,
                                bgm: { ...prev.clipAudio.bgm, mode },
                              },
                              error: null,
                            }));
                          }}
                        >
                          {BGM_MODE_LABELS[mode]}
                        </button>
                      );
                    })}
                  </div>

                  {state.clipAudio.bgm.mode === 'ai' ? (
                    <input
                      type="text"
                      className="m-field-input"
                      placeholder="บอกแนวเพลงที่ต้องการ เช่น ป๊อปจังหวะสนุก, lo-fi ชิล ๆ, เปียโนเบา ๆ"
                      value={state.clipAudio.bgm.prompt}
                      onChange={(e) => {
                        castCustomizedRef.current = true;
                        const val = e.target.value;
                        setState((prev) => ({
                          ...prev,
                          clipAudio: {
                            ...prev.clipAudio,
                            bgm: { ...prev.clipAudio.bgm, prompt: val },
                          },
                        }));
                      }}
                    />
                  ) : (
                    <div style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
                      <input
                        ref={bgmAudioInputRef}
                        type="file"
                        accept="audio/*,.wav,.mp3,.m4a,.ogg,.webm"
                        hidden
                        onChange={(e) => handleBgmAudioFile(e.target.files?.[0])}
                      />
                      {state.clipAudio.bgm.audioUrl ? (
                        <>
                          <audio controls src={state.clipAudio.bgm.audioUrl} style={{ width: '100%' }} />
                          <div style={{ display: 'flex', gap: 8 }}>
                            <button type="button" className="m-pill-btn" onClick={() => bgmAudioInputRef.current?.click()}>
                              เปลี่ยนไฟล์เพลง
                            </button>
                            <button
                              type="button"
                              className="m-pill-btn ghost"
                              onClick={() => {
                                revokeBgmBlob();
                                castCustomizedRef.current = true;
                                setState((prev) => ({
                                  ...prev,
                                  clipAudio: {
                                    ...prev.clipAudio,
                                    bgm: {
                                      ...prev.clipAudio.bgm,
                                      mode: 'bgm_reference',
                                      audioUrl: null,
                                      audioFileName: '',
                                      hasNewAudioFile: false,
                                      voiceConsent: false,
                                    },
                                  },
                                }));
                              }}
                            >
                              ลบ
                            </button>
                          </div>
                        </>
                      ) : (
                        <button
                          type="button"
                          className="m-pill-btn"
                          style={{ height: 38, width: '100%' }}
                          onClick={() => bgmAudioInputRef.current?.click()}
                        >
                          + เลือกไฟล์เพลงประกอบ
                        </button>
                      )}
                      {state.clipAudio.bgm.hasNewAudioFile && (
                        <label style={{ display: 'flex', gap: 8, alignItems: 'flex-start', fontSize: 12, color: '#d6d6dc' }}>
                          <input
                            type="checkbox"
                            checked={state.clipAudio.bgm.voiceConsent}
                            onChange={(e) => {
                              const checked = e.target.checked;
                              setState((prev) => ({
                                ...prev,
                                clipAudio: {
                                  ...prev.clipAudio,
                                  bgm: { ...prev.clipAudio.bgm, voiceConsent: checked },
                                },
                              }));
                            }}
                            style={{ marginTop: 2, accentColor: '#ffc400' }}
                          />
                          <span>ฉันมีสิทธิ์ใช้ไฟล์เพลงนี้และยินยอมให้ประมวลผล</span>
                        </label>
                      )}
                    </div>
                  )}
                </div>
              )}
            </div>
          </div>

          <div className="m-sticky-cta">
            {state.error && (
              <div style={{ color: '#ff4d4f', fontSize: 12 }} role="alert">
                {state.error}
              </div>
            )}
            <button
              type="button"
              className="m-cta-lg"
              data-testid="createPreviewButton"
              disabled={!canProceedStep1 || submitting}
              onClick={() => void handleSubmit()}
            >
              <Icon name="sparkles" size={17} />
              {detectingFaces
                ? 'กำลังตรวจใบหน้าในรูป...'
                : submitting
                  ? 'กำลังเตรียมข้อมูล...'
                  : 'ให้ AI เขียนบท'}
            </button>
          </div>
        </>
      )}

      {/* Per-Character & Voice Bottom Sheet */}
      {editingCast && (
        <div
          className="m-sheet-backdrop"
          onClick={(e) => {
            if (e.target === e.currentTarget) setEditingCastId(null);
          }}
        >
          <div className="m-sheet">
            <div className="m-sheet__grab" />
            <div className="m-sheet__head">
              <span>ตั้งค่าตัวละคร &amp; เสียง</span>
              <button type="button" className="m-icon-btn plain" aria-label="ปิด" onClick={() => setEditingCastId(null)}>
                <Icon name="x" size={18} />
              </button>
            </div>
            <div className="m-sheet__body">
              <div style={{ fontSize: 12, fontWeight: 700, color: '#9898a0' }}>ชื่อตัวละคร</div>
              <input
                type="text"
                className="m-field-input"
                maxLength={60}
                placeholder="เช่น น้องเมย์, คนหลังกล้อง"
                value={editingCast.name}
                onChange={(e) => updateCastMember(editingCast.id, (m) => ({ ...m, name: e.target.value }))}
              />

              <div style={{ fontSize: 12, fontWeight: 700, color: '#9898a0', marginTop: 4 }}>1. ตัวตน</div>
              <div className="m-voice-mode-grid" role="radiogroup" aria-label="แหล่งที่มาตัวละคร">
                {([
                  { id: 'ai', label: 'AI สร้างให้', desc: 'ออกแบบหน้าตาให้เข้ากับสินค้า' },
                  { id: 'saved', label: 'เลือกจากคลัง', desc: 'ใช้ตัวละครที่เคยบันทึกไว้' },
                  { id: 'upload', label: 'อัปโหลดรูปใหม่', desc: 'ใช้รูปใบหน้าพร้อมบันทึกเข้าคลัง' },
                  { id: 'offscreen', label: 'ไม่ปรากฏในเฟรม', desc: 'เสียงนอกจออย่างเดียว' },
                ] as Array<{ id: VisualSource; label: string; desc: string }>).map((opt) => {
                  const active = editingCast.visualSource === opt.id;
                  return (
                    <button
                      key={opt.id}
                      type="button"
                      role="radio"
                      aria-checked={active}
                      className={`m-voice-mode-btn${active ? ' active' : ''}`}
                      onClick={() => {
                        if (opt.id !== 'upload') revokeCastImageBlob(editingCast.id);
                        updateCastMember(editingCast.id, (m) => {
                          if (opt.id === 'offscreen') {
                            return {
                              ...m,
                              visualSource: 'offscreen',
                              characterId: null,
                              imageUrl: null,
                            };
                          }
                          if (opt.id === 'ai') {
                            return {
                              ...m,
                              visualSource: 'ai',
                              characterId: null,
                              imageUrl: null,
                            };
                          }
                          return {
                            ...m,
                            visualSource: opt.id,
                            referenceTraits:
                              m.referenceTraits.length > 0
                                ? m.referenceTraits
                                : [...DEFAULT_CHARACTER_REFERENCE_TRAITS],
                            ...(opt.id === 'saved' ? { imageUrl: null, characterId: null } : {}),
                          };
                        });
                      }}
                    >
                      <strong>{opt.label}</strong>
                      <span>{opt.desc}</span>
                    </button>
                  );
                })}
              </div>

              {editingCast.visualSource === 'ai' && (
                <div style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
                  <div style={{ fontSize: 12, fontWeight: 700, color: '#9898a0' }}>
                    ลักษณะตัวละคร (ไม่บังคับ)
                  </div>
                  <input
                    type="text"
                    className="m-field-input"
                    maxLength={300}
                    placeholder="เช่น หญิงไทยวัย 25 หุ่นอวบ ผมประบ่า ลุคสบาย ๆ เป็นกันเอง (เว้นว่างให้ AI ออกแบบเอง)"
                    value={editingCast.visualTraits}
                    onChange={(e) =>
                      updateCastMember(editingCast.id, (m) => ({
                        ...m,
                        visualTraits: e.target.value,
                      }))
                    }
                  />
                </div>
              )}

              {(editingCast.visualSource === 'saved' || editingCast.visualSource === 'upload') && (
                <div style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
                  <div style={{ fontSize: 12, fontWeight: 700, color: '#9898a0' }}>
                    ใช้จากรูปตัวละครนี้
                  </div>
                  <div className="m-trait-chips" role="group" aria-label="ส่วนที่ต้องการใช้จากรูปตัวละคร">
                    {([
                      { id: 'face', label: 'ใบหน้า' },
                      { id: 'hair', label: 'ทรงผม' },
                      { id: 'body', label: 'รูปร่าง' },
                    ] as Array<{ id: CharacterReferenceTrait; label: string }>).map((trait) => {
                      const active = editingCast.referenceTraits.includes(trait.id);
                      return (
                        <button
                          key={trait.id}
                          type="button"
                          aria-pressed={active}
                          className={`m-trait-chip${active ? ' active' : ''}`}
                          onClick={() =>
                            updateCastMember(editingCast.id, (m) => {
                              const has = m.referenceTraits.includes(trait.id);
                              if (has && m.referenceTraits.length <= 1) return m;
                              const next = has
                                ? m.referenceTraits.filter((t) => t !== trait.id)
                                : [...m.referenceTraits, trait.id];
                              return { ...m, referenceTraits: next };
                            })
                          }
                        >
                          {trait.label}
                        </button>
                      );
                    })}
                  </div>
                </div>
              )}

              {editingCast.visualSource === 'saved' && (
                <div className="m-saved-char-strip">
                  {savedCharacters.length === 0 ? (
                    <div style={{ fontSize: 12, color: '#9898a0' }}>
                      ยังไม่มีตัวละครในคลัง — เลือก “อัปโหลดรูปใหม่” เพื่อบันทึกตัวละครแรก
                    </div>
                  ) : (
                    savedCharacters.map((c) => {
                      const active = editingCast.characterId === c.id;
                      return (
                        <button
                          key={c.id}
                          type="button"
                          className={`m-avatar-item${active ? ' active' : ''}`}
                          onClick={() => {
                            revokeCastImageBlob(editingCast.id);
                            const prevWasNew = editingCast.hasNewAudioFile;
                            if (c.voiceAudioUri && !prevWasNew) revokeCastAudioBlob(editingCast.id);
                            updateCastMember(editingCast.id, (m) => ({
                              ...m,
                              visualSource: 'saved',
                              characterId: c.id,
                              imageUrl: c.sourceUri,
                              name:
                                !m.name.trim() || m.name === 'ตัวละครหลัก' || /^ตัวละครที่ \d+$/.test(m.name)
                                  ? c.name
                                  : m.name,
                              ...(c.voiceAudioUri && !m.hasNewAudioFile
                                ? {
                                    audioUrl: c.voiceAudioUri,
                                    audioFileName: 'เสียงที่ผูกกับตัวละคร',
                                    voiceSource: 'voice_reference' as VoiceSource,
                                    hasNewAudioFile: false,
                                  }
                                : {}),
                            }));
                          }}
                        >
                          <span className="m-avatar-circle" style={{ position: 'relative' }}>
                            <img src={c.sourceUri} alt={c.name} loading="lazy" />
                            {c.voiceAudioUri && (
                              <span className="m-cast-mic-dot" aria-label="มีเสียงบันทึกไว้">
                                <Icon name="mic" size={10} />
                              </span>
                            )}
                          </span>
                          <span>{c.name}</span>
                        </button>
                      );
                    })
                  )}
                </div>
              )}

              {editingCast.visualSource === 'upload' && (
                <div style={{ display: 'flex', flexDirection: 'column', gap: 8 }}>
                  <input
                    ref={castCharFileInputRef}
                    type="file"
                    accept="image/jpeg,image/png,image/webp"
                    hidden
                    onChange={(e) => handleCastImageFile(editingCast.id, e.target.files?.[0])}
                  />
                  <div style={{ display: 'flex', alignItems: 'center', gap: 12 }}>
                    {editingCast.imageUrl && (
                      <img
                        src={editingCast.imageUrl}
                        alt=""
                        style={{ width: 56, height: 56, borderRadius: 12, objectFit: 'cover' }}
                      />
                    )}
                    <button
                      type="button"
                      className="m-pill-btn"
                      style={{ flex: 1, height: 40 }}
                      onClick={() => castCharFileInputRef.current?.click()}
                    >
                      <Icon name="upload" size={15} />
                      {editingCast.imageUrl ? 'เปลี่ยนรูปใบหน้า' : 'เลือกรูปใบหน้า'}
                    </button>
                  </div>
                  <label style={{ display: 'flex', gap: 8, alignItems: 'flex-start', fontSize: 12, color: '#d6d6dc' }}>
                    <input
                      type="checkbox"
                      checked={editingCast.faceConsent}
                      onChange={(e) => updateCastMember(editingCast.id, (m) => ({ ...m, faceConsent: e.target.checked }))}
                      style={{ marginTop: 2, accentColor: '#ffc400' }}
                    />
                    <span>ฉันมีสิทธิ์ใช้รูปใบหน้านี้และยินยอมให้ประมวลผลเพื่อสร้างตัวละคร</span>
                  </label>
                </div>
              )}

              <div style={{ fontSize: 12, fontWeight: 700, color: '#9898a0', marginTop: 4 }}>2. เสียงของตัวละครนี้</div>
              <div className="m-voice-src-row" role="radiogroup" aria-label="แหล่งเสียงตัวละคร">
                {([
                  { id: 'ai', label: 'AI สร้างเสียงให้' },
                  { id: 'voice_reference', label: 'ยืมเนื้อเสียงจากไฟล์' },
                  { id: 'vocal_track', label: 'ใช้เสียงพูดในไฟล์ตรง ๆ' },
                ] as Array<{ id: VoiceSource; label: string }>).map((opt) => {
                  const active = editingCast.voiceSource === opt.id;
                  return (
                    <button
                      key={opt.id}
                      type="button"
                      role="radio"
                      aria-checked={active}
                      className={`m-voice-src-pill${active ? ' active' : ''}`}
                      onClick={() => updateCastMember(editingCast.id, (m) => ({ ...m, voiceSource: opt.id }))}
                    >
                      {opt.label}
                    </button>
                  );
                })}
              </div>

              {editingCast.voiceSource === 'ai' ? (
                <input
                  type="text"
                  className="m-field-input"
                  placeholder="หญิงวัย 25 เสียงใส พูดสบาย ๆ ไม่เหมือนผู้ประกาศ"
                  value={editingCast.voiceTraits}
                  onChange={(e) => updateCastMember(editingCast.id, (m) => ({ ...m, voiceTraits: e.target.value }))}
                />
              ) : (
                <>
                  <div style={{ fontSize: 11, color: '#9898a0' }}>
                    {editingCast.voiceSource === 'vocal_track'
                      ? 'ขยับปาก/เล่นตามไฟล์เสียงที่อัดมาตรง ๆ เหมาะกับสคริปต์ที่ต้องการออกเสียงเป๊ะ'
                      : 'AI จะเขียนบทให้แล้วพูดด้วยเนื้อเสียงจากไฟล์นี้'}
                  </div>
                  <input
                    ref={castAudioInputRef}
                    type="file"
                    accept="audio/*,.wav,.mp3,.m4a,.ogg,.webm"
                    hidden
                    onChange={(e) => handleCastAudioFile(editingCast.id, e.target.files?.[0])}
                  />
                  {editingCast.audioUrl ? (
                    <div style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
                      <audio controls src={editingCast.audioUrl} style={{ width: '100%' }} />
                      <div style={{ display: 'flex', gap: 8 }}>
                        <button type="button" className="m-pill-btn" onClick={() => castAudioInputRef.current?.click()}>
                          เปลี่ยนไฟล์เสียง
                        </button>
                        <button
                          type="button"
                          className="m-pill-btn ghost"
                          onClick={() => {
                            revokeCastAudioBlob(editingCast.id);
                            updateCastMember(editingCast.id, (m) => ({
                              ...m,
                              audioUrl: null,
                              audioFileName: '',
                              hasNewAudioFile: false,
                              voiceConsent: false,
                            }));
                          }}
                        >
                          ลบ
                        </button>
                      </div>
                    </div>
                  ) : (
                    <button
                      type="button"
                      className="m-pill-btn"
                      style={{ height: 40 }}
                      onClick={() => castAudioInputRef.current?.click()}
                    >
                      + เลือกไฟล์เสียงพูด (5–15 วิ)
                    </button>
                  )}
                  {editingCast.hasNewAudioFile && (
                    <label style={{ display: 'flex', gap: 8, alignItems: 'flex-start', fontSize: 12, color: '#d6d6dc' }}>
                      <input
                        type="checkbox"
                        checked={editingCast.voiceConsent}
                        onChange={(e) => updateCastMember(editingCast.id, (m) => ({ ...m, voiceConsent: e.target.checked }))}
                        style={{ marginTop: 2, accentColor: '#ffc400' }}
                      />
                      <span>ฉันมีสิทธิ์ใช้ไฟล์เสียงนี้และยินยอมให้ประมวลผลเพื่อสร้างเสียงของตัวละครนี้</span>
                    </label>
                  )}
                </>
              )}

              <div style={{ display: 'flex', gap: 8, marginTop: 4 }}>
                <button
                  type="button"
                  className="m-pill-btn ghost"
                  style={{ color: '#ff4d4f', height: 46, padding: '0 14px' }}
                  onClick={() => handleRemoveCastMember(editingCast.id)}
                >
                  ลบตัวละคร
                </button>
                <button
                  type="button"
                  className="m-cta-lg"
                  style={{ flex: 1 }}
                  onClick={() => setEditingCastId(null)}
                >
                  ตกลง
                </button>
              </div>
            </div>
          </div>
        </div>
      )}

      {galleryIndex !== null && product && (
        <ImageGallery
          images={galleryContext === 'step2' ? selectedProductUrls : product.images}
          initialIndex={galleryIndex}
          selectedIndexes={
            galleryContext === 'step2'
              ? new Set(selectedProductUrls.map((_, i) => i))
              : state.selectedImageIndexes
          }
          allowToggle={galleryContext === 'step1'}
          onToggle={toggleImage}
          onClose={() => setGalleryIndex(null)}
          showFaceControls={galleryContext === 'step2'}
          cast={state.cast}
          facePlansByUrl={facePlansByUrl}
          faceModeByUrl={faceModeByUrl}
          processedPreviewByUrl={processedPreviewByUrl}
          onChangeFaceMode={handleSetFaceMode}
        />
      )}

      {previewVideoUrl && (
        <VideoReferenceModal
          videoUrl={previewVideoUrl}
          existing={state.videoReferences.find((v) => v.url === previewVideoUrl) ?? null}
          quotaFull={state.videoReferences.length >= MAX_REFERENCE_VIDEOS}
          onSave={(item) => {
            handleSaveVideoRef(item);
            setPreviewVideoUrl(null);
          }}
          onRemove={() => {
            handleRemoveVideoRefByUrl(previewVideoUrl);
            setPreviewVideoUrl(null);
          }}
          onClose={() => setPreviewVideoUrl(null)}
        />
      )}
    </div>
  );
}

function StylePresetArtwork({ visualKey }: { visualKey: BriefVisualKey }) {
  switch (visualKey) {
    case 'product_demo':
      return (
        <svg viewBox="0 0 112 162" xmlns="http://www.w3.org/2000/svg">
          <defs>
            <linearGradient id="sp-demo" x1="0" y1="0" x2="1" y2="1">
              <stop offset="0%" stopColor="#d9536f" />
              <stop offset="100%" stopColor="#351829" />
            </linearGradient>
          </defs>
          <rect width="112" height="162" fill="url(#sp-demo)" />
          <circle cx="56" cy="58" r="30" fill="#ffc400" opacity="0.22" />
          <rect x="44" y="64" width="24" height="48" rx="6" fill="#f5f5f7" />
          <rect x="47" y="42" width="18" height="24" rx="4" fill="#ff5e7e" />
          <path d="M47 46l18-10v10H47z" fill="#ff2e63" />
          <path d="M24 38l4 8 8 2-6 6 2 8-8-4-8 4 2-8-6-6 8-2 4-8z" fill="#ffc400" opacity="0.9" />
          <circle cx="84" cy="48" r="5" fill="#fff" opacity="0.85" />
          <circle cx="78" cy="34" r="3" fill="#ffc400" opacity="0.9" />
        </svg>
      );
    case 'before_after':
      return (
        <svg viewBox="0 0 112 162" xmlns="http://www.w3.org/2000/svg">
          <rect x="0" y="0" width="56" height="162" fill="#2c2a35" />
          <rect x="56" y="0" width="56" height="162" fill="#184e45" />
          <line x1="56" y1="0" x2="56" y2="162" stroke="#ffc400" strokeWidth="2.5" />
          <rect x="14" y="50" width="28" height="44" rx="8" fill="#6b7280" opacity="0.6" />
          <rect x="70" y="42" width="28" height="58" rx="8" fill="#ffc400" />
          <path d="M77 71l5 5 10-12" stroke="#151200" strokeWidth="3" strokeLinecap="round" strokeLinejoin="round" fill="none" />
          <circle cx="56" cy="70" r="12" fill="#151200" stroke="#ffc400" strokeWidth="2" />
          <text x="56" y="74" textAnchor="middle" fill="#ffc400" fontSize="8.5" fontWeight="800" fontFamily="sans-serif">B/A</text>
        </svg>
      );
    case 'pov_review':
      return (
        <svg viewBox="0 0 112 162" xmlns="http://www.w3.org/2000/svg">
          <defs>
            <linearGradient id="sp-pov" x1="0" y1="0" x2="1" y2="1">
              <stop offset="0%" stopColor="#1e6b7b" />
              <stop offset="100%" stopColor="#102530" />
            </linearGradient>
          </defs>
          <rect width="112" height="162" fill="url(#sp-pov)" />
          <path d="M18 32h16M18 32v16M94 32H78M94 32v16M18 118h16M18 118v-16M94 118H78M94 118v-16" stroke="#ffc400" strokeWidth="2.5" strokeLinecap="round" fill="none" />
          <rect x="40" y="54" width="32" height="44" rx="8" fill="#f5f5f7" opacity="0.92" />
          <rect x="46" y="62" width="20" height="16" rx="4" fill="#ffc400" />
          <path d="M36 96c8-8 32-8 40 0v22H36V96z" fill="#e8b89a" />
          <path d="M74 44c5 3 8 8 8 14M82 38c7 5 11 12 11 20" stroke="#7ce8ff" strokeWidth="2.2" strokeLinecap="round" fill="none" opacity="0.85" />
        </svg>
      );
    case 'tryon_fit':
      return (
        <svg viewBox="0 0 112 162" xmlns="http://www.w3.org/2000/svg">
          <defs>
            <linearGradient id="sp-tryon" x1="0" y1="0" x2="1" y2="1">
              <stop offset="0%" stopColor="#d97757" />
              <stop offset="100%" stopColor="#3d1e26" />
            </linearGradient>
          </defs>
          <rect width="112" height="162" fill="url(#sp-tryon)" />
          <rect x="20" y="18" width="72" height="114" rx="36" fill="rgba(255,255,255,0.12)" stroke="rgba(255,255,255,0.55)" strokeWidth="2" />
          <circle cx="56" cy="48" r="13" fill="#f5d0b5" />
          <path d="M40 72c0-7 7-11 16-11s16 4 16 11l6 38H34l6-38z" fill="#ffc400" />
          <path d="M48 61l8 10 8-10" fill="none" stroke="#151200" strokeWidth="2.5" strokeLinecap="round" />
        </svg>
      );
    case 'problem_compare':
      return (
        <svg viewBox="0 0 112 162" xmlns="http://www.w3.org/2000/svg">
          <rect x="0" y="0" width="56" height="162" fill="#3f2b38" />
          <rect x="56" y="0" width="56" height="162" fill="#1b4332" />
          <line x1="56" y1="0" x2="56" y2="162" stroke="#ffc400" strokeWidth="2.5" />
          <rect x="14" y="48" width="28" height="44" rx="6" fill="#9ca3af" opacity="0.6" />
          <path d="M21 63l14 14M35 63L21 77" stroke="#ff4d4f" strokeWidth="3" strokeLinecap="round" />
          <rect x="70" y="42" width="28" height="56" rx="6" fill="#ffc400" />
          <path d="M77 70l5 5 10-11" stroke="#151200" strokeWidth="3" strokeLinecap="round" strokeLinejoin="round" fill="none" />
          <circle cx="56" cy="70" r="12" fill="#151200" stroke="#ffc400" strokeWidth="2" />
          <text x="56" y="74" textAnchor="middle" fill="#ffc400" fontSize="9" fontWeight="800" fontFamily="sans-serif">VS</text>
        </svg>
      );
    case 'unboxing_asmr':
      return (
        <svg viewBox="0 0 112 162" xmlns="http://www.w3.org/2000/svg">
          <defs>
            <linearGradient id="sp-unbox" x1="0" y1="0" x2="1" y2="1">
              <stop offset="0%" stopColor="#2c3e50" />
              <stop offset="100%" stopColor="#0d131a" />
            </linearGradient>
          </defs>
          <rect width="112" height="162" fill="url(#sp-unbox)" />
          <rect x="26" y="54" width="60" height="48" rx="10" fill="#1f2933" stroke="#6ee7b7" strokeWidth="2" />
          <path d="M26 58l14-18h32l14 18" fill="#374151" stroke="#6ee7b7" strokeWidth="2" strokeLinejoin="round" />
          <path d="M12 68c-5 10-5 10 0 20M100 68c5 10 5 10 0 20" stroke="#6ee7b7" strokeWidth="2.2" strokeLinecap="round" fill="none" />
          <rect x="36" y="114" width="40" height="6" rx="3" fill="#6ee7b7" opacity="0.7" />
        </svg>
      );
    case 'allure_dance':
    default:
      return (
        <svg viewBox="0 0 112 162" xmlns="http://www.w3.org/2000/svg">
          <defs>
            <linearGradient id="sp-allure" x1="0" y1="0" x2="1" y2="1">
              <stop offset="0%" stopColor="#c94b7d" />
              <stop offset="100%" stopColor="#2d1438" />
            </linearGradient>
          </defs>
          <rect width="112" height="162" fill="url(#sp-allure)" />
          <circle cx="56" cy="46" r="14" fill="#ffc400" opacity="0.9" />
          <path d="M56 60c-8 14-18 22-24 44h48c-6-22-16-30-24-44z" fill="rgba(255,255,255,0.22)" />
          <path d="M18 42l8-6v24c0 4-3 6-6 6s-5-2-5-5 2-5 5-5" fill="none" stroke="#ffc400" strokeWidth="2.4" strokeLinecap="round" strokeLinejoin="round" />
          <path d="M88 30c6 8 6 18 0 26M95 24c9 11 9 27 0 38" fill="none" stroke="#fff" strokeWidth="2" strokeLinecap="round" opacity="0.7" />
        </svg>
      );
  }
}

function VideoReferenceModal(props: {
  videoUrl: string;
  existing: VideoReferenceItem | null;
  quotaFull: boolean;
  onSave: (item: VideoReferenceItem) => void;
  onRemove: () => void;
  onClose: () => void;
}) {
  const { videoUrl, existing, quotaFull, onSave, onRemove, onClose } = props;
  const videoRef = useRef<HTMLVideoElement | null>(null);
  const trackRef = useRef<HTMLDivElement | null>(null);
  const [duration, setDuration] = useState(0);
  const [currentTime, setCurrentTime] = useState(0);
  const [startSec, setStartSec] = useState(existing?.startSec ?? 0);
  const [endSec, setEndSec] = useState(
    existing && existing.endSec > existing.startSec ? existing.endSec : 5,
  );
  const playingRangeRef = useRef(false);

  useEffect(() => {
    function onKey(e: KeyboardEvent) {
      if (e.key === 'Escape') onClose();
    }
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [onClose]);

  const maxDur = duration > 0 ? duration : Math.max(endSec, 15);
  const safeStart = Math.max(0, Math.min(startSec, Math.max(0, maxDur - 0.5)));
  const safeEnd = Math.max(safeStart + 0.5, Math.min(endSec, maxDur));
  const fillLeftPct = maxDur > 0 ? (safeStart / maxDur) * 100 : 0;
  const fillWidthPct = maxDur > 0 ? Math.max(2, ((safeEnd - safeStart) / maxDur) * 100) : 0;
  const headLeftPct = maxDur > 0 ? Math.min(100, (currentTime / maxDur) * 100) : 0;
  const cannotAddNew = !existing && quotaFull;

  function handleLoadedMetadata() {
    const vid = videoRef.current;
    if (!vid || !Number.isFinite(vid.duration) || vid.duration <= 0) return;
    const rounded = Math.round(vid.duration * 2) / 2;
    setDuration(rounded);
    if (!existing || existing.endSec <= existing.startSec) {
      setStartSec(0);
      setEndSec(Math.min(rounded, 5));
    } else {
      setStartSec(Math.min(existing.startSec, Math.max(0, rounded - 0.5)));
      setEndSec(Math.min(existing.endSec, rounded));
    }
  }

  function handleTimeUpdate() {
    const vid = videoRef.current;
    if (!vid) return;
    setCurrentTime(vid.currentTime);
    if (playingRangeRef.current && vid.currentTime >= safeEnd) {
      playingRangeRef.current = false;
      vid.pause();
    }
  }

  function handlePlayRange() {
    const vid = videoRef.current;
    if (!vid) return;
    playingRangeRef.current = true;
    vid.currentTime = safeStart;
    void vid.play().catch(() => {});
  }

  function handleTrackPointerDown(e: React.PointerEvent<HTMLDivElement>) {
    const track = trackRef.current;
    if (!track || maxDur <= 0) return;
    e.preventDefault();
    playingRangeRef.current = false;
    if (videoRef.current && !videoRef.current.paused) {
      videoRef.current.pause();
    }

    const rect = track.getBoundingClientRect();
    const toSec = (clientX: number) => {
      const ratio = Math.max(0, Math.min(1, (clientX - rect.left) / Math.max(1, rect.width)));
      return Math.round(ratio * maxDur * 2) / 2;
    };

    const handle = (e.target as HTMLElement).dataset.handle as
      | 'left'
      | 'right'
      | 'window'
      | undefined;
    const origStart = safeStart;
    const origEnd = safeEnd;
    const origLen = origEnd - origStart;
    const downSec = toSec(e.clientX);

    const scrub = (sec: number) => {
      setCurrentTime(sec);
      if (videoRef.current) {
        try {
          videoRef.current.currentTime = sec;
        } catch {
          // ignore before metadata loaded
        }
      }
    };

    if (!handle) {
      const ns = Math.max(0, Math.min(downSec, Math.max(0, maxDur - 0.5)));
      const ne = Math.min(maxDur, ns + 0.5);
      setStartSec(ns);
      setEndSec(ne);
      scrub(ns);
    }

    const onMove = (ev: PointerEvent) => {
      const curSec = toSec(ev.clientX);
      if (handle === 'left') {
        const next = Math.max(0, Math.min(curSec, origEnd - 0.5));
        setStartSec(next);
        scrub(next);
      } else if (handle === 'right') {
        const next = Math.min(maxDur, Math.max(curSec, origStart + 0.5));
        setEndSec(next);
        scrub(next);
      } else if (handle === 'window') {
        const delta = curSec - downSec;
        const clampedStart = Math.max(0, Math.min(maxDur - origLen, origStart + delta));
        const nextStart = Math.round(clampedStart * 2) / 2;
        const nextEnd = Math.min(maxDur, Math.round((nextStart + origLen) * 2) / 2);
        setStartSec(nextStart);
        setEndSec(nextEnd);
        scrub(nextStart);
      } else {
        const lo = Math.min(downSec, curSec);
        const hi = Math.max(downSec, curSec);
        const nextStart = Math.max(0, Math.min(lo, maxDur - 0.5));
        const nextEnd = Math.min(maxDur, Math.max(nextStart + 0.5, hi));
        setStartSec(nextStart);
        setEndSec(nextEnd);
        scrub(curSec);
      }
    };

    const onUp = () => {
      window.removeEventListener('pointermove', onMove);
      window.removeEventListener('pointerup', onUp);
      window.removeEventListener('pointercancel', onUp);
    };

    window.addEventListener('pointermove', onMove);
    window.addEventListener('pointerup', onUp);
    window.addEventListener('pointercancel', onUp);
  }

  return (
    <div className="gallery" role="dialog" aria-modal="true" aria-label="เลือกช่วงวิดีโอ Motion Reference">
      <div className="gallery-bar">
        <button type="button" className="icon-button" style={{ color: '#fff' }} onClick={onClose} aria-label="ปิด">
          ←
        </button>
        <div className="title">เลือกช่วง Motion Reference</div>
        {existing ? (
          <button
            type="button"
            className="m-pill-btn ghost"
            style={{ color: '#ff4d4f', height: 30, padding: '0 8px' }}
            onClick={onRemove}
          >
            เอาออก
          </button>
        ) : (
          <span style={{ width: 34 }} aria-hidden="true" />
        )}
      </div>

      <div className="gallery-body" style={{ padding: '0 10px 10px' }}>
        <video
          ref={videoRef}
          src={videoUrl}
          controls
          playsInline
          preload="metadata"
          onLoadedMetadata={handleLoadedMetadata}
          onTimeUpdate={handleTimeUpdate}
          onSeeked={() => {
            if (videoRef.current) setCurrentTime(videoRef.current.currentTime);
          }}
          style={{
            maxWidth: '100%',
            maxHeight: '100%',
            borderRadius: 12,
            background: '#000',
          }}
        />
      </div>

      <div className="m-vid-ref-panel">
        <div className="m-vid-head-row">
          <span className="tabular-nums">
            {formatSecondsMMSS(safeStart)} – {formatSecondsMMSS(safeEnd)}{' '}
            <span style={{ color: '#9898a0' }}>({(safeEnd - safeStart).toFixed(1)} วิ)</span>
          </span>
          <button type="button" className="m-pill-btn" style={{ height: 30, fontSize: 11.5 }} onClick={handlePlayRange}>
            <Icon name="play" size={12} />
            เล่นช่วงนี้
          </button>
        </div>

        <div
          className="m-vid-track"
          ref={trackRef}
          onPointerDown={handleTrackPointerDown}
          role="group"
          aria-label="ลากเลือกช่วงเวลาวิดีโอ"
        >
          <div
            className="m-vid-track__fill"
            data-handle="window"
            style={{ left: `${fillLeftPct}%`, width: `${fillWidthPct}%` }}
          >
            <span className="m-vid-handle left" data-handle="left" aria-label="ลากจุดเริ่ม" />
            <span className="m-vid-handle right" data-handle="right" aria-label="ลากจุดจบ" />
          </div>
          <div className="m-vid-track__head" style={{ left: `${headLeftPct}%` }} />
        </div>

        <div className="m-vid-ticks">
          <span>00:00</span>
          <span>{formatSecondsMMSS(maxDur / 2)}</span>
          <span>{formatSecondsMMSS(maxDur)}</span>
        </div>

        {cannotAddNew && (
          <div style={{ color: '#ff4d4f', fontSize: 12 }}>
            เลือกวิดีโออ้างอิงครบสูงสุด {MAX_REFERENCE_VIDEOS} คลิปแล้ว
          </div>
        )}

        <button
          type="button"
          className="m-cta-lg"
          disabled={cannotAddNew}
          onClick={() =>
            onSave({
              url: videoUrl,
              startSec: safeStart,
              endSec: safeEnd,
              purpose: 'demo_action',
              note: existing?.note ?? '',
              timingHint: existing?.timingHint ?? '',
            })
          }
        >
          ใช้ช่วง ({formatSecondsMMSS(safeStart)}–{formatSecondsMMSS(safeEnd)}) เป็น Reference
        </button>
      </div>
    </div>
  );
}

function ImageGallery(props: {
  images: string[];
  initialIndex: number;
  selectedIndexes: Set<number>;
  allowToggle?: boolean;
  onToggle: (index: number) => void;
  onClose: () => void;
  showFaceControls?: boolean;
  cast: DraftCastMember[];
  facePlansByUrl: Record<string, FaceHidePlan>;
  faceModeByUrl: Record<string, FaceHideMode>;
  processedPreviewByUrl: Record<string, string>;
  onChangeFaceMode: (url: string, mode: FaceHideMode) => void;
}) {
  const {
    images,
    initialIndex,
    selectedIndexes,
    allowToggle = true,
    onToggle,
    onClose,
    showFaceControls = false,
    cast,
    facePlansByUrl,
    faceModeByUrl,
    processedPreviewByUrl,
    onChangeFaceMode,
  } = props;
  const [index, setIndex] = useState(
    Math.max(0, Math.min(initialIndex, Math.max(0, images.length - 1))),
  );
  const selected = selectedIndexes.has(index);
  const currentUrl = images[index];
  const currentPlan = facePlansByUrl[currentUrl];
  const hasFaces = showFaceControls && Boolean(currentPlan && currentPlan.faces.length > 0);
  const effectiveMode = showFaceControls
    ? resolveEffectiveFaceHideMode(currentUrl, facePlansByUrl, cast, faceModeByUrl)
    : 'original';
  const isFaceHidden =
    showFaceControls &&
    (effectiveMode === 'crop_head' || effectiveMode === 'blur_face') &&
    Boolean(processedPreviewByUrl[currentUrl]);
  const displaySrc = isFaceHidden
    ? processedPreviewByUrl[currentUrl]
    : resolveGalleryImageSrc(currentUrl);

  useEffect(() => {
    function onKey(e: KeyboardEvent) {
      if (e.key === 'Escape') onClose();
      if (e.key === 'ArrowLeft') setIndex((i) => Math.max(0, i - 1));
      if (e.key === 'ArrowRight') setIndex((i) => Math.min(images.length - 1, i + 1));
    }
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [images.length, onClose]);

  return (
    <div className="gallery">
      <div className="gallery-bar">
        <button type="button" className="icon-button" style={{ color: '#fff' }} onClick={onClose}>
          ←
        </button>
        <div className="title">
          {index + 1} / {images.length}
        </div>
        {allowToggle ? (
          <button
            type="button"
            className="icon-button"
            style={{ color: selected ? '#ffc400' : '#fff' }}
            onClick={() => onToggle(index)}
          >
            {selected ? '✓' : '＋'}
          </button>
        ) : (
          <span style={{ width: 34 }} aria-hidden="true" />
        )}
      </div>
      <div className="gallery-body">
        {index > 0 && (
          <button type="button" className="gallery-nav prev" onClick={() => setIndex(index - 1)}>
            ‹
          </button>
        )}
        <img src={displaySrc} alt={`product-${index + 1}`} />
        {index < images.length - 1 && (
          <button type="button" className="gallery-nav next" onClick={() => setIndex(index + 1)}>
            ›
          </button>
        )}
      </div>
      {hasFaces && currentPlan && (
        <div className="m-gallery-face-bar" role="region" aria-label="ซ่อนใบหน้านางแบบบนรูปสินค้า">
          <div className="m-gallery-face-bar__seg" role="radiogroup" aria-label="วิธีจัดการใบหน้าบนรูปสินค้า">
            {currentPlan.canCropHead && (
              <button
                type="button"
                role="radio"
                aria-checked={effectiveMode === 'crop_head'}
                className={effectiveMode === 'crop_head' ? 'active' : ''}
                onClick={() => onChangeFaceMode(currentUrl, 'crop_head')}
              >
                ตัดหัวออก
              </button>
            )}
            <button
              type="button"
              role="radio"
              aria-checked={effectiveMode === 'blur_face'}
              className={effectiveMode === 'blur_face' ? 'active' : ''}
              onClick={() => onChangeFaceMode(currentUrl, 'blur_face')}
            >
              เบลอหน้า
            </button>
            <button
              type="button"
              role="radio"
              aria-checked={effectiveMode === 'original'}
              className={effectiveMode === 'original' ? 'active' : ''}
              onClick={() => onChangeFaceMode(currentUrl, 'original')}
            >
              ต้นฉบับ
            </button>
          </div>
          {(effectiveMode === 'crop_head' || effectiveMode === 'blur_face') && (
            <div className="m-gallery-face-bar__hint">
              ซ่อนหน้านางแบบแล้ว เพื่อไม่ให้ชนกับใบหน้าตัวละคร
            </div>
          )}
        </div>
      )}
    </div>
  );
}
