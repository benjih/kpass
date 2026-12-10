# Build environment for the KPass Android APK.
#
# Provides: Android SDK + NDK, Qt for Android (arm64-v8a) with a matching host
# Qt (for moc/rcc/androiddeployqt), Kirigami cross-compiled into the Qt
# Android prefix, breeze-icons sources, and Go.
#
# Built and used by android/build.sh (via `make android`).

FROM ubuntu:24.04

ARG QT_VERSION=6.10.3
ARG KF_VERSION=6.18.0
ARG GO_VERSION=1.27.4
ARG NDK_VERSION=27.2.12479018
ARG ANDROID_PLATFORM=35
ARG BUILD_TOOLS=35.0.0
ARG CMDLINE_TOOLS=13114758

ENV DEBIAN_FRONTEND=noninteractive LC_ALL=C.UTF-8
RUN apt-get update && apt-get install -qy --no-install-recommends \
        ca-certificates wget unzip zip xz-utils git \
        openjdk-17-jdk-headless \
        python3 python3-pip python3-venv \
        cmake ninja-build pkg-config build-essential \
        libgl-dev libegl1 libopengl0 libgl1 libdbus-1-3 libxkbcommon0 libfontconfig1 libglib2.0-0 \
    && rm -rf /var/lib/apt/lists/*

# --- Android SDK / NDK -------------------------------------------------------
ENV ANDROID_SDK_ROOT=/opt/android-sdk
ENV ANDROID_NDK_ROOT=/opt/android-sdk/ndk/${NDK_VERSION}
RUN mkdir -p ${ANDROID_SDK_ROOT}/cmdline-tools && cd /tmp && \
    wget -q https://dl.google.com/android/repository/commandlinetools-linux-${CMDLINE_TOOLS}_latest.zip && \
    unzip -q commandlinetools-linux-*.zip && \
    mv cmdline-tools ${ANDROID_SDK_ROOT}/cmdline-tools/latest && \
    rm commandlinetools-linux-*.zip && \
    yes | ${ANDROID_SDK_ROOT}/cmdline-tools/latest/bin/sdkmanager --licenses >/dev/null && \
    ${ANDROID_SDK_ROOT}/cmdline-tools/latest/bin/sdkmanager --install \
        "platform-tools" "platforms;android-${ANDROID_PLATFORM}" \
        "build-tools;${BUILD_TOOLS}" "ndk;${NDK_VERSION}" >/dev/null

# --- Qt (host + android_arm64_v8a) -------------------------------------------
RUN python3 -m venv /opt/aqt && /opt/aqt/bin/pip install -q aqtinstall && \
    /opt/aqt/bin/aqt install-qt linux desktop ${QT_VERSION} linux_gcc_64 \
        -O /opt/Qt -m qtshadertools && \
    /opt/aqt/bin/aqt install-qt all_os android ${QT_VERSION} android_arm64_v8a \
        -O /opt/Qt -m qtshadertools && \
    rm -rf /opt/aqt
ENV QT_HOST=/opt/Qt/${QT_VERSION}/gcc_64
ENV QT_ANDROID=/opt/Qt/${QT_VERSION}/android_arm64_v8a
# Fail early if any host Qt tool (moc, rcc, qsb, androiddeployqt...) is
# missing a system library.
RUN missing=$(for f in ${QT_HOST}/bin/* ${QT_HOST}/libexec/*; do ldd "$f" 2>/dev/null; done \
        | grep "not found" | sort -u); \
    if [ -n "$missing" ]; then echo "$missing"; exit 1; fi

# --- Kirigami (cross-compiled into the Qt Android prefix) --------------------
RUN cd /tmp && KF_SERIES=${KF_VERSION%.*} && \
    wget -q https://download.kde.org/stable/frameworks/${KF_SERIES}/extra-cmake-modules-${KF_VERSION}.tar.xz && \
    wget -q https://download.kde.org/stable/frameworks/${KF_SERIES}/kirigami-${KF_VERSION}.tar.xz && \
    tar xf extra-cmake-modules-${KF_VERSION}.tar.xz && tar xf kirigami-${KF_VERSION}.tar.xz && \
    cmake -S extra-cmake-modules-${KF_VERSION} -B ecm-build -G Ninja \
        -DCMAKE_INSTALL_PREFIX=/opt/ecm -DBUILD_TESTING=OFF -DBUILD_HTML_DOCS=OFF \
        -DBUILD_MAN_DOCS=OFF -DBUILD_QTHELP_DOCS=OFF && \
    cmake --build ecm-build && cmake --install ecm-build && \
    ${QT_ANDROID}/bin/qt-cmake -S kirigami-${KF_VERSION} -B kirigami-build -G Ninja \
        -DQT_HOST_PATH=${QT_HOST} \
        -DANDROID_SDK_ROOT=${ANDROID_SDK_ROOT} -DANDROID_NDK_ROOT=${ANDROID_NDK_ROOT} \
        -DCMAKE_BUILD_TYPE=Release \
        -DCMAKE_PREFIX_PATH=/opt/ecm \
        -DCMAKE_FIND_ROOT_PATH="${QT_ANDROID};/opt/ecm" \
        -DCMAKE_INSTALL_PREFIX=${QT_ANDROID} \
        -DKDE_INSTALL_QMLDIR=qml -DKDE_INSTALL_PLUGINDIR=plugins -DKDE_INSTALL_LIBDIR=lib \
        -DBUILD_TESTING=OFF -DBUILD_EXAMPLES=OFF -DUSE_DBUS=OFF -DBUILD_DESIGNERPLUGIN=OFF \
        -DCMAKE_DISABLE_FIND_PACKAGE_OpenMP=ON && \
    cmake --build kirigami-build && cmake --install kirigami-build && \
    rm -rf /tmp/*

# --- breeze-icons sources (a subset is bundled into the APK) -----------------
RUN cd /opt && KF_SERIES=${KF_VERSION%.*} && \
    wget -q https://download.kde.org/stable/frameworks/${KF_SERIES}/breeze-icons-${KF_VERSION}.tar.xz && \
    tar xf breeze-icons-${KF_VERSION}.tar.xz && mv breeze-icons-${KF_VERSION} breeze-icons && \
    rm breeze-icons-${KF_VERSION}.tar.xz

# --- Go ----------------------------------------------------------------------
RUN wget -q https://go.dev/dl/go${GO_VERSION}.linux-amd64.tar.gz && \
    tar x -C /usr/local -f go${GO_VERSION}.linux-amd64.tar.gz && rm go${GO_VERSION}.linux-amd64.tar.gz

# --- pkg-config for the Android Qt --------------------------------------------
# Qt's Android build ships no .pc files, and its libraries carry an ABI suffix
# (libQt6Core_arm64-v8a.so). Derive arm64 .pc files from the host ones so cgo's
# `#cgo pkg-config:` directives (miqt, internal/bridge) resolve.
RUN mkdir -p ${QT_ANDROID}/lib/pkgconfig && \
    cp ${QT_HOST}/lib/pkgconfig/*.pc ${QT_ANDROID}/lib/pkgconfig/ && \
    sed -i -re "s~${QT_HOST}~${QT_ANDROID}~g; s~gcc_64~android_arm64_v8a~g; s~-l(Qt6[A-Za-z0-9]+)~-l\1_arm64-v8a~g" \
        ${QT_ANDROID}/lib/pkgconfig/*.pc

ENV PATH=/usr/local/go/bin:${QT_HOST}/bin:${QT_HOST}/libexec:/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin
ENV PKG_CONFIG_PATH=${QT_ANDROID}/lib/pkgconfig
ENV CC=${ANDROID_NDK_ROOT}/toolchains/llvm/prebuilt/linux-x86_64/bin/aarch64-linux-android28-clang
ENV CXX=${ANDROID_NDK_ROOT}/toolchains/llvm/prebuilt/linux-x86_64/bin/aarch64-linux-android28-clang++
ENV CGO_ENABLED=1 GOOS=android GOARCH=arm64 GOFLAGS=-buildvcs=false
ENV CGO_CXXFLAGS="-std=c++17 -Wno-ignored-attributes"
ENV GOPATH=/root/go GOCACHE=/root/.cache/go-build

WORKDIR /src
