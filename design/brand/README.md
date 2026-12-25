# ZimiProxy — bộ logo & biểu tượng chính thức (Z Orbit)

Nguồn vector: `zimiproxy-logo.svg` (chỉnh sửa trực tiếp được bằng Figma/Illustrator/Inkscape).

## Bảng màu
- Nền: gradient `#272942` → `#373968` (góc trên-trái → dưới-phải)
- Nét chính / chữ Z: `#eef0f6`
- Điểm nhấn (cung tròn): gradient `#aeabff` → `#8885ff` (tím periwinkle, đồng bộ Prism)

## Optical sizing cho taskbar
Các cỡ nhỏ (16–64px) dùng biến thể phóng to mark thêm 18% (`zimiproxy-logo-small.svg`) để icon tròn/Z trông cân và rõ hơn trên taskbar; từ 96px trở lên dùng bản gốc `zimiproxy-logo.svg`.

## Các cỡ PNG (nền trong suốt)
| File | Kích thước | Dùng cho |
|---|---|---|
| zimiproxy-16.png | 16×16 | favicon, icon siêu nhỏ |
| zimiproxy-24.png | 24×24 | taskbar / system tray |
| zimiproxy-32.png | 32×32 | taskbar, desktop shortcut nhỏ |
| zimiproxy-48.png | 48×48 | explorer, dialog |
| zimiproxy-64.png | 64×64 | launcher, cửa sổ nhỏ |
| zimiproxy-96.png | 96×96 | tile, README |
| zimiproxy-128.png | 128×128 | app icon lớn, Start Menu |
| zimiproxy-256.png | 256×256 | Windows high-DPI, bộ cài |
| zimiproxy-512.png | 512×512 | marketing, trang giới thiệu |
| zimiproxy-1024.png | 1024×1024 | bản gốc chất lượng cao |

## Windows ICO
`zimiproxy.ico` chứa đủ 16 / 24 / 32 / 48 / 64 / 128 / 256px (dùng cho exe, NSIS installer, shortcut).

## Đã áp dụng trong app
Các file trong `desktop/src-tauri/icons/` được xuất từ cùng bộ này:
- `32x32.png`, `128x128.png`, `128x128@2x.png` (256), `icon.png` (512), `icon.ico`.
