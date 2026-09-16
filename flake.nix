{
  description = "Lamha — a GTK4, desktop-portal screenshot tool";

  inputs.nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";

  outputs = { self, nixpkgs }:
    let
      systems = [ "x86_64-linux" "aarch64-linux" ];
      forAllSystems = nixpkgs.lib.genAttrs systems;
    in {
      devShells = forAllSystems (system:
        let pkgs = import nixpkgs { inherit system; };
        in {
          default = pkgs.mkShell {
            shellHook = ''
              # libspa's pkg-config file includes compiler flags that cgo's
              # conservative default allow-list rejects.
              export CGO_CFLAGS_ALLOW="-fno-strict-overflow|-fno-strict-aliasing"
            '';
            packages = [
              pkgs.go
              pkgs.gopls
              pkgs.gcc
              pkgs.gtk4
              pkgs.gdk-pixbuf
              pkgs.librsvg
              pkgs.gobject-introspection
              pkgs.pkg-config
              pkgs.pipewire
              pkgs.gnome-screenshot
              pkgs.noto-fonts
              pkgs.fontconfig
            ];
          };
        });
    };
}
