#!/bin/bash
#
# Builds the KPass APK. Runs inside the image from android/Dockerfile; use
# `make android` rather than invoking this directly.
#
# The repository is mounted read-only at /src and copied to /build, so the
# Android moc output and generated resources never touch the desktop tree.
# The signed APK and the signing keystore are written to /out.

set -Eeuo pipefail

APP=kpass
PACKAGE_NAME=com.benjih.kpass
ABI=arm64-v8a
GO_SONAME=libkpassgo_${ABI}.so
STUB_SONAME=lib${APP}_${ABI}.so
MIN_SDK=28

BUILD=/build
OUT=/out
LIBS=$BUILD/android-build/libs/$ABI

log() { printf '\n==> %s\n' "$*"; }

copy_sources() {
	log "Copying sources"
	rm -rf "$BUILD" && mkdir -p "$BUILD"
	tar -C /src \
		--exclude=./.git --exclude=./.devbox --exclude=./AppDir --exclude=./appimage \
		--exclude=./flatpak-build --exclude=./.flatpak-builder --exclude=./repo \
		--exclude=./android/out --exclude=./kpass \
		-cf - . | tar -C "$BUILD" -xf -
	cd "$BUILD"
	mkdir -p "$LIBS" android/package/res/drawable
	cp assets/KPass.png android/package/res/drawable/icon.png
}

generate_moc() {
	log "Running moc"
	moc internal/bridge/databasemanager.h -o internal/bridge/moc_databasemanager.cpp
}

# bundled_icon_names prints every icon name the app or Kirigami may request:
# quoted kebab-case strings in our QML, plus the list Kirigami's own CMake
# macro packages for Android apps.
bundled_icon_names() {
	grep -rhoE '"[a-z0-9]+(-[a-z0-9]+)*"' qml | tr -d '"'
	grep -v "^#" android/kirigami-icons.txt
}

