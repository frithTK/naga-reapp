#!/bin/sh
# Installs only this user's application and launcher; retains account/library state.
set -eu
source_image="${1:-}"
if [ ! -f "$source_image" ]; then
  printf '%s\n' 'Запустите AppImage с параметром --install.' >&2
  exit 1
fi
appdir="$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)"
data_home="${XDG_DATA_HOME:-$HOME/.local/share}"
install_dir="$data_home/naga-reapp"
applications="$data_home/applications"
icons="$data_home/icons/hicolor/256x256/apps"
launcher_dir="${NAGA_INSTALL_BIN_DIR:-$HOME/.local/bin}"
image="$install_dir/NagaReapp-x86_64.AppImage"
mkdir -p "$install_dir" "$applications" "$icons" "$launcher_dir"
temporary="$install_dir/.NagaReapp.AppImage.new.$$"
trap 'rm -f "$temporary"' EXIT HUP INT TERM
cp -- "$source_image" "$temporary"
chmod 755 "$temporary"
mv -f -- "$temporary" "$image"
cp -- "$appdir/naga-reapp.png" "$icons/naga-reapp.png"
cat > "$launcher_dir/naga-reapp" <<'LAUNCHER'
#!/bin/sh
set -eu
exec "${XDG_DATA_HOME:-$HOME/.local/share}/naga-reapp/NagaReapp-x86_64.AppImage" --appimage-extract-and-run "$@"
LAUNCHER
chmod 755 "$launcher_dir/naga-reapp"
# Desktop entries apply string escaping before Exec argument escaping.
escaped_image="$(printf '%s' "$image" | sed -e 's/\\/\\\\\\\\/g' -e 's/"/\\\\"/g' -e 's/`/\\\\`/g' -e 's/\$/\\\\$/g' -e 's/%/%%/g')"
cat > "$applications/naga-reapp.desktop" <<DESKTOP
[Desktop Entry]
Type=Application
Name=Naga Reapp
Comment=Возврат приложений из вашего Apple ID
Exec=env "$escaped_image" --appimage-extract-and-run
Icon=naga-reapp
StartupWMClass=com.naga.reapp
Terminal=false
Categories=Utility;
StartupNotify=true
DESKTOP
chmod 644 "$applications/naga-reapp.desktop" "$icons/naga-reapp.png"
if command -v update-desktop-database >/dev/null 2>&1; then
  update-desktop-database "$applications" || true
fi
printf '%s\n' "Установлен Naga Reapp $(cat "$appdir/VERSION"). Запуск: меню приложений → Naga Reapp."
