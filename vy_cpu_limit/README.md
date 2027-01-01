# vycpulimit — CPU frequency settings (CLI + GUI + tray)

Clone của panel **"CPU frequency settings"** (KDE): chọn CPU hoặc *All CPUs*,
đặt giới hạn **Min/Max freq**, chọn **Governor**, bấm **Apply**. Thêm tuỳ chọn
EPP (energy performance preference) khi driver hỗ trợ (vd. `intel_pstate`).

## Nền tảng

| OS      | Backend        | Đơn vị giới hạn | Ghi chú |
|---------|----------------|-----------------|---------|
| Linux   | cpufreq sysfs (`/sys/devices/system/cpu/cpu*/cpufreq`) | MHz | ghi cần quyền (thường root) |
| Windows | `powercfg` processor throttling | % (PROCTHROTTLEMIN/MAX), governor = power scheme | áp dụng toàn hệ thống |
| khác    | stub           | — | báo `platform not supported` |

## Dùng CLI

```sh
vycpulimit                      # header + help
vycpulimit status [-cpu N|all] [-json]
vycpulimit set -cpu all -min 400 -max 3900 -governor powersave
vycpulimit set -cpu 0 -governor performance
vycpulimit set -epp balance_power
vycpulimit governors            # governor + EPP khả dụng
vycpulimit gui                  # mở cửa sổ + icon tray (bản build có GUI)
```

Tuỳ chọn chung: `-cpu N|all` (mặc định `all`), `-v`/`-vv`/`-vvv` (mức log),
`-version`, `-h`.

Quy tắc áp dụng (Linux): ghi **governor trước** (đổi governor có thể reset
limit), sau đó EPP, rồi min/max theo thứ tự an toàn — khi nâng min vượt max
hiện tại, max được ghi trước. Giới hạn ngoài `cpuinfo_min/max_freq` bị từ
chối. Domain = nhóm CPU chia sẻ policy (`related_cpus`), nên một lần ghi chỉ
đụng đúng các CPU cùng policy.

## Build

```sh
make build        # CLI thuần Go, CGO_ENABLED=0 → linux/windows/darwin
make test vet lint
make install      # link bin/vycpulimit
```

## GUI (Fyne) — build tag `gui` (+ `x11` trên Linux)

```sh
# Debian: cần gcc + headers GL/X11:
#   libgl1-mesa-dev libxrandr-dev libxxf86vm-dev libxi-dev libxcursor-dev
#   libxinerama-dev libxext-dev libx11-dev x11proto-dev
make gui          # go build -tags "gui x11" → vycpulimit-gui
make install-gui  # link bin/vycpulimit-gui
```

Máy thiếu `-dev` (không sudo): tải `.deb` về sysroot riêng và trỏ env:

```sh
SR=~/sysroot-fyne/root
PKG_CONFIG_PATH=$SR/usr/lib/x86_64-linux-gnu/pkgconfig \
CGO_CFLAGS=-I$SR/usr/include CGO_LDFLAGS=-L$SR/usr/lib/x86_64-linux-gnu \
  go build -tags "gui x11" -o vycpulimit-gui .
```

Windows: `GOOS=windows go build -tags gui` (MinGW/gcc, không cần X11).
Trên Windows giới hạn hiển thị theo `%` công suất vi xử lý.

### Tray

Icon tray (desktop.App) gồm: *Settings…* (mở cửa sổ), đổi governor nhanh cho
toàn hệ thống, *Refresh*, *Quit*. Đóng cửa sổ chỉ ẩn — thoát qua menu tray.

## Kiến trúc

```
main.go                    CLI (subcommands status/set/governors/gui)
version.go
internal/cpufreq/
  cpufreq.go               Policy/Request/Provider (Strategy) + Clamp
  linux.go                 sysfsProvider — đọc/ghi cpufreq sysfs
  windows.go               winProvider — powercfg throttle %
  other.go                 unsupportedProvider (stub)
  cpufreq_test.go          test trên fake sysfs (2 policy domain)
internal/gui/
  gui_fyne.go              //go:build gui — cửa sổ clone dialog + tray
  gui_stub.go              //go:build !gui — báo lỗi "rebuild -tags gui"
```