# collect_icons copies the needed breeze SVGs (all sizes) into a minimal
# theme under res/icons/breeze and writes an index.theme for it. The breeze
# source tree only ships index.theme.in (filled in by its CMake build), so the
# index is generated here from the directories actually bundled.
collect_icons() {
	log "Collecting breeze icons"
	local src=/opt/breeze-icons/icons dst=res/icons/breeze count=0
	mkdir -p "$dst"
	for name in $(bundled_icon_names | sort -u); do
		while IFS= read -r f; do
			local rel=${f#"$src"/}
			mkdir -p "$dst/$(dirname "$rel")"
			cp -L "$f" "$dst/$rel"
			count=$((count + 1))
		done < <(find "$src" -name "$name.svg")
	done
	echo "bundled $count icon files"

	local dirs; dirs=$(cd "$dst" && find . -mindepth 2 -maxdepth 2 -type d | sed 's~^\./~~' | sort)
	{
		echo "[Icon Theme]"
		echo "Name=Breeze"
		echo "Directories=$(echo "$dirs" | paste -sd,)"
		for d in $dirs; do
			local size=${d##*/}
			echo
			echo "[$d]"
			if [[ $size =~ ^[0-9]+$ ]]; then
				echo "Size=$size"
				echo "Type=Fixed"
			else
				echo "Size=16"
				echo "Type=Scalable"
				echo "MinSize=8"
				echo "MaxSize=512"
			fi
		done
	} > "$dst/index.theme"
}

# generate_resources packs qml/, the app icon, and the icon subset into
# internal/kde/kpass.rcc, which kde_android.go embeds and registers.
generate_resources() {
	collect_icons
	log "Generating Qt resources"
	{
		echo '<!DOCTYPE RCC><RCC version="1.0"><qresource prefix="/">'
		find qml -type f | sort | sed 's~.*~  <file>&</file>~'
		echo '  <file>assets/KPass.png</file>'
		(cd res && find icons -type f | sort | sed 's~.*~  <file alias="&">res/&</file>~')
		echo '</qresource></RCC>'
	} > kpass.qrc
	# Qt for Android is built without zstd, so force zlib compression.
	rcc --binary --compress-algo zlib -o internal/kde/kpass.rcc kpass.qrc
}

# build_stub compiles the "main" library androiddeployqt and Qt's Java loader
# expect. Its main() dlopens the Go library and calls AndroidMain, because
# Go's c-shared mode cannot export a symbol named main. It links the Qt
# libraries the app uses so androiddeployqt bundles them.
build_stub() {
	log "Building launcher stub"
	cat > /tmp/stub.cpp <<EOF
#include <android/log.h>
#include <dlfcn.h>
#include <stdlib.h>

int main(int argc, char **argv) {
    void *handle = dlopen("$GO_SONAME", RTLD_NOW);
    if (!handle) {
        __android_log_print(ANDROID_LOG_ERROR, "kpass", "dlopen: %s", dlerror());
        exit(1);
    }
    auto goMain = reinterpret_cast<void (*)(int, char **)>(dlsym(handle, "AndroidMain"));
    if (!goMain) {
        __android_log_print(ANDROID_LOG_ERROR, "kpass", "dlsym: %s", dlerror());
        exit(1);
    }
    // Qt's loader passes the real argv (argv[0] lives in the app's native
    // library directory, which Qt uses to locate its plugins); forward it.
    goMain(argc, argv);
    return 0;
}
EOF
	$CXX -shared -fPIC /tmp/stub.cpp -o "$LIBS/$STUB_SONAME" \
		-Wl,-soname,"$STUB_SONAME" -ldl -llog \
		-L"$QT_ANDROID/plugins/platforms" -lplugins_platforms_qtforandroid_${ABI} \
		$(pkg-config --libs Qt6Widgets Qt6Qml Qt6Quick Qt6QuickControls2)
}

build_go() {
	log "Compiling Go library"
	go build -buildmode=c-shared \
		-ldflags "-s -w -extldflags -Wl,-soname,$GO_SONAME" \
		-o "$LIBS/$GO_SONAME" .
	rm -f "$LIBS/${GO_SONAME%.so}.h"
}

write_deployment_settings() {
	local ndk=$ANDROID_NDK_ROOT
	local build_tools; build_tools=$(ls "$ANDROID_SDK_ROOT/build-tools" | sort -V | tail -n1)
	local target_sdk; target_sdk=$(ls "$ANDROID_SDK_ROOT/platforms" | sed 's/android-//' | sort -n | tail -n1)
	cat > deployment-settings.json <<EOF
{
	"description": "Generated by android/build.sh",
	"qt": { "$ABI": "$QT_ANDROID" },
	"qtHostDirectory": "$QT_HOST",
	"qtDataDirectory": ".",
	"qtLibExecsDirectory": "libexec",
	"qtLibsDirectory": "lib",
	"qtPluginsDirectory": "plugins",
	"qtQmlDirectory": "qml",
	"sdk": "$ANDROID_SDK_ROOT",
	"sdkBuildToolsRevision": "$build_tools",
	"ndk": "$ndk",
	"toolchain-prefix": "llvm",
	"tool-prefix": "llvm",
	"useLLVM": true,
	"ndk-host": "linux-x86_64",
	"architectures": { "$ABI": "aarch64-linux-android" },
	"android-min-sdk-version": "$MIN_SDK",
	"android-target-sdk-version": "$target_sdk",
	"android-package-name": "$PACKAGE_NAME",
	"android-app-name": "KPass",
	"android-package-source-directory": "$BUILD/android/package",
	"qml-importscanner-binary": "$QT_HOST/libexec/qmlimportscanner",
	"rcc-binary": "$QT_HOST/libexec/rcc",
	"qml-root-path": ["$BUILD/qml"],
	"qml-import-paths": "$QT_ANDROID/qml",
	"stdcpp-path": "$ndk/toolchains/llvm/prebuilt/linux-x86_64/sysroot/usr/lib/",
	"application-binary": "$APP"
}
EOF
}

ensure_keystore() {
	if [[ -f $OUT/kpass.keystore && -f $OUT/kpass.keystore.env ]]; then
		return
	fi
	log "Generating a local signing keystore in android/out/"
	local pass; pass=$(head -c32 /dev/urandom | sha256sum | cut -c1-40)
	keytool -genkeypair -noprompt -dname "cn=KPass" -keyalg RSA -keysize 2048 \
		-alias kpass -validity 20000 \
		-keystore "$OUT/kpass.keystore" -storepass "$pass" -keypass "$pass"
	printf 'KEYSTORE_PASS=%s\n' "$pass" > "$OUT/kpass.keystore.env"
}

package_apk() {
	log "Packaging APK"
	write_deployment_settings
	androiddeployqt ${ANDROIDDEPLOYQT_FLAGS:-} --input deployment-settings.json --output android-build \
		--android-platform "android-$(ls "$ANDROID_SDK_ROOT/platforms" | sed 's/android-//' | sort -n | tail -n1)" \
		--release

	ensure_keystore
	# shellcheck disable=SC1091
	source "$OUT/kpass.keystore.env"
	local tools; tools=$ANDROID_SDK_ROOT/build-tools/$(ls "$ANDROID_SDK_ROOT/build-tools" | sort -V | tail -n1)
	local unsigned=android-build/build/outputs/apk/release/android-build-release-unsigned.apk
	"$tools/zipalign" -f -p 4 "$unsigned" /tmp/aligned.apk
	"$tools/apksigner" sign --ks "$OUT/kpass.keystore" --ks-key-alias kpass \
		--ks-pass "pass:$KEYSTORE_PASS" --key-pass "pass:$KEYSTORE_PASS" \
		--out "$OUT/$APP.apk" /tmp/aligned.apk
	log "Done: android/out/$APP.apk"
}

main() {
	copy_sources
	generate_moc
	generate_resources
	build_stub
	build_go
	package_apk
}

# Run only when executed; sourcing exposes the steps for debugging.
if [[ ${BASH_SOURCE[0]} == "$0" ]]; then
	main "$@"
fi
