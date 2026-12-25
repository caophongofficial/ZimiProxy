# Hướng dẫn cài đặt & vận hành ZimiProxy

Tài liệu này hướng dẫn từ A–Z: **cần gì để chạy**, cài server lên VPS, cài ứng dụng
Windows, cấu hình và xử lý sự cố. Nguyên lý hoạt động chi tiết nằm trong
[`ARCHITECTURE.md`](ARCHITECTURE.md).

---

## 1. ZimiProxy là gì?

Tách **một tài khoản FastestVPN** thành nhiều (mặc định 10) proxy **HTTP + SOCKS5**
độc lập chạy 24/7 trên VPS. Mỗi proxy đi qua một tunnel OpenVPN riêng tới một
endpoint FastestVPN riêng, nên có **IP đầu ra và quốc gia riêng**.

- Proxy chạy trên VPS; ứng dụng Windows chỉ là bộ điều khiển từ xa — **đóng app
  không làm proxy ngừng hoạt động**.
- Một cổng công cộng duy nhất (mặc định `26742`) phục vụ cả HTTP proxy, SOCKS5 và
  giao diện/API quản trị HTTPS.
- Server chạy **không cần TUN, không cần root, không cần Docker** (tunnel userspace
  bằng thư viện Go `govpn`) → chạy được cả trong sandbox proot như Altare.

---

## 2. Điều kiện cần để chạy

### 2.1. Phía server (bắt buộc)

| Điều kiện | Ghi chú |
|---|---|
| **Tài khoản FastestVPN còn hạn** | Cần email + mật khẩu. FastestVPN giới hạn khoảng **10 phiên đồng thời** — đúng bằng số slot mặc định. Một số gói/địa chỉ IP có thể bị giới hạn thêm. |
| **Máy chạy Linux (hoặc sandbox proot)** | amd64 hoặc arm64. Không cần TUN, không cần quyền root, không cần network namespace/iptables. Có thể chạy trên VPS thường, WSL, hoặc sandbox proot (vd Altare). |
| **1 cổng TCP công cộng** | Mở cổng (mặc định `26742`) trên firewall/VPS để nhận kết nối HTTP/SOCKS5 và HTTPS quản trị. |
| **Kết nối Internet ra ngoài** | Server cần ra được `*.jumptoserver.com:4443` (OpenVPN TCP 4443 của FastestVPN) và các trang kiểm tra IP (`api.ipify.org`…), trang danh sách server `support.fastestvpn.com`. |
| **Tài nguyên tối thiểu** | ~50–150 MB RAM cho 10 slot userspace, 1 vCPU là đủ; ~100 MB đĩa cho binary + log. |
| **Go ≥ 1.26.6** (chỉ khi tự build) | Không bắt buộc nếu dùng binary đã build sẵn. |

> Không cần cài OpenVPN, không cần Docker, không cần đặc quyền hệ thống.

### 2.2. Phía ứng dụng Windows (bộ điều khiển)

| Điều kiện | Ghi chú |
|---|---|
| Windows 10/11 x64 | Cần **WebView2 Runtime** (Windows 11 có sẵn; Windows 10 cài thêm từ Microsoft nếu thiếu). |
| Kết nối tới server | Cùng mạng hoặc Internet; nhập `https://<host-VPS>:26742` trong app. |
| Mật khẩu quản trị | `admin_pass` trong `config.json` trên server. |
| Chỉ khi tự build | Rust toolchain + Tauri CLI (`cargo install tauri-cli` hoặc `npm i -g @tauri-apps/cli`) + NSIS (Tauri tự tải khi build lần đầu). Giao diện là HTML/CSS/JS thuần, **không cần Node/npm để chạy**. |

---

## 3. Cài server lên VPS

### 3.1. Lấy binary

Có 2 cách:

**Cách A — dùng binary build sẵn** (nếu bạn có file `zimiproxy-public-linux-amd64`
từ bản phát hành/nơi lưu trữ nội bộ).

**Cách B — tự build từ source** (cần Go ≥ 1.26.6):

```bash
cd sandbox-public
go test ./...
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o zimiproxy-public-linux-amd64 .
```

### 3.2. Chuẩn bị trên VPS

Giả sử dùng `/opt/zimiproxy`:

```bash
sudo mkdir -p /opt/zimiproxy
sudo cp zimiproxy-public-linux-amd64 /opt/zimiproxy/zimiproxy-public
sudo chmod +x /opt/zimiproxy/zimiproxy-public
```

Tạo file cấu hình từ mẫu rồi sửa:

```bash
sudo cp sandbox-public/config.example.json /opt/zimiproxy/config.json
sudo chmod 600 /opt/zimiproxy/config.json
sudo nano /opt/zimiproxy/config.json
```

