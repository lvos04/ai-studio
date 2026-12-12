#!/bin/bash
# Alleen een virtuele proef. Dit script mount geen schijven.
set -euo pipefail
: "${KETEN:?Kies een ketenmap}"
export TMPDIR="$KETEN/tmp" HOME="$KETEN/home" PATH="$KETEN/tools/virt/usr/bin:$KETEN/bin:$PATH"
mkdir -p "$KETEN/tmp" "$KETEN/os"
work=$(mktemp -d "$KETEN/tmp/televisie-XXXXXX")
trap 'rm -rf -- "$work"' EXIT
iso="$work/iso"
root="$work/initramfs"
mkdir -p "$iso/boot/grub" "$root/"{dev,proc,sys}
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -p 2 -trimpath -buildvcs=false -ldflags="-s -w" -o "$root/init" ./templates/os/televisie
cp "$KETEN/tools/virt/boot/vmlinuz-7.0.0-48-generic" "$iso/boot/linux"
cp templates/os/grub.cfg "$iso/boot/grub/"
printf '%s\n' 'House TV OS · lokale proefversie' > "$iso/lds-v1"
for slot in A B;do
 printf '%s\n' "$slot" > "$root/versie"
 (cd "$root";find . -print0 | LC_ALL=C sort -z | cpio --null -o --quiet --format=newc --owner=0:0 --reproducible | gzip -n -2 > "$iso/boot/$slot.cpio.gz")
done
printf 'search --file --set=root /lds-v1\nconfigfile /boot/grub/grub.cfg\n' > "$work/instap.cfg"
grub-mkstandalone -O x86_64-efi --locales="" --fonts="" --themes="" -o "$work/bootx64.efi" "boot/grub/grub.cfg=$work/instap.cfg"
img="$iso/boot/efi.img"
truncate -s 20M "$img"
mformat -i "$img" -v LDSBOOT ::
mmd -i "$img" ::/EFI ::/EFI/BOOT
mcopy -i "$img" "$work/bootx64.efi" ::/EFI/BOOT/BOOTX64.EFI
(cd "$iso";sha256sum boot/*cpio.gz boot/linux boot/grub/grub.cfg boot/efi.img > manifest.sha256)
xorriso -as mkisofs -quiet -V LDS_LAB_TV -R -J -e boot/efi.img -no-emul-boot -o "$work/tv.iso" "$iso"
cp "$work/tv.iso" "$KETEN/os/house-tv-lab.iso"
cp "$iso/manifest.sha256" "$KETEN/os/"
(cd "$KETEN/os";sha256sum house-tv-lab.iso > house-tv-lab.iso.sha256;sha256sum -c house-tv-lab.iso.sha256)
