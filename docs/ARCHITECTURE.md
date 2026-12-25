# Kiến trúc & cơ chế ZimiProxy

Tài liệu này ghi lại **cách ZimiProxy biến một tài khoản FastestVPN thành 10 proxy
HTTP/SOCKS5 độc lập chạy 24/7 trên VPS**, cùng kiến trúc server, ứng dụng Windows
và các bài học thực tế khi triển khai.

> Không đưa mật khẩu thật, `config.json`, khóa hay địa chỉ VPS cá nhân vào repo.
> Mọi giá trị dưới đây chỉ là ví dụ/placeholder.

---

## 1. Tổng quan

Dự án gồm 2 phần độc lập:

| Thành phần | Thư mục | Vai trò |
|---|---|---|
| **ZimiProxy Server** (Go) | `sandbox-public/` | Chạy trên VPS. Mở 1 cổng công cộng duy nhất, giữ 10 tunnel VPN, phục vụ 10 proxy HTTP/SOCKS5 + API quản trị HTTPS. |
| **ZimiProxy Manager** (Tauri 2 + Rust) | `desktop/` | Ứng dụng Windows để điều khiển server từ xa: xem trạng thái, đổi quốc gia, kiểm tra, copy proxy, cài đặt. **Không chạy proxy trên máy người dùng.** |

Điểm quan trọng: **proxy chạy hoàn toàn trên VPS**. Đóng ứng dụng Windows không làm
proxy ngừng hoạt động; các slot vẫn giữ nguyên endpoint/vị trí cho tới khi đổi từ
app hoặc sửa cấu hình trên server.

### Luồng tổng quát

```
Ứng dụng / trình duyệt / tool của khách
        │  HTTP CONNECT hoặc SOCKS5
        ▼
VPS: <host>:26742  (một cổng duy nhất)
        │  đọc byte đầu tiên để phân loại giao thức
        ├─ 0x05 ──► SOCKS5 (bắt buộc user/pass)
        ├─ 0x16 ──► TLS ──► Web/API quản trị HTTPS (chứng chỉ tự ký)
        └─ khác ──► HTTP proxy (bắt buộc Proxy-Authorization)
                          │
                          │ xác thực user → chọn Slot tương ứng
                          ▼
               Slot N: tunnel OpenVPN userspace (govpn)
                          │  tới endpoint FastestVPN riêng (vd de-02.jumptoserver.com:4443)
                          ▼
                 Internet (IP đầu ra của quốc gia endpoint đó)
```

---

## 2. Cơ chế tách 1 tài khoản FastestVPN thành 10 proxy

### 2.1. Vì sao dùng `govpn` userspace thay vì OpenVPN hệ thống?

Bản đầu tiên dùng OpenVPN + network namespace + iptables (cần `/dev/net/tun`,
`CAP_NET_ADMIN`, root) nên **không thể chạy trong sandbox Altare (proot)** vì sandbox
không có TUN và không có quyền tạo namespace/iptables.

