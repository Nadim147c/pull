{ lib, ... }: {
  perSystem = { pkgs, ... }: {
    devShells.default = pkgs.mkShell (finalAttrs: {
      name = "cup";
      nativeBuildInputs = with pkgs; [
        go_1_27
        zig_0_17
        gotestsum
        goose
        pkg-config
        just
        wrapGAppsHook4
      ];
      buildInputs = with pkgs; [
        aria2
        glib
        gtk4
        gsettings-desktop-schemas
        libGL
        pango
      ];
      runtimeLibs = with pkgs; [
        aria2
        glib
        libGL
        gtk4
        pango
      ];
      shellHook = ''
        export XDG_DATA_DIRS="${pkgs.gtk4}/share/gsettings-schemas/${pkgs.gtk4.name}:${pkgs.gsettings-desktop-schemas}/share/gsettings-schemas/${pkgs.gsettings-desktop-schemas.name}:${pkgs.glib}/share:''${XDG_DATA_DIRS:-/usr/local/share:/usr/share}"
        export LD_LIBRARY_PATH="${lib.makeLibraryPath finalAttrs.runtimeLibs}:$LD_LIBRARY_PATH"
      '';
    });
  };
}
