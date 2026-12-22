import { useEffect, useRef, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { ApiException } from '../../core/api/client';
import { validateProductUrl } from '../../core/utils/validators';
import { generatePreview } from '../creative_preview/creativeRepository';
import { useCreativePreview } from '../creative_preview/CreativePreviewContext';
import {
  createShopeeExtensionBridge,
  snapshotToProduct,
  type ShopeeExtensionSnapshot,
} from './extensionBridge';
import {
  extractShopeeProduct,
  ShopeeExtractException,
  type ShopeeProduct,
} from './shopeeClientExtractor';
import { filterProductImages } from './imageFilter';
import { shopeeImageUrl } from './shopeeImage';

interface ProductInputState {
  url: string;
  brief: string;
  format: string;
  characterMode: string;
  faceConsent: boolean;
  isSubmitting: boolean;
  isExtracting: boolean;
  product: ShopeeProduct | null;
  selectedImageIndexes: Set<number>;
  error: string | null;
}

const initialState: ProductInputState = {
  url: '',
  brief: '',
  format: '9:16',
  characterMode: 'ai',
  faceConsent: false,
  isSubmitting: false,
  isExtracting: false,
  product: null,
  selectedImageIndexes: new Set(),
  error: null,
};

function friendlyApiError(e: ApiException): string {
  switch (e.code) {
    case 'provider_not_configured':
      return 'ยังไม่ได้ตั้งค่า Creative AI (DeepSeek) กรุณาตั้งค่า DEEPSEEK_API_KEY';
    case 'invalid_creative_output':
      return 'AI ส่งผลลัพธ์ไม่ถูกต้อง กรุณาลองอีกครั้ง';
    default:
      return e.message;
  }
}

export function ProductInputScreen() {
  const navigate = useNavigate();
  const { loadPlan } = useCreativePreview();
  const [state, setState] = useState<ProductInputState>(initialState);
  const [galleryIndex, setGalleryIndex] = useState<number | null>(null);
  const debounceRef = useRef<number | null>(null);
  const extractSeqRef = useRef(0);
  const stateRef = useRef(state);
  stateRef.current = state;

  useEffect(() => {
    const bridge = createShopeeExtensionBridge();
    const disconnect = bridge.connect(
      (snapshot: ShopeeExtensionSnapshot) => {
        const seq = ++extractSeqRef.current;
        if (debounceRef.current !== null) {
          window.clearTimeout(debounceRef.current);
          debounceRef.current = null;
        }
        const product = snapshotToProduct(snapshot);
        setState((prev) => ({
          ...prev,
          url: snapshot.url,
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
      if (debounceRef.current !== null) {
        window.clearTimeout(debounceRef.current);
      }
    };
  }, []);

  async function extractProduct(url: string) {
    const seq = ++extractSeqRef.current;
    setState((prev) => ({ ...prev, isExtracting: true, error: null }));
    try {
      const product = await filterProductImages(
        await extractShopeeProduct(url),
      );
      if (seq !== extractSeqRef.current) return;
      setState((prev) => ({ ...prev, product, isExtracting: false }));
    } catch (e) {
      if (seq !== extractSeqRef.current) return;
      if (e instanceof ShopeeExtractException) {
        setState((prev) => ({
          ...prev,
          isExtracting: false,
          product: null,
          error: `ดึงข้อมูลสินค้าไม่สำเร็จ: ${e.message}`,
        }));
      } else {
        setState((prev) => ({
          ...prev,
          isExtracting: false,
          product: null,
          error: 'เชื่อมต่อ Shopee ไม่สำเร็จ กรุณาตรวจสอบอินเทอร์เน็ตแล้วลองอีกครั้ง',
        }));
      }
    }
  }

  function setUrl(value: string) {
    setState((prev) => ({ ...prev, url: value, error: null }));
    if (debounceRef.current !== null) {
      window.clearTimeout(debounceRef.current);
      debounceRef.current = null;
    }
    const trimmed = value.trim();
    if (trimmed.length === 0) {
      setState((prev) => ({ ...prev, product: null }));
      return;
    }
    if (validateProductUrl(trimmed) !== null) return;
    debounceRef.current = window.setTimeout(() => {
      void extractProduct(trimmed);
    }, 600);
  }

  function toggleImage(index: number) {
    setState((prev) => {
      const next = new Set(prev.selectedImageIndexes);
      if (next.has(index)) next.delete(index);
      else next.add(index);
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
    const urlError = validateProductUrl(current.url);
    if (urlError !== null) {
      setState((prev) => ({ ...prev, error: urlError }));
      return;
    }
    if (current.characterMode === 'upload' && !current.faceConsent) {
      setState((prev) => ({
        ...prev,
        error: 'กรุณายืนยันสิทธิ์การใช้รูปภาพก่อนดำเนินการ',
      }));
      return;
    }
    setState((prev) => ({ ...prev, isSubmitting: true, error: null }));
    try {
      const product =
        current.product ?? (await extractShopeeProduct(current.url));
      const projectId = `p-${Date.now()}`;
      const plan = await generatePreview({
        projectId,
        productTitle: product.title,
        productFacts:
          product.description && product.description.length > 0
            ? [`description: ${product.description}`]
            : [],
        unknowns: [],
        brief: current.brief,
        format: current.format,
        character: current.characterMode === 'ai' ? 'AI-designed character' : '',
        productImages: selectedImages(),
      });
      loadPlan(plan);
      setState((prev) => ({ ...prev, isSubmitting: false }));
      navigate('/creative');
    } catch (e) {
      let message: string;
      if (e instanceof ShopeeExtractException) {
        message = `ดึงข้อมูลสินค้าไม่สำเร็จ: ${e.message}`;
      } else if (e instanceof ApiException) {
        message = friendlyApiError(e);
      } else {
        message = 'สร้าง Creative Preview ไม่สำเร็จ กรุณาลองอีกครั้ง';
      }
      setState((prev) => ({ ...prev, isSubmitting: false, error: message }));
    }
  }

  const product = state.product;

  return (
    <>
      <div className="app-bar">
        <h1>สร้างวิดีโอใหม่</h1>
      </div>
      <div className="app-content">
        <div className="product-input-grid">
        <div className="card">
          <p className="field-label">วางลิงก์สินค้า (Shopee TH)</p>
          <input
            className="text-field"
            data-testid="productUrlField"
            placeholder="https://shopee.co.th/..."
            value={state.url}
            onChange={(e) => setUrl(e.target.value)}
          />
          <p className="field-label" style={{ marginTop: 16 }}>
            รายละเอียดสินค้า</p>
          {state.isExtracting && (
            <div className="row" style={{ marginTop: 12 }}>
              <span className="spinner" />
              <span>กำลังดึงข้อมูลสินค้า...</span>
            </div>
          )}
          {product && (
            <div className="product-preview" data-testid="productPreviewCard">
              <div style={{ fontWeight: 600 }}>{product.title}</div>
              {product.description && product.description.length > 0 && (
                <div
                  className="muted small"
                  style={{
                    marginTop: 6,
                    display: '-webkit-box',
                    WebkitLineClamp: 6,
                    WebkitBoxOrient: 'vertical',
                    overflow: 'hidden',
                  }}
                >
                  {product.description}
                </div>
              )}
              <div className="small" style={{ marginTop: 10, fontWeight: 600 }}>
                รูปสินค้า {product.images.length} รูป — แตะเพื่อเลือกรูปที่ใช้ทำวิดีโอ
              </div>
              <div className="image-grid">
                {product.images.map((image, index) => {
                  const selected = state.selectedImageIndexes.has(index);
                  return (
                    <button
                      key={`${image}-${index}`}
                      type="button"
                      className={`image-tile${selected ? ' selected' : ''}`}
                      onClick={() => setGalleryIndex(index)}
                    >
                      <img
                        src={shopeeImageUrl(image)}
                        alt={`product-${index + 1}`}
                        loading="lazy"
                      />
                      <span className="check">
                        {selected ? '✓' : '○'}
                      </span>
                    </button>
                  );
                })}
              </div>
            </div>
          )}

          <p className="field-label" style={{ marginTop: 16 }}>
            อยากบอกอะไรกับ AI เพิ่มเติมไหม? (ไม่บังคับ)
          </p>
          <textarea
            className="text-field"
            placeholder="เช่น อยากได้คลิปแนวรีวิวจริงใจ ไม่ขายตรง"
            value={state.brief}
            onChange={(e) =>
              setState((prev) => ({ ...prev, brief: e.target.value }))
            }
          />

          <p className="field-label" style={{ marginTop: 16 }}>
            รูปแบบวิดีโอ
          </p>
          <div className="chip-row">
            {['9:16', '1:1', '16:9'].map((f) => (
              <button
                key={f}
                type="button"
                className={`chip${state.format === f ? ' selected' : ''}`}
                onClick={() => setState((prev) => ({ ...prev, format: f }))}
              >
                {f}
              </button>
            ))}
          </div>
        </div>

        <div className="card">
          <p className="field-label">กำหนดใบหน้าตัวละคร (Character)</p>
          <label className="radio-row">
            <input
              type="radio"
              name="characterMode"
              checked={state.characterMode === 'ai'}
              onChange={() =>
                setState((prev) => ({ ...prev, characterMode: 'ai' }))
              }
            />
            <span>ให้ AI ออกแบบตัวละครให้</span>
          </label>
          <label className="radio-row">
            <input
              type="radio"
              name="characterMode"
              checked={state.characterMode === 'upload'}
              onChange={() =>
                setState((prev) => ({ ...prev, characterMode: 'upload' }))
              }
            />
            <span>ใช้รูปใบหน้าของฉัน</span>
          </label>
          {state.characterMode === 'upload' && (
            <label className="checkbox-row">
              <input
                type="checkbox"
                checked={state.faceConsent}
                onChange={(e) =>
                  setState((prev) => ({
                    ...prev,
                    faceConsent: e.target.checked,
                  }))
                }
              />
              <span>
                ฉันมีสิทธิ์ใช้รูปภาพนี้ และยินยอมให้นำไปประมวลผลเพื่อสร้างตัวละคร
              </span>
            </label>
          )}
          <label className="radio-row">
            <input
              type="radio"
              name="characterMode"
              checked={state.characterMode === 'saved'}
              onChange={() =>
                setState((prev) => ({ ...prev, characterMode: 'saved' }))
              }
            />
            <span>เลือก Character ที่บันทึกไว้</span>
          </label>
        </div>
        </div>

        {state.error && (
          <div className="danger" style={{ marginTop: 12 }}>
            {state.error}
          </div>
        )}
      </div>

      <div className="bottom-action">
        <div className="bottom-action-inner">
          <button
            type="button"
            className="btn btn-primary"
            data-testid="createPreviewButton"
            disabled={state.isSubmitting}
            onClick={() => void submit()}
          >
            {state.isSubmitting ? <span className="spinner" /> : 'สร้าง Creative Preview'}
          </button>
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
          src={shopeeImageUrl(images[index])}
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
