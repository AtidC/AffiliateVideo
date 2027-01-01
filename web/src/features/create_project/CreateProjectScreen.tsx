import { useEffect, useRef, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { ApiException } from '../../core/api/client';
import { Button } from '../../shared/ui';
import { Icon } from '../../shared/ui';
import { createCharacter } from '../characters/charactersRepository';
import { CHARACTER_CONSENT_VERSION } from '../characters/characterValidation';
import { generateVideoPrompt } from '../prompt_studio/promptRepository';
import type { VideoReferenceItem } from '../prompt_studio/videoPromptPlan';
import { createProject, type ProjectSummary } from '../projects/projectsRepository';
import { usePromptStudio } from '../prompt_studio/PromptStudioContext';
import {
  createShopeeExtensionBridge,
  snapshotSignature,
  snapshotToProduct,
  type ShopeeExtensionSnapshot,
} from './extensionBridge';
import { filterProductImages } from './imageFilter';
import type { ShopeeProduct } from './shopeeClientExtractor';
import { prepareVoiceAudioWav } from '../../core/audio/wavEncoder';
import {
  uploadAudioViaPresignedUrl,
  uploadImageViaPresignedUrl,
  uploadVideoViaPresignedUrl,
} from './uploadApi';
import { ExtensionBanner } from './ExtensionBanner';
import { ShopeeSyncCard } from './components/ShopeeSyncCard';
import { CharacterPicker } from './components/CharacterPicker';
import { VideoReferencePicker } from './components/VideoReferencePicker';
import {
  BRIEF_GOALS,
  BRIEF_PRESETS,
  type BriefGoal,
  type BriefPreset,
} from './briefPresets';
import {
  MAX_PRODUCT_IMAGES,
  MAX_REFERENCE_VIDEOS,
  canSelectMoreProductImages,
  hasDisallowedTitleChars,
  isSupportedShopeeSnapshotUrl,
  resolveAutoCharacterName,
  resolveGalleryImageSrc,
  sanitizeShopeeTitle,
  validateProductInputSubmission,
  type CharacterMode,
} from './createProjectRules';

interface ProductInputState {
  brief: string;
  characterMode: CharacterMode;
  faceConsent: boolean;
  characterImageUrl: string | null;
  characterName: string;
  selectedCharacterId: string | null;
  voiceAudioUrl: string | null;
  voiceFileName: string;
  hasNewVoiceFile: boolean;
  secondaryVoiceAudioUrl: string | null;
  secondaryVoiceFileName: string;
  hasNewSecondaryVoiceFile: boolean;
  voiceConsent: boolean;
  videoReferences: VideoReferenceItem[];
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
  characterMode: 'ai',
  faceConsent: false,
  characterImageUrl: null,
  characterName: '',
  selectedCharacterId: null,
  voiceAudioUrl: null,
  voiceFileName: '',
  hasNewVoiceFile: false,
  secondaryVoiceAudioUrl: null,
  secondaryVoiceFileName: '',
  hasNewSecondaryVoiceFile: false,
  voiceConsent: false,
  videoReferences: [],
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
  const preview = usePromptStudio();
  const [state, setState] = useState<ProductInputState>(initialState);
  const [briefGoal, setBriefGoal] = useState<BriefGoal>('convert');
  const [selectedPresetId, setSelectedPresetId] = useState<string | null>(null);
  const [galleryIndex, setGalleryIndex] = useState<number | null>(null);
  const [previewVideoUrl, setPreviewVideoUrl] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const extractSeqRef = useRef(0);
  const lastSnapshotKeyRef = useRef('');
  const userEditedTitleRef = useRef(false);
  const stateRef = useRef(state);
  stateRef.current = state;
  // Deferred upload state: local blob previews are shown immediately, the
  // real upload happens only on Submit. pendingFiles maps blob URL -> File;
  // uploadedUrls caches blob URL -> publicUrl so a retry never re-uploads.
  const pendingFilesRef = useRef<Map<string, File>>(new Map());
  const uploadedUrlsRef = useRef<Map<string, string>>(new Map());
  const characterFileRef = useRef<File | null>(null);
  const characterBlobUrlRef = useRef<string | null>(null);
  const savedCharacterIdRef = useRef<Map<string, string>>(new Map());
  const voiceFileRef = useRef<File | null>(null);
  const voiceBlobUrlRef = useRef<string | null>(null);
  const uploadedVoiceUrlRef = useRef<Map<string, string>>(new Map());
  const secondaryVoiceFileRef = useRef<File | null>(null);
  const secondaryVoiceBlobUrlRef = useRef<string | null>(null);
  const uploadedSecondaryVoiceUrlRef = useRef<Map<string, string>>(new Map());
  const pendingVideoFilesRef = useRef<Map<string, File>>(new Map());
  const uploadedVideoUrlsRef = useRef<Map<string, string>>(new Map());

  // Zero-paste auto-sync: listen for Shopee snapshots pushed by the
  // extension. Snapshot URLs are validated before being accepted.
  useEffect(() => {
    const bridge = createShopeeExtensionBridge();
    const disconnect = bridge.connect(
      (snapshot: ShopeeExtensionSnapshot) => {
        if (!isSupportedShopeeSnapshotUrl(snapshot.url)) {
          lastSnapshotKeyRef.current = '';
          userEditedTitleRef.current = false;
          setState((prev) => ({
            ...prev,
            product: null,
            productTitle: '',
            titleAutoCleaned: false,
            isExtracting: false,
            error:
              'ได้รับหน้าเว็บที่ไม่ใช่โดเมน Shopee ที่รองรับ (shopee.co.th / s.shopee.co.th) จึงไม่ดึงข้อมูล',
          }));
          return;
        }
        const sig = snapshotSignature(snapshot);
        if (sig === lastSnapshotKeyRef.current) {
          // Same snapshot re-delivered after tab-focus reconnect: preserve
          // user selections, local uploads, and title edits.
          return;
        }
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
              if (
                !prev.product ||
                prev.product.shopId !== incoming.shopId ||
                prev.product.itemId !== incoming.itemId
              ) {
                return prev;
              }
              const seenVids = new Set(prev.product.videos ?? []);
              const extraVids = (incoming.videos ?? []).filter((u) => !seenVids.has(u));
              return {
                ...prev,
                product: {
                  ...prev.product,
                  title: incoming.title,
                  ...(extraVids.length > 0
                    ? { videos: [...(prev.product.videos ?? []), ...extraVids] }
                    : {}),
                },
                ...(incoming.title !== existing.title && !userEditedTitleRef.current
                  ? {
                      productTitle: cleanedNext,
                      titleAutoCleaned: cleanedNext !== incoming.title.trim(),
                    }
                  : {}),
              };
            });
          }
          void filterProductImages(incoming).then((filtered) => {
            if (seq !== extractSeqRef.current) return;
            setState((prev) => {
              if (
                !prev.product ||
                prev.product.shopId !== filtered.shopId ||
                prev.product.itemId !== filtered.itemId
              ) {
                return prev;
              }
              const seen = new Set(prev.product.images);
              const extras = filtered.images.filter((url) => !seen.has(url));
              if (extras.length === 0) return prev;
              return {
                ...prev,
                product: {
                  ...prev.product,
                  images: [...prev.product.images, ...extras],
                },
              };
            });
          });
          return;
        }

        const cleanedTitle = sanitizeShopeeTitle(incoming.title);
        userEditedTitleRef.current = false;
        revokePendingBlobs();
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
          setState((prev) => ({
            ...prev,
            product: filtered,
            isExtracting: false,
          }));
        });
      },
      (error) => {
        setState((prev) => ({
          ...prev,
          error: `ไม่สามารถเชื่อมต่อ Chrome Extension: ${error}`,
        }));
      },
    );
    return () => {
      disconnect();
      revokePendingBlobs();
      revokeCharacterBlob();
      revokeVoiceBlob();
      revokeSecondaryVoiceBlob();
      revokeVideoBlobs();
    };
  }, []);

  function revokePendingBlobs() {
    for (const blobUrl of pendingFilesRef.current.keys()) {
      URL.revokeObjectURL(blobUrl);
    }
    pendingFilesRef.current.clear();
    // A new Shopee sync invalidates the upload cache as well.
    uploadedUrlsRef.current.clear();
  }

  function revokeCharacterBlob() {
    if (characterBlobUrlRef.current) {
      URL.revokeObjectURL(characterBlobUrlRef.current);
      uploadedUrlsRef.current.delete(characterBlobUrlRef.current);
      characterBlobUrlRef.current = null;
    }
    characterFileRef.current = null;
  }

  function revokeVoiceBlob() {
    if (voiceBlobUrlRef.current) {
      URL.revokeObjectURL(voiceBlobUrlRef.current);
      uploadedVoiceUrlRef.current.delete(voiceBlobUrlRef.current);
      voiceBlobUrlRef.current = null;
    }
    voiceFileRef.current = null;
  }

  function handleVoiceFileSelected(file: File, previewUrl: string) {
    revokeVoiceBlob();
    voiceFileRef.current = file;
    voiceBlobUrlRef.current = previewUrl;
    setState((prev) => ({
      ...prev,
      voiceAudioUrl: previewUrl,
      voiceFileName: file.name,
      hasNewVoiceFile: true,
      error: null,
    }));
  }

  function handleVoiceClear() {
    revokeVoiceBlob();
    setState((prev) => ({
      ...prev,
      voiceAudioUrl: null,
      voiceFileName: '',
      hasNewVoiceFile: false,
      voiceConsent: prev.hasNewSecondaryVoiceFile ? prev.voiceConsent : false,
    }));
  }

  function revokeSecondaryVoiceBlob() {
    if (secondaryVoiceBlobUrlRef.current) {
      URL.revokeObjectURL(secondaryVoiceBlobUrlRef.current);
      uploadedSecondaryVoiceUrlRef.current.delete(secondaryVoiceBlobUrlRef.current);
      secondaryVoiceBlobUrlRef.current = null;
    }
    secondaryVoiceFileRef.current = null;
  }

  function handleSecondaryVoiceFileSelected(file: File, previewUrl: string) {
    revokeSecondaryVoiceBlob();
    secondaryVoiceFileRef.current = file;
    secondaryVoiceBlobUrlRef.current = previewUrl;
    setState((prev) => ({
      ...prev,
      secondaryVoiceAudioUrl: previewUrl,
      secondaryVoiceFileName: file.name,
      hasNewSecondaryVoiceFile: true,
      error: null,
    }));
  }

  function handleSecondaryVoiceClear() {
    revokeSecondaryVoiceBlob();
    setState((prev) => ({
      ...prev,
      secondaryVoiceAudioUrl: null,
      secondaryVoiceFileName: '',
      hasNewSecondaryVoiceFile: false,
      voiceConsent: prev.hasNewVoiceFile ? prev.voiceConsent : false,
    }));
  }

  function revokeVideoBlobs() {
    for (const blobUrl of pendingVideoFilesRef.current.keys()) {
      URL.revokeObjectURL(blobUrl);
    }
    pendingVideoFilesRef.current.clear();
    uploadedVideoUrlsRef.current.clear();
  }

  function handleAddVideoRefs(files: File[]) {
    const remaining = MAX_REFERENCE_VIDEOS - stateRef.current.videoReferences.length;
    if (remaining <= 0) return;
    const toAdd = files.slice(0, remaining);
    const items: VideoReferenceItem[] = [];
    for (const file of toAdd) {
      const blobUrl = URL.createObjectURL(file);
      pendingVideoFilesRef.current.set(blobUrl, file);
      items.push({
        url: blobUrl,
        startSec: 0,
        endSec: 0,
        purpose: 'demo_action',
        note: '',
        timingHint: '',
      });
    }
    setState((prev) => ({
      ...prev,
      videoReferences: [...prev.videoReferences, ...items],
      error: null,
    }));
  }

  function handleChangeVideoRef(index: number, patch: Partial<VideoReferenceItem>) {
    setState((prev) => ({
      ...prev,
      videoReferences: prev.videoReferences.map((item, i) =>
        i === index ? { ...item, ...patch } : item,
      ),
    }));
  }

  function handleRemoveVideoRef(index: number) {
    const target = stateRef.current.videoReferences[index];
    if (target && pendingVideoFilesRef.current.has(target.url)) {
      URL.revokeObjectURL(target.url);
      pendingVideoFilesRef.current.delete(target.url);
      uploadedVideoUrlsRef.current.delete(target.url);
    }
    setState((prev) => ({
      ...prev,
      videoReferences: prev.videoReferences.filter((_, i) => i !== index),
    }));
  }

  function handleToggleShopeeVideoRef(videoUrl: string) {
    setState((prev) => {
      const exists = prev.videoReferences.some((v) => v.url === videoUrl);
      if (exists) {
        return {
          ...prev,
          videoReferences: prev.videoReferences.filter((v) => v.url !== videoUrl),
        };
      }
      if (prev.videoReferences.length >= MAX_REFERENCE_VIDEOS) return prev;
      return {
        ...prev,
        videoReferences: [
          ...prev.videoReferences,
          {
            url: videoUrl,
            startSec: 0,
            endSec: 0,
            purpose: 'demo_action',
            note: '',
            timingHint: '',
          },
        ],
        error: null,
      };
    });
  }

  function handleFilesSelected(files: File[]) {
    if (files.length === 0) return;
    // Side effects (createObjectURL, ref writes) must run outside the
    // setState updater: React StrictMode invokes updaters twice, which
    // would create duplicate blob URLs and leak memory.
    const product = stateRef.current.product;
    if (!product) return;
    const images = [...product.images];
    const next = new Set(stateRef.current.selectedImageIndexes);
    const newUrls: string[] = [];
    for (const file of files) {
      const blobUrl = URL.createObjectURL(file);
      pendingFilesRef.current.set(blobUrl, file);
      images.push(blobUrl);
      newUrls.push(blobUrl);
      if (canSelectMoreProductImages(next.size)) {
        next.add(images.length - 1);
      }
    }
    setState((prev) => ({
      ...prev,
      product: { ...prev.product!, images },
      selectedImageIndexes: next,
    }));
  }

  function handleCharacterFileSelected(file: File, previewUrl: string) {
    revokeCharacterBlob();
    characterFileRef.current = file;
    characterBlobUrlRef.current = previewUrl;
  }

  function toggleImage(index: number) {
    setState((prev) => {
      const next = new Set(prev.selectedImageIndexes);
      if (next.has(index)) next.delete(index);
      else if (canSelectMoreProductImages(next.size)) next.add(index);
      return { ...prev, selectedImageIndexes: next };
    });
  }

  function setTargetDuration(value: number) {
    if (!Number.isFinite(value)) return;
    const clamped = Math.min(45, Math.max(2, Math.round(value)));
    setState((prev) => ({ ...prev, targetDuration: clamped }));
  }

  function handleSelectPreset(preset: BriefPreset) {
    if (selectedPresetId === preset.id) {
      setSelectedPresetId(null);
      setState((prev) => ({ ...prev, brief: '' }));
      return;
    }
    setSelectedPresetId(preset.id);
    setState((prev) => ({ ...prev, brief: preset.briefText }));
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
    const validationError = validateProductInputSubmission({
      hasProduct: current.product !== null,
      productTitle: current.productTitle,
      selectedImageCount: current.selectedImageIndexes.size,
      characterMode: current.characterMode,
      faceConsent: current.faceConsent,
      hasCharacterImage: current.characterImageUrl !== null,
      hasNewVoiceFile: current.hasNewVoiceFile || current.hasNewSecondaryVoiceFile,
      voiceConsent: current.voiceConsent,
      videoReferences: current.videoReferences,
    });
    if (validationError !== null) {
      setState((prev) => ({ ...prev, error: validationError }));
      return;
    }
    // Compute the chosen images once from the current snapshot so the
    // background request and the preview context always agree.
    const chosenImages = selectedImages();
    const characterImageUrl =
      current.characterMode === 'upload' || current.characterMode === 'saved'
        ? current.characterImageUrl
        : null;
    setSubmitting(true);
    setState((prev) => ({ ...prev, error: null }));
    // Deferred upload: resolve every selected blob: URL to a public URL
    // before touching the backend. Uploaded files are cached so a retry
    // never re-uploads the same file.
    let resolvedImages: string[];
    try {
      resolvedImages = await Promise.all(
        chosenImages.map(async (url) => {
          const cached = uploadedUrlsRef.current.get(url);
          if (cached) return cached;
          const file = pendingFilesRef.current.get(url);
          if (!file) return url;
          const publicUrl = await uploadImageViaPresignedUrl(
            file,
            file.type || 'image/jpeg',
          );
          uploadedUrlsRef.current.set(url, publicUrl);
          return publicUrl;
        }),
      );
    } catch (e) {
      setSubmitting(false);
      setState((prev) => ({
        ...prev,
        error:
          e instanceof Error
            ? `อัปโหลดรูปไม่สำเร็จ: ${e.message}`
            : 'อัปโหลดรูปไม่สำเร็จ กรุณาลองอีกครั้ง',
      }));
      return;
    }
    let resolvedCharacterImageUrl: string | null = null;
    if (current.characterMode === 'upload' && characterImageUrl) {
      const cached = uploadedUrlsRef.current.get(characterImageUrl);
      if (cached) {
        resolvedCharacterImageUrl = cached;
      } else {
        const file = characterFileRef.current;
        if (file) {
          try {
            resolvedCharacterImageUrl = await uploadImageViaPresignedUrl(
              file,
              file.type || 'image/jpeg',
            );
            uploadedUrlsRef.current.set(characterImageUrl, resolvedCharacterImageUrl);
          } catch (e) {
            setSubmitting(false);
            setState((prev) => ({
              ...prev,
              error:
                e instanceof Error
                  ? `อัปโหลดรูปใบหน้าไม่สำเร็จ: ${e.message}`
                  : 'อัปโหลดรูปใบหน้าไม่สำเร็จ กรุณาลองอีกครั้ง',
            }));
            return;
          }
        } else {
          resolvedCharacterImageUrl = characterImageUrl;
        }
      }
    } else if (current.characterMode === 'saved' && characterImageUrl) {
      resolvedCharacterImageUrl = characterImageUrl;
    }
    let resolvedVoiceAudioUrl: string | null = null;
    if (current.voiceAudioUrl) {
      const cachedVoice = uploadedVoiceUrlRef.current.get(current.voiceAudioUrl);
      if (cachedVoice) {
        resolvedVoiceAudioUrl = cachedVoice;
      } else if (voiceFileRef.current) {
        try {
          const prepared = await prepareVoiceAudioWav(voiceFileRef.current);
          resolvedVoiceAudioUrl = await uploadAudioViaPresignedUrl(prepared.blob);
          uploadedVoiceUrlRef.current.set(current.voiceAudioUrl, resolvedVoiceAudioUrl);
        } catch (e) {
          setSubmitting(false);
          setState((prev) => ({
            ...prev,
            error:
              e instanceof Error
                ? `อัปโหลดไฟล์เสียงไม่สำเร็จ: ${e.message}`
                : 'อัปโหลดไฟล์เสียงไม่สำเร็จ กรุณาลองอีกครั้ง',
          }));
          return;
        }
      } else if (!current.voiceAudioUrl.startsWith('blob:')) {
        resolvedVoiceAudioUrl = current.voiceAudioUrl;
      }
    }
    let resolvedSecondaryVoiceAudioUrl: string | null = null;
    if (current.secondaryVoiceAudioUrl && current.characterMode !== 'none') {
      const cachedSecondary = uploadedSecondaryVoiceUrlRef.current.get(
        current.secondaryVoiceAudioUrl,
      );
      if (cachedSecondary) {
        resolvedSecondaryVoiceAudioUrl = cachedSecondary;
      } else if (secondaryVoiceFileRef.current) {
        try {
          const prepared = await prepareVoiceAudioWav(secondaryVoiceFileRef.current);
          resolvedSecondaryVoiceAudioUrl = await uploadAudioViaPresignedUrl(prepared.blob);
          uploadedSecondaryVoiceUrlRef.current.set(
            current.secondaryVoiceAudioUrl,
            resolvedSecondaryVoiceAudioUrl,
          );
        } catch (e) {
          setSubmitting(false);
          setState((prev) => ({
            ...prev,
            error:
              e instanceof Error
                ? `อัปโหลดไฟล์เสียงคนที่ 2 ไม่สำเร็จ: ${e.message}`
                : 'อัปโหลดไฟล์เสียงคนที่ 2 ไม่สำเร็จ กรุณาลองอีกครั้ง',
          }));
          return;
        }
      } else if (!current.secondaryVoiceAudioUrl.startsWith('blob:')) {
        resolvedSecondaryVoiceAudioUrl = current.secondaryVoiceAudioUrl;
      }
    }
    let resolvedVideoReferences: VideoReferenceItem[] = [];
    if (current.videoReferences.length > 0) {
      try {
        resolvedVideoReferences = await Promise.all(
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
        setSubmitting(false);
        setState((prev) => ({
          ...prev,
          error:
            e instanceof Error
              ? `อัปโหลดวิดีโออ้างอิงไม่สำเร็จ: ${e.message}`
              : 'อัปโหลดวิดีโออ้างอิงไม่สำเร็จ กรุณาลองอีกครั้ง',
        }));
        return;
      }
    }
    let resolvedCharacterId: string | undefined =
      current.characterMode === 'saved' ? current.selectedCharacterId ?? undefined : undefined;
    if (current.characterMode === 'upload' && resolvedCharacterImageUrl && current.faceConsent) {
      const cachedCharId = savedCharacterIdRef.current.get(resolvedCharacterImageUrl);
      if (cachedCharId) {
        resolvedCharacterId = cachedCharId;
      } else {
        try {
          const created = await createCharacter({
            name: resolveAutoCharacterName(
              current.characterName,
              characterFileRef.current?.name,
            ),
            sourceUri: resolvedCharacterImageUrl,
            voiceAudioUri: resolvedVoiceAudioUrl ?? undefined,
            consentAccepted: true,
            consentVersion: CHARACTER_CONSENT_VERSION,
          });
          savedCharacterIdRef.current.set(resolvedCharacterImageUrl, created.id);
          resolvedCharacterId = created.id;
        } catch {
          // Non-blocking: do not block preview generation if library save fails.
        }
      }
    }
    const voiceMode: 'character' | 'offscreen' =
      current.characterMode === 'none' ? 'offscreen' : 'character';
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
        characterId: resolvedCharacterId,
        voiceAudioUrl: resolvedVoiceAudioUrl ?? undefined,
      });
    } catch (e) {
      setSubmitting(false);
      setState((prev) => ({
        ...prev,
        error:
          e instanceof ApiException
            ? e.message
            : 'สร้างโปรเจกต์ไม่สำเร็จ กรุณาลองอีกครั้ง',
      }));
      return;
    }
    const controller = new AbortController();
    preview.registerPromptAbort(controller);
    const cleanTitle = current.productTitle.trim();
    preview.beginPromptGeneration(
      resolvedImages,
      resolvedCharacterImageUrl,
      cleanTitle,
      resolvedVoiceAudioUrl,
      voiceMode,
      resolvedSecondaryVoiceAudioUrl,
      resolvedVideoReferences,
    );
    preview.setGenerationSettings(current.targetDuration, preview.resolution);
    // Transition immediately so the user sees AiThinkingView from the first
    // moment; the request keeps running in the background.
    navigate(`/projects/${encodeURIComponent(project.id)}/prompt`, {
      state: { from: '/create' },
    });
    try {
      const plan = await generateVideoPrompt(
        {
          projectId: project.id,
          productTitle: cleanTitle,
          productFacts: [],
          unknowns: [],
          brief: current.brief,
          format: '9:16',
          character:
            current.characterMode === 'none'
              ? 'No on-screen presenter (product-focused / hands-only visual demo with off-screen Thai voice-over narration).'
              : current.characterMode === 'upload' && current.characterImageUrl
                ? 'Use the uploaded face reference image for the main character.'
                : current.characterMode === 'saved' && current.characterImageUrl
                  ? 'Use the saved character reference image for the main character.'
                  : 'AI-designed character',
          productImages: resolvedImages,
          durationSeconds: current.targetDuration,
          characterImageUrl: resolvedCharacterImageUrl ?? undefined,
          voiceAudioUrl: resolvedVoiceAudioUrl ?? undefined,
          secondaryVoiceAudioUrl: resolvedSecondaryVoiceAudioUrl ?? undefined,
          voiceMode,
          videoReferences:
            resolvedVideoReferences.length > 0 ? resolvedVideoReferences : undefined,
        },
        controller.signal,
      );
      preview.completePromptGeneration(plan);
    } catch (e) {
      if (e instanceof DOMException && e.name === 'AbortError') {
        // Cancelled by the user — AiThinkingView already navigated away and
        // failPromptGeneration was set there; do not overwrite that state.
        return;
      }
      preview.failPromptGeneration(
        e instanceof ApiException
          ? e.message
          : 'สร้าง Video Prompt ไม่สำเร็จ กรุณาลองอีกครั้ง',
      );
    } finally {
      setSubmitting(false);
    }
  }

  const product = state.product;
  const activePreset =
    BRIEF_PRESETS.find((p) => p.id === selectedPresetId) ?? null;
  const charLabel =
    state.characterMode === 'ai'
      ? 'ตัวละคร AI'
      : state.characterMode === 'none'
        ? 'บรรยาย (Off-Screen)'
        : state.characterMode === 'upload'
          ? 'รูปใบหน้าของคุณ'
          : state.selectedCharacterId
            ? 'จากคลังตัวละคร ✓'
            : 'จากคลังตัวละคร';
  const readyState = !product
    ? { tone: 'waiting', label: 'รอซิงก์สินค้า' }
    : state.selectedImageIndexes.size === 0
      ? { tone: 'danger', label: 'บังคับเลือกอย่างน้อย 1 รูป' }
      : state.selectedImageIndexes.size >= MAX_PRODUCT_IMAGES
        ? { tone: 'ready', label: `ครบโควตาสูงสุด ${MAX_PRODUCT_IMAGES} รูป` }
        : { tone: 'ready', label: 'พร้อมสร้าง' };

  return (
    <>
      <div className="app-content product-input-page">
        <ExtensionBanner />
        <div className="product-input-grid">
          <div className="product-input-main">
            <ShopeeSyncCard
              product={product}
              productTitle={state.productTitle}
              titleAutoCleaned={state.titleAutoCleaned}
              onTitleChange={(nextTitle) => {
                userEditedTitleRef.current = true;
                setState((prev) => ({
                  ...prev,
                  productTitle: nextTitle,
                  titleAutoCleaned: false,
                }));
              }}
              extracting={state.isExtracting}
              error={state.error}
              selectedIndexes={state.selectedImageIndexes}
              onToggleImage={toggleImage}
              onOpenLightbox={(index) => setGalleryIndex(index)}
              selectedVideoUrls={new Set(state.videoReferences.map((v) => v.url))}
              onToggleVideo={handleToggleShopeeVideoRef}
              onOpenVideoPreview={setPreviewVideoUrl}
              onFilesSelected={handleFilesSelected}
            />
          </div>

          <aside className="product-input-side">
            <CharacterPicker
              mode={state.characterMode}
              onModeChange={(mode) => {
                // Clicking the already-active card must not wipe the chosen
                // character image; leaving `upload` must release its blob.
                if (mode === state.characterMode) return;
                if (state.characterMode === 'upload') revokeCharacterBlob();
                // Switching away from `saved` clears a character-linked (non-uploaded) voice URL.
                const clearSavedVoice =
                  state.characterMode === 'saved' && !state.hasNewVoiceFile;
                setState((prev) => ({
                  ...prev,
                  characterMode: mode,
                  selectedCharacterId: null,
                  characterImageUrl: null,
                  characterName: '',
                  ...(clearSavedVoice ? { voiceAudioUrl: null } : {}),
                }));
              }}
              characterImageUrl={state.characterImageUrl}
              onCharacterImageChange={(url) =>
                setState((prev) => ({ ...prev, characterImageUrl: url }))
              }
              faceConsent={state.faceConsent}
              onFaceConsentChange={(consent) =>
                setState((prev) => ({ ...prev, faceConsent: consent }))
              }
              selectedCharacterId={state.selectedCharacterId}
              onSelectedCharacterChange={(char) => {
                if (char?.voiceAudioUri && !stateRef.current.hasNewVoiceFile) {
                  revokeVoiceBlob();
                }
                setState((prev) => ({
                  ...prev,
                  selectedCharacterId: char?.id ?? null,
                  characterImageUrl: char?.sourceUri ?? null,
                  ...(prev.hasNewVoiceFile
                    ? {}
                    : { voiceAudioUrl: char?.voiceAudioUri ?? null }),
                }));
              }}
              onCharacterFileSelected={handleCharacterFileSelected}
              characterName={state.characterName}
              onCharacterNameChange={(characterName) =>
                setState((prev) => ({ ...prev, characterName }))
              }
              voiceAudioUrl={state.voiceAudioUrl}
              voiceFileName={state.voiceFileName}
              hasNewVoiceFile={state.hasNewVoiceFile}
              voiceConsent={state.voiceConsent}
              onVoiceFileSelected={handleVoiceFileSelected}
              onVoiceClear={handleVoiceClear}
              onVoiceConsentChange={(voiceConsent) =>
                setState((prev) => ({ ...prev, voiceConsent }))
              }
              secondaryVoiceAudioUrl={state.secondaryVoiceAudioUrl}
              secondaryVoiceFileName={state.secondaryVoiceFileName}
              hasNewSecondaryVoiceFile={state.hasNewSecondaryVoiceFile}
              onSecondaryVoiceFileSelected={handleSecondaryVoiceFileSelected}
              onSecondaryVoiceClear={handleSecondaryVoiceClear}
            />

            <VideoReferencePicker
              items={state.videoReferences}
              onAddFiles={handleAddVideoRefs}
              onChange={handleChangeVideoRef}
              onRemove={handleRemoveVideoRef}
              disabled={submitting}
            />

            

            <section className="ui-card sync-card" aria-label="คำแนะนำเพิ่มเติมให้ AI">
              <div>
                <h2 className="sync-card__title" style={{ margin: 0 }}>
                  อยากได้ Video แบบไหน บอกได้เลย{' '}
                  <span className="sync-card__optional">(ไม่บังคับ)</span>
                </h2>
                <p className="brief-helper">
                  ยังไม่มีไอเดีย? เลือกเป้าหมายแล้วกดแนวคลิปที่อยากได้ด้านล่าง
                </p>
              </div>

               <textarea
                  className="sync-brief-input"
                  rows={3}
                  placeholder="เช่น อยากได้คลิปแนวรีวิวจริงใจ ไม่ขายตรง... จบคลิปด้วยการพูดเชิญชวนให้กดซื้อสินค้า"
                  value={state.brief}
                  onChange={(e) => {
                    const nextValue = e.target.value;
                    if (
                      selectedPresetId !== null &&
                      activePreset?.briefText !== nextValue
                    ) {
                      setSelectedPresetId(null);
                    }
                    setState((prev) => ({ ...prev, brief: nextValue }));
                  }}
                  aria-label="คำแนะนำเพิ่มเติมให้ AI"
                />

              <div className="brief-goal-tabs" role="tablist" aria-label="เป้าหมายของวิดีโอ">
                {BRIEF_GOALS.map((goal) => {
                  const active = briefGoal === goal.id;
                  return (
                    <button
                      key={goal.id}
                      type="button"
                      role="tab"
                      aria-selected={active}
                      className={`brief-goal-tab${active ? ' brief-goal-tab--active' : ''}`}
                      onClick={() => setBriefGoal(goal.id)}
                    >
                      {goal.label}
                    </button>
                  );
                })}
              </div>

              {(() => {
                const goalPresets = BRIEF_PRESETS.filter((p) => p.goal === briefGoal);
                return (
                  <>
                    <div className="brief-preset-list">
                      {goalPresets.map((preset) => {
                        const active = selectedPresetId === preset.id;
                        return (
                          <button
                            key={preset.id}
                            type="button"
                            aria-pressed={active}
                            className={`brief-preset-card${active ? ' brief-preset-card--active' : ''}`}
                            onClick={() => handleSelectPreset(preset)}
                          >
                            <div className="brief-preset-card__head">
                              <span className="brief-preset-card__title">
                                {active && <Icon name="check" size={14} />}
                                {preset.title}
                              </span>
                              <span className="brief-preset-card__badge">
                                {preset.effectBadge}
                              </span>
                            </div>
                            <div className="brief-preset-card__flow" aria-label="โครงเรื่อง">
                              {preset.flowSteps.map((step, i) => (
                                <span key={step} className="brief-preset-card__step">
                                  {i > 0 && (
                                    <span className="brief-preset-card__arrow" aria-hidden="true">
                                      →
                                    </span>
                                  )}
                                  {step}
                                </span>
                              ))}
                            </div>
                            <div className="brief-preset-card__foot">
                              <span className="brief-preset-card__impact">
                                {preset.viewerImpact}
                              </span>
                              <span className="brief-preset-card__meta tabular-nums">
                                ~{preset.recommendedSeconds} วิ
                              </span>
                            </div>
                          </button>
                        );
                      })}
                    </div>

                    {activePreset &&
                      activePreset.recommendedSeconds !== state.targetDuration && (
                        <div className="brief-duration-hint">
                          <span>
                            แนวนี้เหมาะกับ ~{activePreset.recommendedSeconds} วินาที
                          </span>
                          <button
                            type="button"
                            className="brief-duration-hint__btn"
                            onClick={() =>
                              setTargetDuration(activePreset.recommendedSeconds)
                            }
                          >
                            ปรับเวลาเป็น {activePreset.recommendedSeconds} วิ
                          </button>
                        </div>
                      )}
                  </>
                );
              })()}
            </section>

            <section className="ui-card sync-card" aria-label="เลือกความยาวคลิป">
              <div className="duration-slider__head">
                <h2 className="sync-card__title" style={{ margin: 0 }}>
                  ความยาวคลิปที่ต้องการ{' '}
                </h2>
                <div className="duration-slider__input">
                  <input
                    type="number"
                    min={2}
                    max={45}
                    value={state.targetDuration}
                    onChange={(e) => setTargetDuration(Number(e.target.value))}
                    aria-label="ความยาวคลิปเป็นวินาที (ตัวเลข)"
                  />
                  <span>วินาที</span>
                </div>
              </div>
              <input
                className="studio-range"
                type="range"
                min={2}
                max={45}
                value={state.targetDuration}
                onChange={(e) => setTargetDuration(Number(e.target.value))}
                aria-label="ความยาวคลิปเป็นวินาที"
              />
              <div className="duration-slider__ticks tabular-nums">
                <span>2 วิ</span>
                <span>15 วิ</span>
                <span>30 วิ</span>
                <span>45 วิ</span>
              </div>
            </section>

            <div className="product-summary">
              <div className="product-summary__head">
                <span className="product-summary__caption">ความพร้อมก่อนสร้าง Prompt</span>
                <span className={`product-summary__status product-summary__status--${readyState.tone}`}>
                  {readyState.label}
                </span>
              </div>
              <div className="product-summary__headline">
                {product
                  ? `เลือกรูปสินค้า ${state.selectedImageIndexes.size} รูป · ${charLabel}`
                  : `รอซิงก์สินค้าจาก Shopee · ${charLabel}`}
              </div>
              <Button
                variant="primary"
                size="lg"
                fullWidth
                data-testid="createPreviewButton"
                disabled={
                  !product ||
                  state.selectedImageIndexes.size === 0 ||
                  state.productTitle.trim().length === 0 ||
                  hasDisallowedTitleChars(state.productTitle)
                }
                loading={submitting}
                onClick={() => void handleSubmit()}
              >
                <Icon name="sparkles" size={16} />
                สร้าง Video Prompt
              </Button>
              {state.error && (
                <p className="small" style={{ color: 'var(--color-danger)', margin: 0 }} role="alert">
                  {state.error}
                </p>
              )}
            </div>
          </aside>
        </div>
      </div>

      {galleryIndex !== null && product && (
        <ImageGallery
          images={product.images}
          initialIndex={galleryIndex}
          selectedIndexes={state.selectedImageIndexes}
          onToggle={toggleImage}
          onClose={() => setGalleryIndex(null)}
        />
      )}

      {previewVideoUrl && (
        <div
          className="gallery-overlay"
          role="dialog"
          aria-modal="true"
          aria-label="ตัวอย่างวิดีโอสินค้า"
          onClick={() => setPreviewVideoUrl(null)}
        >
          <button
            type="button"
            className="gallery-close"
            aria-label="ปิดหน้าต่างวิดีโอ"
            onClick={() => setPreviewVideoUrl(null)}
          >
            <Icon name="x" size={20} />
          </button>
          <video
            src={previewVideoUrl}
            controls
            autoPlay
            playsInline
            style={{ maxWidth: '90vw', maxHeight: '85vh', borderRadius: 12, background: '#000' }}
            onClick={(e) => e.stopPropagation()}
          />
        </div>
      )}
    </>
  );
}