Nội dung cần điền:

```json
{
  "listen": "0.0.0.0:26742",
  "admin_host": "proxy.example.com",
  "admin_pass": "mat-khau-quan-tri-that",
  "vpn_user": "email-fastestvpn-cua-ban",
  "vpn_pass": "mat-khau-fastestvpn",
  "any_user": "proxy",
  "any_pass": "mat-khau-dung-chung-that",
  "slots": [
    { "name": "usmia", "server": "us-mia.jumptoserver.com", "user": "proxy1", "pass": "mat-khau-rieng-proxy1" },
    { "name": "usny1", "server": "us-ny1.jumptoserver.com", "user": "proxy2", "pass": "mat-khau-rieng-proxy2" },
    { "name": "usny2", "server": "us-ny2.jumptoserver.com", "user": "proxy3", "pass": "mat-khau-rieng-proxy3" }
  ]
}
```

Quy tắc:

- `listen`: cổng nghe. Chỉ cần **một cổng**.
- `admin_host`: hostname/IP dùng để tạo chứng chỉ HTTPS tự ký (có thể để `localhost`
  nếu chỉ test nội bộ).
- `admin_pass`: mật khẩu đăng nhập app/web quản trị. **Đổi khỏi giá trị mặc định**
  trước khi mở cổng ra Internet.
- `vpn_user` / `vpn_pass`: tài khoản FastestVPN dùng chung cho mọi tunnel.
- `any_user` / `any_pass`: tài khoản proxy dùng chung (round-robin qua slot đang
  sống). Có thể để trống để tắt.
- `slots[]`: mỗi phần tử là một proxy. **Mỗi slot nên dùng một endpoint khác nhau**
  (`server`) để có IP đầu ra khác nhau. `user`/`pass` là thông tin đăng nhập riêng
  của proxy đó. Có thể bắt đầu với 1–2 slot rồi tăng dần.
- Danh sách endpoint mẫu (theo quốc gia) có trong `sandbox-public/countries.json`;
  khi chạy, server cũng tự cập nhật danh mục động và lưu `catalog.live.json` cạnh
  `config.json`.

### 3.3. Chạy thử

```bash
sudo /opt/zimiproxy/zimiproxy-public -config /opt/zimiproxy/config.json
```

Kiểm tra:

```bash
curl -k https://127.0.0.1:26742/api/ping
# {"ok":true,"service":"zimiproxy","version":"1.1.0"}
```

Nếu thấy log `slot ... connected` là tunnel đã lên. Dừng bằng `Ctrl+C`.

### 3.4. Chạy nền tự khởi động lại

**Cách 1 — systemd (VPS thường, có root):**

```ini
# /etc/systemd/system/zimiproxy.service
[Unit]
Description=ZimiProxy server
After=network-online.target
Wants=network-online.target

[Service]
ExecStart=/opt/zimiproxy/zimiproxy-public -config /opt/zimiproxy/config.json
Restart=always
RestartSec=3
WorkingDirectory=/opt/zimiproxy

[Install]
WantedBy=multi-user.target
```

```bash
sudo systemctl daemon-reload
sudo systemctl enable --now zimiproxy
sudo journalctl -u zimiproxy -f
```

**Cách 2 — sandbox proot (không có systemd, vd Altare):**

Đặt file khởi động (có sẵn mẫu `sandbox-public/start-wrapper.sh`) trong rootfs:

```
/opt/zimiproxy/start-wrapper.sh
```

và trỏ startup command của sandbox tới `/bin/sh ./rootfs/opt/zimiproxy/start-wrapper.sh`.
Wrapper chạy nền `zimiproxy-public` (tự chạy lại nếu thoát) rồi `exec ./.sandbox/start.sh`
để giữ shell console.

### 3.5. Firewall

Chỉ mở đúng cổng đã cấu hình (mặc định TCP `26742`):

```bash
# Ubuntu/Debian có ufw
sudo ufw allow 26742/tcp
```

Nếu nhà cung cấp VPS có security group riêng (AWS/GCP/DigitalOcean…) thì mở thêm ở đó.
**Chỉ mở cổng sau khi đã đặt `admin_pass` và mật khẩu proxy mạnh.**

### 3.6. Cập nhật binary sau này (không làm đứt SSH)

```bash
scp zimiproxy-public-linux-amd64 root@<VPS>:/opt/zimiproxy/zimiproxy-public.new
ssh root@<VPS> "cd /opt/zimiproxy && chmod +x zimiproxy-public.new && mv zimiproxy-public.new zimiproxy-public; pkill -f '[z]imiproxy-public -config' || true"
```

