# syntax=docker/dockerfile:1.10
#
# Builds the release APK of the mobile client, then hands it to the host
# (compose.yaml mounts ./artifacts on /artifacts). Every tool version is pinned
# here, the same as in CI (.github/workflows/mobile.yml): change them together.

# --- Toolchain: JDK, Android SDK and NDK, Flutter --------------------------
# Temurin 21 on Ubuntu 24.04, the JDK of the CI.
FROM eclipse-temurin:21-jdk-noble@sha256:43151467884a80872f6b3683c08969a8d07188ce3d0c357da52bb7e931c350c1 AS toolchain

# Ubuntu packages are not pinned: the archive drops old versions, so a pin
# would break the build. The base image is pinned by digest, and every tool
# the APK depends on is pinned below.
RUN apt-get update \
 && apt-get install -y --no-install-recommends ca-certificates curl git unzip xz-utils \
 && rm -rf /var/lib/apt/lists/*

# Android command-line tools 24.0. The SHA-1 is the one published by Google in
# https://dl.google.com/android/repository/repository2-3.xml.
ENV ANDROID_HOME=/opt/android-sdk
ARG CMDLINE_TOOLS_ZIP=commandlinetools-linux-17093898_latest.zip
ARG CMDLINE_TOOLS_SHA1=004febf4fc1c08a429c3a8bb9811ce5b48c69652
RUN curl -fsSLo /tmp/tools.zip "https://dl.google.com/android/repository/${CMDLINE_TOOLS_ZIP}" \
 && echo "${CMDLINE_TOOLS_SHA1}  /tmp/tools.zip" | sha1sum -c - \
 && mkdir -p "${ANDROID_HOME}/cmdline-tools" \
 && unzip -q /tmp/tools.zip -d "${ANDROID_HOME}/cmdline-tools" \
 && mv "${ANDROID_HOME}/cmdline-tools/cmdline-tools" "${ANDROID_HOME}/cmdline-tools/latest" \
 && rm /tmp/tools.zip
ENV PATH="${ANDROID_HOME}/cmdline-tools/latest/bin:${PATH}"

# Every SDK package the Gradle build asks for, installed here so that a code
# change does not download them again: platforms, build tools and CMake for
# AGP, and the NDK required by Flutter 3.50.1 (the CI caches the same one).
# sdkmanager cannot pin platform-tools: it installs the latest one.
RUN yes | sdkmanager --licenses > /dev/null \
 && sdkmanager --install \
      "platform-tools" \
      "platforms;android-35" \
      "platforms;android-36" \
      "build-tools;36.0.0" \
      "cmake;3.22.1" \
      "ndk;28.2.13676358" > /dev/null

# Flutter 3.50.1, the version of mobile/pubspec.yaml, pinned on its commit.
ENV FLUTTER_HOME=/opt/flutter
ARG FLUTTER_VERSION=3.50.1
ARG FLUTTER_COMMIT=ae9b586f34a8443573f82ef57c3bf914a908cbf7
RUN git clone --quiet --depth 1 --branch "${FLUTTER_VERSION}" https://github.com/flutter/flutter.git "${FLUTTER_HOME}" \
 && test "$(git -C "${FLUTTER_HOME}" rev-parse HEAD)" = "${FLUTTER_COMMIT}"
ENV PATH="${FLUTTER_HOME}/bin:${PATH}"
RUN flutter --disable-analytics > /dev/null \
 && flutter config --no-cli-animations > /dev/null \
 && flutter precache --android > /dev/null

# --- API client -------------------------------------------------------------
# The Dart client of the public API, generated from the contract like
# tool/generate.sh does (ADR 0011). The script reads its image from the FROM
# line below: keep it on one line, ending with "AS api-client". compose.yaml
# passes contracts/ as the additional build context "contracts".
FROM openapitools/openapi-generator-cli:v7.28.0@sha256:249e571fca62e542534772bbc20a9f9f76bccedd3632c865a9c12a0450cbfb30 AS api-client
COPY --from=contracts openapi.yaml /contracts/openapi.yaml
# No network for the third-party generator; its warnings and errors stay in
# the build log, and pipefail keeps its exit code.
SHELL ["/bin/bash", "-o", "pipefail", "-c"]
RUN --network=none java -jar /opt/openapi-generator/modules/openapi-generator-cli/target/openapi-generator-cli.jar generate \
      --input-spec /contracts/openapi.yaml \
      --generator-name dart \
      --output /area_api \
      --additional-properties pubName=area_api \
      --global-property apiTests=false,modelTests=false,apiDocs=false,modelDocs=false \
      | { grep -E 'WARN|ERROR' || true; }

# --- Build ------------------------------------------------------------------
FROM toolchain AS build
WORKDIR /src

# Dependencies first, so that a code change does not download them again. The
# generated client is a path dependency (pubspec.yaml), so it comes first too.
COPY --from=api-client /area_api generated/area_api
COPY pubspec.yaml pubspec.lock ./
RUN flutter pub get --enforce-lockfile

COPY . .

# Release signing (SYS-SECRETS): the keystore and its passwords come from
# optional build secrets, never from the repository or an image layer. Without
# them, android/app/build.gradle.kts falls back to the debug key and says so.
# The key alias is not secret: it is a plain build argument.
# Docker does not include secrets in its cache key: SIGNING_KEY_ID (alias,
# key version, and whether a keystore is given; no path) makes a key change
# rebuild this step instead of reusing an APK signed with the previous key.
ARG ANDROID_KEY_ALIAS=
ARG SIGNING_KEY_ID=none
RUN --mount=type=cache,target=/root/.gradle \
    --mount=type=secret,id=android_keystore,target=/run/secrets/android_keystore,required=false \
    --mount=type=secret,id=android_keystore_password,env=AREA_KEYSTORE_PASSWORD,required=false \
    --mount=type=secret,id=android_key_password,env=AREA_KEY_PASSWORD,required=false \
    if [ -s /run/secrets/android_keystore ]; then \
      echo "Signing the release APK with the given keystore (${SIGNING_KEY_ID})"; \
    else \
      echo "WARNING: no ANDROID_KEYSTORE_FILE, the release APK is signed with a debug key"; \
    fi \
 && AREA_KEYSTORE_FILE=/run/secrets/android_keystore AREA_KEY_ALIAS="${ANDROID_KEY_ALIAS}" \
    flutter build apk --release \
 && cp build/app/outputs/flutter-apk/app-release.apk /area.apk

# --- Output: only the APK ---------------------------------------------------
FROM busybox:1.37@sha256:a7dbc319b1438115a207e11930dc4bb3e643dcb3ec0bdd694bb36cd8fad289ec
COPY --from=build /area.apk /area.apk
# Copies the APK into the mounted folder, readable by everyone, then stays up
# doing nothing: `docker compose up --wait` treats a service that exits as a
# failure, even with code 0. The copy goes through a temporary file and an
# atomic rename, so the folder never holds a half-written APK. The compose
# healthcheck reports the service ready once the APK there is this image's.
CMD ["sh", "-c", "cp /area.apk /artifacts/.area.apk.tmp && chmod 0644 /artifacts/.area.apk.tmp && mv -f /artifacts/.area.apk.tmp /artifacts/area.apk && echo 'APK written to artifacts/area.apk' && exec sleep 2147483647"]
