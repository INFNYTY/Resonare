{
  description = "Resonare development environment (Go + React/TS + MyGo WebKitGTK + Android)";

  inputs = {
    nixpkgs.url = "github:NixOS/nixpkgs/nixpkgs-unstable";
  };

  outputs = { self, nixpkgs }:
    let
      systems = [
        "x86_64-linux"
        "aarch64-linux"
        "x86_64-darwin"
        "aarch64-darwin"
      ];
      forAllSystems = f:
        nixpkgs.lib.genAttrs systems (system: f (import nixpkgs { inherit system; }));
      forAllAndroidSystems = f:
        nixpkgs.lib.genAttrs [ "x86_64-linux" "aarch64-linux" ] (system:
          f (import nixpkgs {
            inherit system;
            config = {
              allowUnfree = true;
              android_sdk.accept_license = true;
            };
          }));
    in
    {
      devShells = nixpkgs.lib.recursiveUpdate
        (forAllSystems (pkgs:
          let
            linuxLibs = pkgs.lib.optionals pkgs.stdenv.isLinux [
              pkgs.gtk4
              pkgs.webkitgtk_6_0
              pkgs.glib
              pkgs.glib-networking
              pkgs.libsoup_3
              pkgs.cairo
              pkgs.pango
              pkgs.gdk-pixbuf
              pkgs.mesa
              pkgs.vulkan-loader
              pkgs.libglvnd
              pkgs.gsettings-desktop-schemas
              pkgs.adwaita-icon-theme
            ];
          in
          {
            default = pkgs.mkShell {
              packages = [
                pkgs.go_1_27
                pkgs.nodejs
                pkgs.pnpm
                pkgs.bun
                pkgs.pkg-config
                pkgs.git
                pkgs.gnumake
              ] ++ linuxLibs;

              shellHook = pkgs.lib.optionalString pkgs.stdenv.isLinux ''
                export LD_LIBRARY_PATH="${pkgs.lib.makeLibraryPath linuxLibs}:''${LD_LIBRARY_PATH:-}"
                export GIO_EXTRA_MODULES="${pkgs.glib-networking}/lib/gio/modules"
                export XDG_DATA_DIRS="${pkgs.gsettings-desktop-schemas}/share/gsettings-schemas/${pkgs.gsettings-desktop-schemas.name}:${pkgs.gtk4}/share/gsettings-schemas/${pkgs.gtk4.name}:${pkgs.adwaita-icon-theme}/share:''${XDG_DATA_DIRS:-}"
              '' + ''
                echo "Resonare devShell ready:"
                echo "  go:   $(go version)"
                echo "  node: $(node -v) | pnpm: $(pnpm -v) | bun: $(bun -v)"
              '';
            };
          }))
        (forAllAndroidSystems (pkgs:
          let
            androidComposition = pkgs.androidenv.composeAndroidPackages {
              platformVersions = [ "36" ];
              buildToolsVersions = [ "35.0.0" "36.0.0" ];
              platformToolsVersion = "latest";
              includeNDK = true;
              includeCmake = false;
            };
            androidSdk = androidComposition.androidsdk;
            ndkDir = "${androidSdk}/libexec/android-sdk/ndk";
          in
          {
            android = pkgs.mkShell {
              packages = [
                pkgs.go_1_27
                pkgs.jdk21
                androidSdk
                pkgs.nodejs
                pkgs.pnpm
                pkgs.gnumake
              ];

              shellHook = ''
                export JAVA_HOME="${pkgs.jdk21}"
                export ANDROID_HOME="${androidSdk}/libexec/android-sdk"
                export ANDROID_SDK_ROOT="$ANDROID_HOME"
                if [ -d "${ndkDir}" ]; then
                  export ANDROID_NDK_HOME="$(ls -d ${ndkDir}/* 2>/dev/null | sort -V | tail -n 1)"
                fi
                echo "Resonare Android devShell ready:"
                echo "  ANDROID_HOME=$ANDROID_HOME"
                echo "  ANDROID_NDK_HOME=''${ANDROID_NDK_HOME:-none}"
                echo "  JAVA_HOME=$JAVA_HOME"
              '';
            };
          }));
    };
}