Dùng mẫu `[z]imiproxy-public` để `pkill` không khớp chính lệnh ssh. Với systemd:
`sudo systemctl restart zimiproxy`. Sau vài giây kiểm tra lại `/api/ping`.

---

## 4. Cài ứng dụng Windows (Zimi Proxy Manager)

### 4.1. Dùng bộ cài có sẵn

Tải từ trang [Releases](https://github.com/caophongofficial/ZimiProxy/releases/latest):
`ZimiProxyManager-Setup-1.0.0.exe` (bộ cài) hoặc
`ZimiProxyManager-Portable-1.0.0.exe` (bản chạy ngay không cần cài).

Chạy bộ cài → cài vào `%LOCALAPPDATA%\ZimiProxy Manager`, tạo shortcut Desktop +
Start Menu. Bản portable chỉ cần chạy file `.exe` trực tiếp.

> Binary không nằm trong git (đã ignore) mà được đính kèm trong GitHub Releases.

### 4.2. Tự build từ source

Yêu cầu: Windows, Rust (stable), Tauri CLI, NSIS (Tauri lo khi build lần đầu).

```powershell
cd desktop
$env:CARGO_NET_OFFLINE = "true"   # chỉ khi đã có sẵn crate trong cache cargo
tauri build
```

Kết quả: `desktop/src-tauri/target/release/bundle/nsis/*.exe`. File chạy nhanh để
test: `desktop/src-tauri/target/release/zimiproxy-manager.exe` (dùng `cargo build --release`).

Giao diện nằm trong `desktop/ui/` (HTML/CSS/JS thuần, Tauri nhúng thẳng vào exe — không
cần `npm install`).

### 4.3. Đăng nhập lần đầu

1. Mở **Zimi Proxy** từ Desktop hoặc Start Menu.
2. Ô **Địa chỉ máy chủ**: nhập `https://<host-VPS>:26742` (ví dụ IP hoặc tên miền của
   VPS kèm cổng). Trong source mặc định để placeholder `your-server.example`.
3. Ô **Mật khẩu quản trị**: nhập `admin_pass` trong `config.json` trên VPS.
4. Bật **Ghi nhớ đăng nhập** để lần sau vào thẳng (chỉ lưu mã phiên `zm_admin`, không
   lưu mật khẩu).
5. Chứng chỉ HTTPS của server là tự ký — app đã bật sẵn "Chấp nhận chứng chỉ tự ký"
   (Cài đặt → Tùy chọn nâng cao).

Dữ liệu app lưu tại `%APPDATA%\com.zimi.zimiproxy.manager\` (`settings.json`,
`session.json`). Cài đè bộ cài không mất dữ liệu/phiên; **nhưng nếu server khởi động
lại** thì phiên cũ hết hiệu lực và app sẽ hỏi mật khẩu một lần.

---

## 5. Sử dụng cơ bản

### 5.1. Dùng proxy trên thiết bị/tool khác

Cùng một host:port và user/pass dùng được cho **cả HTTP lẫn SOCKS5**:

```bash
# HTTP (kể cả HTTPS qua CONNECT)
curl -x http://proxy1:PASS@<VPS_HOST>:26742 https://api.ipify.org

# SOCKS5 (DNS qua proxy)
curl -x socks5://proxy1:PASS@<VPS_HOST>:26742 https://api.ipify.org
```

- `proxy1`, `proxy2`… (user/pass từng slot trong `config.json`) → **cố định** theo
  endpoint/vị trí của slot đó → phù hợp cho Facebook/TikTok/antidetect, tool cần IP cố định.
- `any_user`/`any_pass` → mỗi lần kết nối chọn round-robin một slot đang sống → IP đổi
  giữa các quốc gia, tiện để test/duyệt web không cần IP cố định.
- Trong app: nút **Copy tất cả** (trang Proxy) copy 10 dòng proxy theo định dạng chọn
  trong Cài đặt: `URL` (`http://…` hoặc `socks5://…`), `User:Pass@IP`, hoặc
  `IP:Port:User:Pass` — dán thẳng sang thiết bị/tool khác.

### 5.2. Điều khiển từ app Windows

- **Đổi vị trí**: chọn 1 hoặc nhiều proxy (tick ô) → **Đổi vị trí** → chọn quốc gia +
  endpoint. Endpoint đang được proxy khác dùng bị khoá (chống trùng); server cũng từ
  chối mọi yêu cầu tạo trùng endpoint.
- **Kiểm tra / Kiểm tra tất cả**: đo lại IP đầu ra + độ trễ thật qua đúng tunnel.
- **Kết nối lại**: tạo lại tunnel cho slot.
- **Trang Quốc gia**: danh mục endpoint tự đồng bộ (nhanh mỗi 15 phút, quét đầy đủ mỗi
  6 giờ); bấm **Làm mới** để cập nhật ngay; lọc Tất cả/Đang dùng/Chưa dùng; bấm thẻ
  quốc gia để đổi vị trí cho proxy đang chọn.
- **Tài khoản dùng chung**: xem/copy user, pass, URL HTTP/SOCKS5 của `any_user`.
- **Nhật ký**: lịch sử đăng nhập/đổi vị trí/kết nối lại.
- **Cài đặt**: chủ đề, màu nhấn, mật độ, hiệu ứng kính, chu kỳ làm mới, định dạng
  copy (áp dụng cho nút Copy, tự copy và Copy tất cả), hiện mật khẩu, tự copy sau khi
  đổi vị trí, đổi mật khẩu quản trị, khôi phục mặc định, ghi nhớ đăng nhập, đăng xuất.

### 5.3. API quản trị (cho tool/script)

Xem bảng đầy đủ trong [`ARCHITECTURE.md`](ARCHITECTURE.md) mục 5. Tóm tắt:
`/api/ping`, `/api/login`, `/api/logout`, `/api/state`, `/api/slots`, `/api/probe`,
`/api/activity`, `/api/password`, `/api/catalog/refresh` (HTTPS, cookie `zm_admin`).

---

## 6. Xử lý sự cố thường gặp

| Hiện tượng | Nguyên nhân / cách xử lý |
|---|---|
| `AUTH_FAILED` từ FastestVPN | FastestVPN cho ~10 phiên đồng thời. Chạy thử lặp nhanh có thể để lại phiên treo → chờ vài phút rồi thử lại, hoặc giảm số slot. Một số endpoint từ chối tài khoản vĩnh viễn → chọn endpoint khác/quốc gia khác. |
| Slot đỏ / không có IP đầu ra | Xem log server (`journalctl -u zimiproxy` hoặc file log). Thường do endpoint chết hoặc mạng VPS không ra được cổng 4443. Bấm **Kiểm tra** lại hoặc đổi vị trí. |
| App báo lỗi chứng chỉ | Bật **Cài đặt → Tùy chọn nâng cao → Tin cậy chứng chỉ tự ký**; kiểm tra đúng `https://` và cổng `26742`. |
| App báo sai mật khẩu / mất phiên | Server vừa khởi động lại (session lưu trong RAM) → đăng nhập lại bằng `admin_pass`. |
| Không vào được cổng từ ngoài | Mở firewall OS **và** security group của nhà cung cấp VPS cho TCP `26742`; kiểm tra `listen` là `0.0.0.0:26742`. |
| Proxy checker báo lỗi định dạng | Nhiều checker chỉ nhận `IP:Port` hoặc `User:Pass@IP` (không có `http://`). Trong app chọn **Cài đặt → Định dạng khi copy → User:Pass@IP** rồi copy lại. |
| Địa chỉ proxy trông giống nhau | Bình thường: mọi proxy đi qua chung `VPS_HOST:26742`; user/pass quyết định tunnel/IP đầu ra. IP đầu ra xem trong app (cột "IP đầu ra"). |
| Trang Quốc gia thiếu endpoint | Bấm **Làm mới** để server quét lại từ nhà cung cấp + dò DNS + probe 4443; hoặc chờ chu kỳ tự đồng bộ. |

---

## 7. Bảo mật khi tự vận hành

- **Không commit** `config.json`, `catalog.live.json`, `activity.json`,
  `session.json`, `settings.json`, `auth.txt`, `*.ovpn`, `*.pem`, `*.key`, `.env*`.
  Chỉ commit `config.example.json` với placeholder.
- Đặt `admin_pass` mạnh; không dùng mật khẩu mặc định.
- Không bao giờ mở proxy không mật khẩu; đổi `any_pass` và mật khẩu từng slot khỏi giá
  trị mẫu.
- Chỉ mở đúng cổng cần thiết; cân nhắc giới hạn IP nguồn nếu chỉ dùng từ vài thiết bị.
- File `config.json` chứa mật khẩu FastestVPN dạng văn bản — đặt `chmod 600` và hạn
  chế người truy cập VPS.

---

## 8. Cấu trúc repo

```
sandbox-public/        Server Go chạy trên VPS (binary linux/amd64 sau khi build)
desktop/               Ứng dụng Windows Tauri 2 + Rust (nguồn + giao diện ui/)
design/brand/          Bộ logo/icon chính thức (SVG, PNG 16–1024px, ICO)
docs/ARCHITECTURE.md   Nguyên lý tách proxy, kiến trúc, API, bài học thực tế
docs/INSTALL.md        Tài liệu này
```