Bản thành công (`sandbox-public/`) thay OpenVPN bằng thư viện Go thuần
[`github.com/bclswl0827/govpn`](https://github.com/bclswl0827/govpn):

- Tunnel OpenVPN chạy **hoàn toàn trong userspace** — không cần TUN, không cần root,
  không cần network namespace hay iptables.
- Mỗi slot giữ một `govpn.Session` riêng; mọi kết nối TCP đi ra đều gọi
  `Session.DialContext(ctx, "tcp", target)` để đi qua đúng tunnel đó.

### 2.2. Một "slot" là gì?

Mỗi slot = **1 tunnel VPN độc lập tới 1 endpoint FastestVPN** + bộ đăng nhập proxy
riêng. Cấu hình trong `config.json` (không commit):

```json
{
  "name": "proxy4",
  "server": "br-01.jumptoserver.com",
  "user": "proxy4",
  "pass": "<mật khẩu riêng của proxy4>"
}
```

Server dùng chung `vpn_user` / `vpn_pass` của tài khoản FastestVPN cho tất cả các
slot. FastestVPN cho phép khoảng **10 phiên đồng thời** — đúng bằng số slot mặc định.

Vòng đời một slot (`Slot.run()` trong `sandbox-public/main.go`):

1. Kết nối tới `server:4443` bằng TCP, dùng `govpn` với:
   - CA certificate + `tls-auth` static key của FastestVPN (hằng số nhà cung cấp,
     nhúng trong `main.go`, không phải secret người dùng),
   - `AES-256-CBC`, `SHA256`, `LZO`, `key-direction 1`,
   - `Username`/`Password` là tài khoản FastestVPN dùng chung.
2. Khi kết nối thành công: `markConnected()` đặt `last_change = now`, xóa telemetry cũ,
   rồi gọi callback `onConnect` để đo IP đầu ra + độ trễ.
3. Khi tunnel rớt: xóa session, chờ backoff (3s → 60s, tăng gấp đôi) rồi tự kết nối
   lại. Nếu người dùng đổi endpoint, `setServer()` đóng session hiện tại và đánh thức
   vòng lặp ngay (không chờ backoff).
4. **Mỗi slot phải dùng một endpoint khác nhau** thì IP đầu ra mới khác nhau. Server
   kiểm tra trùng endpoint ở API `/api/slots` (xem mục 5).

### 2.3. Vì sao 10 proxy có IP đầu ra khác nhau?

IP đầu ra là IP công cộng của **endpoint FastestVPN** (ví dụ `mx.jumptoserver.com`,
`at.jumptoserver.com`, `us-ash.jumptoserver.com`…), không phải IP VPS. VPS chỉ là
cổng vào chung `<host>:26742`; user/pass quyết định gói tin vào tunnel nào.

- VPS chỉ cần mở **một cổng** `26742` (không cần mở nhiều cổng).
- Cả HTTP và SOCKS5 dùng chung host:port, chỉ khác user/pass (hoặc dùng chung tài
  khoản `any_user` để chọn ngẫu nhiên/round-robin một slot đang sống).
- Không có proxy ẩn danh không mật khẩu: thiếu/sai xác thực thì HTTP trả `407`,
  SOCKS5 từ chối.

### 2.4. Xác thực và ánh xạ user → slot

- Mỗi slot có user/pass riêng (`proxy1`…`proxy10`). Username được chuẩn hóa bỏ
  khoảng trắng; alias cũ (`Proxy 1` — có dấu cách — và tên hiển thị slot) vẫn được
  giữ trong bảng `users` để URL cũ tiếp tục hoạt động.
- Tài khoản dùng chung (`any_user`/`any_pass`, mặc định user `proxy`): mỗi kết nối
  gọi `pickAny()` — **round-robin** qua các slot đang kết nối. Vì vậy cùng một URL
  dùng chung có thể ra quốc gia khác nhau ở mỗi lần kết nối; không phù hợp khi cần
  IP cố định (dùng `proxy1`…`proxy10` cho mục đích đó).
- Bảng user nằm trong bộ nhớ server, dựng từ `config.json` lúc khởi động.
- `any_user`/`any_pass` và user/pass từng slot **có thể đổi trong `config.json`**;
  file mẫu ở `sandbox-public/config.example.json`.

### 2.5. Một cổng `26742` phục vụ HTTP + SOCKS5 + quản trị HTTPS

`Serve` đọc trước byte đầu tiên của kết nối (`bufio.Reader.Peek`):

| Byte đầu | Giao thức | Xử lý |
|---|---|---|
| `0x05` | SOCKS5 | Bắt tay SOCKS5, xác thực username/password, mở kết nối qua `dialSlot` |
| `0x16` | TLS | TLS tự ký trong bộ nhớ → HTTPS: web admin + REST API |
| khác | HTTP proxy | Đọc `Proxy-Authorization: Basic`, hỗ trợ HTTP thường và `CONNECT` (HTTPS) |

HTTP proxy và SOCKS5 đều đọc đích đến rồi gọi `dialSlot(slot, target)` →
`slot.Dial()` → `session.DialContext()`. DNS/đích danh được xử lý trong luồng
tunnel của slot.

Chứng chỉ HTTPS được tạo mới mỗi lần server chạy (ECDSA P-256, tự ký, hạn 10 năm),
`CN`/`SAN` lấy từ `admin_host` trong config (thêm `localhost` và `127.0.0.1`; nếu
`admin_host` là IP thì thêm IP đó). App Windows chấp nhận chứng chỉ tự ký này.

---

## 3. Danh mục endpoint động (`catalog_live.go`)

FastestVPN thay đổi danh sách server theo thời gian, nên `countries.json` nhúng
trong binary chỉ là **seed dự phòng**.

- **Đồng bộ nhanh mỗi 15 phút**: đọc trang server công khai của FastestVPN
  (`support.fastestvpn.com/vpn-servers`) + kiểm tra DNS các host đã biết.
- **Quét đầy đủ mỗi 6 giờ** (và khi người dùng bấm **Làm mới**): mở rộng tên theo
  mẫu (`xx.jumptoserver.com`, `xx-01…`, …), DNS resolve, **TCP probe cổng 4443**
  (cổng OpenVPN), gộp alias trùng IP, loại endpoint chết.
- **Chỉ một lượt chạy tại một thời điểm** (single-flight); lỗi mạng tạm thời không
  xóa danh sách đang dùng; một lần probe TCP thất bại chưa loại host ngay.
- Kết quả lưu ở `catalog.live.json` cạnh `config.json`; khởi động sẽ đọc lại.
- Mỗi host có trạng thái probe (`alive`, `checked_at`, `fail_count`, `country`, `city`).
- API: `POST /api/catalog/refresh` (`{"full":true}` khi bấm Làm mới);
  `/api/state` trả `catalog` (updated_at, updating, countries, endpoints, added,
  removed, last_error…).

**Chống trùng endpoint**: `POST /api/slots` nhận nhiều thay đổi cùng lúc, kiểm tra
xung đột trên toàn bộ tập kết quả cuối, cho phép **đổi chỗ** hai proxy và cho phép
reconnect vào chính endpoint hiện tại; từ chối nếu hai proxy cuối cùng trùng endpoint.

---

## 4. Telemetry (IP đầu ra, độ trễ, `last_change`)

- `telemetryLoop()` chạy mỗi 5 giây; slot nào chưa được đo trong 20 giây thì
  `probeSlot()` chạy qua đúng tunnel của slot đó tới một trong các đích
  `api.ipify.org`, `ipv4.icanhazip.com`, `ifconfig.me`.
- Kết quả lưu `exit_ip`, `latency_ms`, `checked_at`; probe có `gen` để bỏ kết quả
  cũ nếu tunnel vừa bị đổi/reconnect.
- `last_change` **chỉ được đặt khi kết nối thành công** (`markConnected`), không
  reset khi bắt đầu reconnect — nhờ vậy cột "Cập nhật" trong app giữ mốc cũ cho tới
  khi tunnel thật sự lên lại.
- Server cũng đo ngay khi tunnel vừa kết nối và khi người dùng bấm "Kiểm tra".

---

## 5. API quản trị (HTTPS, cookie `zm_admin`)

| Method + path | Chức năng |
|---|---|
| `GET /api/ping` | Kiểm tra sống, không cần đăng nhập |
| `POST /api/login` / `POST /api/logout` | Đăng nhập bằng `admin_pass`, tạo/xóa cookie phiên |
| `GET /api/state` | Trạng thái toàn bộ slot (connected, server, country, exit_ip, latency_ms, last_change…) + catalog |
| `POST /api/slots` | Đổi vị trí 1 hoặc nhiều slot trong một lô, chống trùng endpoint, cho phép đổi chỗ |
| `POST /api/probe` | Đo IP đầu ra + độ trễ cho danh sách slot được chọn |
| `GET /api/activity` | Nhật ký hoạt động gần đây (lưu `activity.json` cạnh config) |
| `POST /api/password` | Đổi mật khẩu quản trị (`admin_pass`), ghi lại `config.json` |
| `POST /api/catalog/refresh` | Kích hoạt làm mới catalog (`full` nếu muốn quét đầy đủ) |

Ngoài ra `GET /` phục vụ trang quản trị web nhúng (`index.html`). File ghi đè cấu
hình (`config.json`, `catalog.live.json`, `activity.json`) phải có quyền chỉ chủ sở
hữu đọc/ghi và **không được commit**.

---

## 6. Triển khai lên VPS Altare (thành công)

### Cấu trúc file trên VPS

```
/opt/zimiproxy/zimiproxy-public     # binary linux/amd64 (build từ sandbox-public)
/opt/zimiproxy/config.json          # chmod 600 — chứa credential thật (KHÔNG commit)
/opt/zimiproxy/catalog.live.json    # catalog động (KHÔNG commit)
/opt/zimiproxy/activity.json        # nhật ký (KHÔNG commit)
/opt/zimiproxy/start-wrapper.sh     # chạy nền server rồi exec ./.sandbox/start.sh
/root/zimiproxy-public.log          # log
```

- Startup command trong Altare Console: `/bin/sh ./rootfs/opt/zimiproxy/start-wrapper.sh`.
- `start-wrapper.sh` chạy nền `zimiproxy-public` (tự chạy lại nếu thoát) rồi
  `exec ./.sandbox/start.sh` để giữ shell console bình thường.
- Cổng công cộng duy nhất cần mở: TCP `26742` (HTTP/SOCKS5/HTTPS cùng cổng).

### Build server (từ Windows hoặc Linux)

```powershell
cd sandbox-public
$env:GOOS="linux"; $env:GOARCH="amd64"; $env:CGO_ENABLED="0"
go build -trimpath -ldflags "-s -w" -o zimiproxy-public-linux-amd64 .
```

Chạy test:

```bash
cd sandbox-public
go test ./...
```

### Cập nhật binary lên VPS (không làm đứt SSH)

```bash
# copy binary mới lên file tạm
scp zimiproxy-public-linux-amd64 root@<VPS>:<port>/opt/zimiproxy/zimiproxy-public.new
ssh -p <port> root@<VPS> "cd /opt/zimiproxy && chmod +x zimiproxy-public.new && mv zimiproxy-public.new zimiproxy-public; pkill -f '[z]imiproxy-public -config' || true"
```

Dùng mẫu `[z]imiproxy-public` để `pkill` không khớp chính lệnh ssh đang chạy. Wrapper sẽ
tự khởi động lại binary mới sau vài giây; kiểm tra `GET /api/ping`.

### Cấu hình mẫu

Sao chép `config.example.json` → `config.json` rồi điền:

- `listen`: `0.0.0.0:26742`
- `admin_host`: hostname/IP dùng cho chứng chỉ tự ký (hoặc `localhost`)
- `admin_pass`: mật khẩu đăng nhập web/API quản trị
- `vpn_user` / `vpn_pass`: tài khoản FastestVPN
- `any_user` / `any_pass`: tài khoản dùng chung (có thể để trống để tắt)
- `slots[]`: mỗi slot gồm `name`, `server`, `user`, `pass` — dùng các endpoint khác
  nhau để có IP đầu ra khác nhau.

**Không bao giờ commit `config.json` thật.** Chỉ commit `config.example.json`.

---

## 7. Ứng dụng Windows mới (Tauri 2 + Rust)

- Thư mục `desktop/`:
  - `desktop/src-tauri/src/main.rs` — toàn bộ mạng & cửa sổ:
    - `reqwest` 0.12 + `rustls` (không cần OpenSSL), retry 3 lần khi cổng công cộng
      lỡ đóng TLS handshake;
    - lưu cookie phiên `zm_admin` trong bộ nhớ, tùy chọn ghi `session.json` khi bật
      "Ghi nhớ đăng nhập" (không lưu mật khẩu);
    - lưu cài đặt vào `%APPDATA%\com.zimi.zimiproxy.manager\settings.json`;
    - lệnh cửa sổ không viền (thu nhỏ/phóng to/đóng/kéo), clipboard Windows gốc.
  - `desktop/ui/` — HTML/CSS/JS thuần, không cần Node khi build:
    - `index.html`, `styles.css`: giao diện (Obsidian/Porcelain, thu gọn sidebar,
      modal đổi vị trí, Cài đặt 2 cột cân đối);
    - `app.js`: state, polling, render bảng proxy, inspector, modal, cài đặt;
    - `format.js`: các hàm định dạng thuần (URL proxy, thời gian tương đối, ghép
      quốc gia, cờ…);
    - `bridge.js`: gọi Rust command qua `window.__TAURI__.core.invoke`;
    - `catalog.js`: tên quốc gia tiếng Việt + mã cờ;
    - `assets/flags`, `assets/fonts`: cờ SVG và font Inter/JetBrains Mono.
- Tính năng chính: xem 10 proxy + IP đầu ra/độ trễ thật, đổi vị trí 1/nhiều proxy
  (chống trùng endpoint), kiểm tra, kết nối lại, copy HTTP/SOCKS5/tất cả theo định
  dạng chọn trong Cài đặt, tài khoản dùng chung, trang Quốc gia tự đồng bộ, Nhật ký,
  Cài đặt gồm giao diện/mật độ/hiệu ứng kính/định dạng copy/khôi phục mặc định/đổi
  mật khẩu quản trị/ghi nhớ đăng nhập/đăng xuất.
- Build (offline):

```powershell
cd desktop
$env:CARGO_NET_OFFLINE = "true"
tauri build
```

- Ứng dụng chỉ là **bộ điều khiển từ xa**; proxy vẫn chạy trên VPS khi đóng app.

---

## 8. Bài học thực tế (FastestVPN / Altare) cần nhớ

- **Altare sandbox (proot) không có TUN/CAP_NET_ADMIN** → OpenVPN + netns/iptables
  không dùng được; giải pháp thành công là `govpn` userspace.
- **FastestVPN giới hạn ~10 phiên đồng thời**; chạy thử lặp nhanh có thể để lại phiên
  treo gây `AUTH_FAILED`. Cần backoff khi reconnect và chờ vài phút nếu thử liên tục.
- **`AUTH_FAILED` theo từng endpoint là có thật** (không phải lúc nào cũng do hết
  phiên): nếu các slot khác vẫn kết nối tốt thì endpoint đó có thể đang từ chối tài
  khoản; chọn endpoint khác hoặc chờ.
- **TCP 4443 là transport ổn định** cho OpenVPN của FastestVPN; UDP đôi khi bị drop.
- **CA + `tls-auth` là hằng số của nhà cung cấp**, bắt buộc để OpenVPN/govpn bắt tay;
  không phải credential người dùng nhưng nằm trong source để client kết nối được.
- **Danh sách endpoint thay đổi liên tục** → phải có catalog động, probe cổng 4443,
  gộp alias trùng IP và lưu lại; không dựa hoàn toàn vào danh sách tĩnh.
- **Không chia sẻ IP đầu ra giữa các proxy**: kiểm tra trùng endpoint cả ở UI lẫn
  server; cho phép đổi chỗ trong cùng một lô.
- **Chứng chỉ HTTPS tự ký** tạo trong bộ nhớ mỗi lần chạy; app Windows chấp nhận
  chứng chỉ tự ký (`danger_accept_invalid_certs`) khi bật tùy chọn tương ứng.
- **Một cổng, ba giao thức**: phân loại bằng byte đầu tiên; luôn bắt buộc xác thực
  cho HTTP/SOCKS5.
- **Một số website/checker nhìn nhầm hoặc bị IPv6**: app đo IP đầu ra IPv4 qua
  chính tunnel; proxy trả cả IPv4/IPv6 tùy endpoint (một số endpoint FastestVPN có
  IPv6). Khi cần IPv4 cố định, kiểm tra bằng dịch vụ trả IPv4.

---

## 9. Bảo mật & những thứ tuyệt đối không commit

- Không commit `config.json`, `catalog.live.json`, `activity.json`,
  `session.json`, `settings.json`, `auth.txt`, file `.ovpn`, khóa `.pem`/`.key`,
  `.env*`, log, file build (`bin/`, `dist/`, `target/`, `*.exe`, `*.rar`).
- Không ghi mật khẩu VPS, mật khẩu admin, tài khoản FastestVPN vào README/docs/code.
- Đổi `admin_pass` và mật khẩu `any_user` khỏi giá trị mặc định trước khi mở cổng
  công cộng; không mở proxy không mật khẩu.
- Chỉ mở đúng cổng TCP `26742` (hoặc cổng bạn cấu hình); cân nhắc giới hạn IP nguồn
  nếu chỉ dùng từ vài thiết bị.
- Repo có sẵn `.gitignore` chặn các file trên; kiểm tra `git status` trước khi push.