function ImageGallery(props: {
  images: string[];
  initialIndex: number;
  selectedIndexes: Set<number>;
  onToggle: (index: number) => void;
  onClose: () => void;
}) {
  const { images, initialIndex, selectedIndexes, onToggle, onClose } = props;
  const [index, setIndex] = useState(initialIndex);
  const [scale, setScale] = useState(1);
  const selected = selectedIndexes.has(index);

  useEffect(() => {
    setScale(1);
  }, [index]);

  useEffect(() => {
    function onKey(e: KeyboardEvent) {
      if (e.key === 'Escape') onClose();
      if (e.key === 'ArrowLeft') setIndex((i) => Math.max(0, i - 1));
      if (e.key === 'ArrowRight')
        setIndex((i) => Math.min(images.length - 1, i + 1));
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
        <button
          type="button"
          className="icon-button"
          style={{ color: selected ? '#c9f36a' : '#fff' }}
          title="เลือกรูปนี้เป็น reference"
          onClick={() => onToggle(index)}
        >
          {selected ? '✓' : '＋'}
        </button>
      </div>
      <div className="gallery-body">
        {index > 0 && (
          <button
            type="button"
            className="gallery-nav prev"
            onClick={() => setIndex(index - 1)}
          >
            ‹
          </button>
        )}
        <img
          src={resolveGalleryImageSrc(images[index])}
          alt={`product-${index + 1}`}
          style={{ transform: `scale(${scale})` }}
          onDoubleClick={() => setScale((s) => (s > 1 ? 1 : 2.5))}
        />
        {index < images.length - 1 && (
          <button
            type="button"
            className="gallery-nav next"
            onClick={() => setIndex(index + 1)}
          >
            ›
          </button>
        )}
      </div>
    </div>
  );
}