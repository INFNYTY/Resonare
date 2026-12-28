{
  description = "Resonare development environment (Go + React/TS + MyGo WebKitGTK)";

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
    in
    {
      devShells = forAllSystems (pkgs:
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
        });
    };
}
