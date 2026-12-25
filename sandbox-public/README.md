# ZimiProxy Server (`sandbox-public`)

Server Go chạy trên VPS: giữ nhiều tunnel OpenVPN **userspace** (`govpn`) và mở
**một cổng công cộng duy nhất** phục vụ HTTP proxy, SOCKS5 và giao diện/API quản trị
HTTPS. Chạy được trong sandbox Altare (proot) — không cần TUN, root hay Docker.

## Thành phần

- `main.go` — cấu hình, 10 slot (`Slot`), xác thực proxy, phân loại giao thức theo
  byte đầu tiên (`0x05` SOCKS5, `0x16` TLS/HTTPS admin, còn lại HTTP proxy), API
  quản trị, telemetry IP đầu ra/độ trễ, chống trùng endpoint.
- `catalog_live.go` — danh mục endpoint động: đọc trang server FastestVPN, mở rộng
  tên theo mẫu, probe TCP 4443, gộp alias trùng IP, lưu `catalog.live.json`.
- `countries.json` — seed dự phòng nhúng vào binary.
- `index.html` — trang quản trị web nhúng.
- `start-wrapper.sh` — script khởi động trên Altare sandbox.
- `config.example.json` — mẫu cấu hình (chỉ chứa placeholder).
- `catalog_live_test.go` — unit test cho parse/probe/chống trùng/đổi chỗ.

## Build & test

```bash
go test ./...
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o zimiproxy-public-linux-amd64 .
```

## Cấu hình

Chép `config.example.json` thành `config.json` trên VPS (`chmod 600`) rồi điền:

- `listen`: `0.0.0.0:26742`
- `admin_host`: hostname hoặc IP cho chứng chỉ TLS tự ký
- `admin_pass`: mật khẩu quản trị web/API
- `vpn_user` / `vpn_pass`: tài khoản FastestVPN
- `any_user` / `any_pass`: tài khoản dùng chung (round-robin qua slot đang sống)
- `slots[]`: mỗi slot một endpoint riêng (`server`), `user`, `pass`

> Không commit `config.json`, `catalog.live.json`, `activity.json` hay bất kỳ
> credential thật nào.

## Sử dụng proxy

Cùng host:port cho cả HTTP và SOCKS5; luôn cần user/pass:

```bash
curl -x http://proxy1:PASS@<VPS_HOST>:26742 https://api.ipify.org
curl -x socks5://proxy1:PASS@<VPS_HOST>:26742 https://api.ipify.org
```

Tài khoản dùng chung `any_user` chọn round-robin một slot đang sống mỗi kết nối;
muốn IP cố định theo vị trí thì dùng user/pass của từng slot (`proxy1`…`proxy10`).

## API quản trị

Xem bảng đầy đủ trong [`../docs/ARCHITECTURE.md`](../docs/ARCHITECTURE.md) (mục 5).
Các endpoint chính: `/api/ping`, `/api/login`, `/api/logout`, `/api/state`,
`/api/slots`, `/api/probe`, `/api/activity`, `/api/password`,
`/api/catalog/refresh`.
