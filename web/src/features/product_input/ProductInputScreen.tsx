import { useEffect, useRef, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { ApiException } from '../../core/api/client';
import { Button } from '../../shared/ui';
import { Icon } from '../../shared/ui';
import { generatePreview } from '../creative_preview/creativeRepository';
import { createProject, type ProjectSummary } from '../projects/projectsRepository';
import { useCreativePreview } from '../creative_preview/CreativePreviewContext';
import {
  createShopeeExtensionBridge,
  snapshotToProduct,
  type ShopeeExtensionSnapshot,
} from './extensionBridge';
import { filterProductImages } from './imageFilter';
import type { ShopeeProduct } from './shopeeClientExtractor';
import { uploadImageViaPresignedUrl } from './uploadApi';
import { ExtensionBanner } from './ExtensionBanner';
import { ShopeeSyncCard } from './components/ShopeeSyncCard';
import { CharacterPicker } from './components/CharacterPicker';
import {
  canSelectMoreProductImages,
  isSupportedShopeeSnapshotUrl,
  resolveGalleryImageSrc,
  validateProductInputSubmission,
  type CharacterMode,
} from './productInputRules';

const SUGGESTION_CHIPS = [
  'รีวิวจริงใจ ไม่ขายตรง',
  'เน้นโชว์จุดเด่นสินค้า',
  'สไตล์เล่าเรื่องชีวิตประจำวัน',
];

interface ProductInputState {
  brief: string;
  characterMode: CharacterMode;
  faceConsent: boolean;
  characterImageUrl: string | null;
  selectedCharacterId: string | null;
  product: ShopeeProduct | null;
  selectedImageIndexes: Set<number>;
  error: string | null;
  isExtracting: boolean;
}

const initialState: ProductInputState = {
  brief: '',
  characterMode: 'ai',
  faceConsent: false,
  characterImageUrl: null,
  selectedCharacterId: null,
  product: null,
  selectedImageIndexes: new Set(),
  error: null,
  isExtracting: false,
};

export function ProductInputScreen() {
  const navigate = useNavigate();
  const preview = useCreativePreview();
  const [state, setState] = useState<ProductInputState>(initialState);
  const [galleryIndex, setGalleryIndex] = useState<number | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const extractSeqRef = useRef(0);
  const stateRef = useRef(state);
  stateRef.current = state;
  // Deferred upload state: local blob previews are shown immediately, the
  // real upload happens only on Submit. pendingFiles maps blob URL -> File;
  // uploadedUrls caches blob URL -> publicUrl so a retry never re-uploads.
  const pendingFilesRef = useRef<Map<string, File>>(new Map());
  const uploadedUrlsRef = useRef<Map<string, string>>(new Map());
  const characterFileRef = useRef<File | null>(null);
  const characterBlobUrlRef = useRef<string | null>(null);

  // Zero-paste auto-sync: listen for Shopee snapshots pushed by the
  // extension. Snapshot URLs are validated before being accepted.
  useEffect(() => {
    const bridge = createShopeeExtensionBridge();
    const disconnect = bridge.connect(
      (snapshot: ShopeeExtensionSnapshot) => {
        const seq = ++extractSeqRef.current;
        if (!isSupportedShopeeSnapshotUrl(snapshot.url)) {
          setState((prev) => ({
            ...prev,
            product: null,
            isExtracting: false,
            error:
              'ได้รับหน้าเว็บที่ไม่ใช่โดเมน Shopee ที่รองรับ (shopee.co.th / s.shopee.co.th) จึงไม่ดึงข้อมูล',
          }));
          return;
        }
        const product = snapshotToProduct(snapshot);
        revokePendingBlobs();
        setState((prev) => ({
          ...prev,
          product,
          isExtracting: true,
          error: null,
          selectedImageIndexes: new Set(),
        }));
        void filterProductImages(product).then((filtered) => {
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

  function selectedImages(): string[] {
    const p = state.product;
    if (!p || p.images.length === 0) return [];
    return [...state.selectedImageIndexes]
      .filter((i) => i >= 0 && i < p.images.length)
      .sort((a, b) => a - b)
      .map((i) => p.images[i]);
  }

  async function submit() {
    const current = stateRef.current;
    const validationError = validateProductInputSubmission({
      hasProduct: current.product !== null,
      selectedImageCount: current.selectedImageIndexes.size,
      characterMode: current.characterMode,
      faceConsent: current.faceConsent,
      hasCharacterImage: current.characterImageUrl !== null,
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
    let project: ProjectSummary;
    try {
      project = await createProject({
        productUrl:
          current.product?.shopId && current.product?.itemId
            ? `https://shopee.co.th/product/${current.product.shopId}/${current.product.itemId}`
            : '',
        productTitle: current.product?.title ?? '',
        referenceImages: resolvedImages,
        brief: current.brief,
        format: '9:16',
        characterId:
          current.characterMode === 'saved' ? current.selectedCharacterId ?? undefined : undefined,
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
    preview.registerPreviewAbort(controller);
    preview.beginPreview(resolvedImages, resolvedCharacterImageUrl, current.product?.title ?? '');
    // Transition immediately so the user sees AiThinkingView from the first
    // moment; the request keeps running in the background.
    navigate(`/projects/${encodeURIComponent(project.id)}/preview`);
    try {
      const plan = await generatePreview(
        {
          projectId: project.id,
          productTitle: current.product?.title ?? '',
          productFacts: [],
          unknowns: [],
          brief: current.brief,
          format: '9:16',
          character:
            current.characterMode === 'upload' && current.characterImageUrl
              ? 'Use the uploaded face reference image for the main character.'
              : current.characterMode === 'saved' && current.characterImageUrl
                ? 'Use the saved character reference image for the main character.'
                : 'AI-designed character',
          productImages: resolvedImages,
        },
        controller.signal,
      );
      preview.completePreview(plan);
    } catch (e) {
      if (e instanceof DOMException && e.name === 'AbortError') {
        // Cancelled by the user — AiThinkingView already navigated away and
        // failPreview was set there; do not overwrite that state.
        return;
      }
      preview.failPreview(
        e instanceof ApiException
          ? e.message
          : 'สร้าง Creative Preview ไม่สำเร็จ กรุณาลองอีกครั้ง',
      );
    } finally {
      setSubmitting(false);
    }
  }

  const product = state.product;
  const charLabel =
    state.characterMode === 'ai'
      ? 'ตัวละคร AI'
      : state.characterMode === 'upload'
        ? 'รูปใบหน้าของคุณ'
        : state.selectedCharacterId
          ? 'จากคลังตัวละคร ✓'
          : 'จากคลังตัวละคร';
  const readyState = !product
    ? { tone: 'waiting', label: 'รอซิงก์สินค้า' }
    : state.selectedImageIndexes.size === 0
      ? { tone: 'danger', label: 'บังคับเลือกอย่างน้อย 1 รูป' }
      : state.selectedImageIndexes.size >= 49
        ? { tone: 'ready', label: 'ครบโควตาสูงสุด 49 รูป' }
        : { tone: 'ready', label: 'พร้อมสร้าง' };

  return (
    <>
      <div className="app-content product-input-page">
        <ExtensionBanner />
        <div className="product-input-grid">
          <div className="product-input-main">
            <ShopeeSyncCard
              product={product}
              extracting={state.isExtracting}
              error={state.error}
              selectedIndexes={state.selectedImageIndexes}
              onToggleImage={toggleImage}
              onOpenLightbox={(index) => setGalleryIndex(index)}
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
                setState((prev) => ({
                  ...prev,
                  characterMode: mode,
                  selectedCharacterId: null,
                  characterImageUrl: null,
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
              onSelectedCharacterChange={(char) =>
                setState((prev) => ({
                  ...prev,
                  selectedCharacterId: char?.id ?? null,
                  characterImageUrl: char?.sourceUri ?? null,
                }))
              }
              onCharacterFileSelected={handleCharacterFileSelected}
            />

            <section className="ui-card sync-card" aria-label="คำแนะนำเพิ่มเติมให้ AI">
              <h2 className="sync-card__title">
                อยากบอกอะไรกับ AI เพิ่มเติมไหม?{' '}
                <span className="sync-card__optional">(ไม่บังคับ)</span>
              </h2>
              <textarea
                className="sync-brief-input"
                rows={3}
                placeholder="เช่น อยากได้คลิปแนวรีวิวจริงใจ ไม่ขายตรง..."
                value={state.brief}
                onChange={(e) =>
                  setState((prev) => ({ ...prev, brief: e.target.value }))
                }
                aria-label="คำแนะนำเพิ่มเติมให้ AI"
              />
              <div className="suggestion-chips">
                {SUGGESTION_CHIPS.map((chip) => (
                  <button
                    key={chip}
                    type="button"
                    className="sync-brief-chip"
                    onClick={() =>
                      setState((prev) => ({ ...prev, brief: chip }))
                    }
                  >
                    + {chip}
                  </button>
                ))}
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
                disabled={!product || state.selectedImageIndexes.size === 0}
                loading={submitting}
                onClick={() => void submit()}
              >
                <Icon name="sparkles" size={16} />
                สร้าง Video Prompt
              </Button>
              <p className="product-summary__footnote">
                ยังไม่หักเงินในขั้นตอนนี้ — คุณจะได้ตรวจและแก้ Prompt + เห็นราคาก่อนกด Generate เสมอ
              </p>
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
