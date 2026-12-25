# ZimiProxy

Tách **một tài khoản FastestVPN thành 10 proxy HTTP/SOCKS5 độc lập** chạy 24/7 trên
VPS, kèm ứng dụng Windows (Tauri 2 + Rust) để điều khiển từ xa.

- Proxy sống hoàn toàn trên VPS (không cần bật app Windows); đóng app không làm proxy
  ngừng hoạt động.
- Mỗi proxy = 1 tunnel OpenVPN userspace (`govpn`) tới một endpoint FastestVPN riêng,
  cho IP đầu ra/quốc gia riêng; một cổng công cộng duy nhất phục vụ cả HTTP, SOCKS5
  và giao diện quản trị HTTPS.
- Chạy được trong sandbox Altare (proot) — **không cần TUN, không cần root, không cần
  Docker**.

## Tải bản cài đặt (Windows)

- Bộ cài NSIS: [ZimiProxyManager-Setup-1.0.0.exe](https://github.com/caophongofficial/ZimiProxy/releases/download/v1.0.0/ZimiProxyManager-Setup-1.0.0.exe)
- Bản portable (không cần cài): [ZimiProxyManager-Portable-1.0.0.exe](https://github.com/caophongofficial/ZimiProxy/releases/download/v1.0.0/ZimiProxyManager-Portable-1.0.0.exe)
- Trang phát hành đầy đủ: [Releases](https://github.com/caophongofficial/ZimiProxy/releases)

Xem hướng dẫn cài đặt chi tiết tại [`docs/INSTALL.md`](docs/INSTALL.md).

## Cấu trúc repo

```
sandbox-public/        Server Go chạy trên VPS (10 slot + proxy + API quản trị + catalog động)
desktop/               Ứng dụng Windows Tauri 2 (Rust) + giao diện HTML/CSS/JS thuần
design/brand/          Bộ logo/icon chính thức (SVG, PNG 16–1024px, ICO) + bảng màu
docs/ARCHITECTURE.md   Cơ chế tách proxy, kiến trúc, API, triển khai VPS, bài học thực tế
```

## Bắt đầu nhanh

### Server (VPS)

```bash
cd sandbox-public
go test ./...
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o zimiproxy-public-linux-amd64 .
```

Sao chép `config.example.json` → `config.json` (trên VPS, `chmod 600`), điền tài
khoản FastestVPN, mật khẩu quản trị và danh sách slot — xem chi tiết triển khai
trong [`docs/ARCHITECTURE.md`](docs/ARCHITECTURE.md).

### Ứng dụng Windows

```powershell
cd desktop
$env:CARGO_NET_OFFLINE = "true"
tauri build
```

Kết quả: `desktop/src-tauri/target/release/bundle/nsis/`.

## Tài liệu chi tiết

- [`docs/INSTALL.md`](docs/INSTALL.md) — **hướng dẫn cài đặt & vận hành**: cần những
  gì để chạy, cài server lên VPS, cài app Windows, sử dụng và xử lý sự cố.
- [`docs/ARCHITECTURE.md`](docs/ARCHITECTURE.md) — **cơ chế tách 1 tài khoản thành
  10 proxy**, protocol multiplexing trên 1 cổng, xác thực user → slot, catalog động,
  telemetry, API, triển khai lên VPS Altare và các bài học FastestVPN.
- [`sandbox-public/README.md`](sandbox-public/README.md) — tổng quan server.
- [`desktop/README.md`](desktop/README.md) — tổng quan app Windows.
- [`design/brand/README.md`](design/brand/README.md) — bộ logo/icon và bảng màu.

## Bảo mật

Không commit `config.json`, `catalog.live.json`, `activity.json`, `session.json`,
`settings.json`, khóa/chứng chỉ, file `.ovpn`, `.env` hay mật khẩu thật. Chỉ commit
`config.example.json` với giá trị mẫu. Xem mục 9 trong `docs/ARCHITECTURE.md`.
