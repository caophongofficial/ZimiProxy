# ZimiProxy Manager (`desktop`)

Ứng dụng Windows (Tauri 2 + Rust, giao diện HTML/CSS/JS thuần) để điều khiển
ZimiProxy Server trên VPS từ xa. **Đây chỉ là bộ điều khiển** — proxy chạy 24/7 trên
VPS, đóng app không làm proxy ngừng hoạt động.

## Chạy & build

```powershell
cd desktop
$env:CARGO_NET_OFFLINE = "true"
tauri build
```

Kết quả nằm ở `src-tauri/target/release/bundle/nsis/`. Cài đặt NSIS tạo shortcut
Desktop + Start Menu; dữ liệu người dùng lưu ở
`%APPDATA%\com.zimi.zimiproxy.manager\` (`settings.json`, tùy chọn `session.json`).

## Kiến trúc

- `src-tauri/src/main.rs` — mạng & cửa sổ:
  - `reqwest` 0.12 + `rustls` (không phụ thuộc OpenSSL), tự thử lại khi cổng công
    cộng đóng TLS handshake;
  - cookie phiên `zm_admin` giữ trong bộ nhớ (chỉ lưu khi bật "Ghi nhớ đăng nhập",
    không lưu mật khẩu);
  - cài đặt lưu `settings.json`; clipboard Windows gốc; cửa sổ không viền tự vẽ.
- `ui/` — giao diện:
  - `index.html`, `styles.css` — bố cục, theme Obsidian/Porcelain, responsive;
  - `app.js` — state, polling, bảng proxy, inspector, modal đổi vị trí, cài đặt;
  - `format.js` — hàm định dạng thuần (URL proxy, thời gian tương đối, ghép quốc gia);
  - `bridge.js` — cầu gọi Rust qua `window.__TAURI__.core.invoke`;
  - `catalog.js` — tên quốc gia tiếng Việt + mã cờ;
  - `assets/flags`, `assets/fonts` — cờ SVG và font Inter/JetBrains Mono.

## Chức năng chính

- Danh sách 10 proxy: trạng thái, quốc gia, thành phố, endpoint, IP đầu ra thật, độ
  trễ, cột **Cập nhật** tự đếm mỗi giây; 5 thao tác nhanh ở cuối dòng (Copy HTTP,
  Copy SOCKS5, Kiểm tra, Kết nối lại, Đổi vị trí).
- **Copy tất cả**: 1 dòng/proxy theo định dạng chọn trong Cài đặt (`URL`,
  `User:Pass@IP`, `IP:Port:User:Pass`).
- Bảng chi tiết bên phải (mặc định ẩn, bấm dòng để mở/đóng/chuyển).
- **Đổi vị trí** 1 hoặc nhiều proxy, chống trùng endpoint (server và UI đều kiểm tra).
- **Quốc gia**: thư viện quốc gia + endpoint tự đồng bộ từ server; lọc Tất cả/Đang
  dùng/Chưa dùng; nút Làm mới; chú thích `?`.
- **Tài khoản dùng chung**: xem/copy user/pass + URL HTTP/SOCKS5.
- **Nhật ký**, **Cài đặt** (2 cột cân đối: Kết nối máy chủ, Proxy & bộ nhớ tạm,
  Giao diện, Tài khoản & phiên; có Khôi phục mặc định; tùy chọn nâng cao gọn).
- Đăng nhập: nhớ máy chủ, thông báo lỗi tiếng Việt, tự khôi phục phiên.

## Ghi chú

- Ô địa chỉ máy chủ mặc định dùng placeholder `your-server.example`; nhập địa chỉ
  server thật (ví dụ `https://<VPS_HOST>:26742`) trong lần đăng nhập đầu tiên.
- Chứng chỉ HTTPS của server là tự ký; app chấp nhận khi bật tùy chọn tương ứng
  (mặc định bật).
- Kiến trúc server, API và cơ chế tách proxy: xem
  [`../docs/ARCHITECTURE.md`](../docs/ARCHITECTURE.md).
