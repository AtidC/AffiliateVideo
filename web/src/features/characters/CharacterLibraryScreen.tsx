export function CharacterLibraryScreen() {
  return (
    <>
      <div className="app-bar">
        <h1>ตัวละครของฉัน</h1>
      </div>
      <div className="app-content">
        <div className="empty-state">
          {'ยังไม่มี Character ที่บันทึกไว้\nอัปโหลดรูปใบหน้าเพื่อสร้างตัวละคร'}
        </div>
      </div>
    </>
  );
}
