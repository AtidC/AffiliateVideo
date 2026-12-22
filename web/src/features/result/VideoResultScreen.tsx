import { useNavigate } from 'react-router-dom';

export function VideoResultScreen() {
  const navigate = useNavigate();
  return (
    <>
      <div className="app-bar">
        <h1>ผลลัพธ์</h1>
      </div>
      <div className="app-content">
        <h2 style={{ fontSize: 22, fontWeight: 700, margin: '0 0 12px' }}>
          วิดีโอของคุณพร้อมแล้ว
        </h2>
        <div className="result-grid">
          <div className="video-placeholder">▶</div>
          <div className="card">
            <strong>Receipt</strong>
            <div className="muted" style={{ marginTop: 8 }}>
              ประมาณการ ฿110.00 · ใช้จริง ฿104.00 · คืน ฿6.00
            </div>
          </div>
        </div>
      </div>
      <div className="bottom-action">
        <div className="bottom-action-inner">
          <button
            type="button"
            className="btn btn-outline"
            onClick={() => navigate('/projects')}
          >
            กลับไปโปรเจกต์
          </button>
          <button
            type="button"
            className="btn btn-primary"
            onClick={() => navigate('/create')}
          >
            สร้างวิดีโอใหม่
          </button>
        </div>
      </div>
    </>
  );
}
