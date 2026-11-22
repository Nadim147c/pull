{ lib, ... }: {
  perSystem = { pkgs, ... }: {
    devShells.default = pkgs.mkShell (finalAttrs: {
      name = "cup";
      nativeBuildInputs = with pkgs; [
        go_1_27
        pkg-config
        just
      ];
      buildInputs = with pkgs; [
        aria2
        aria2.buildInputs
      ];
      runtimeLibs = with pkgs; [
        aria2
        glib
        libGL
        gtk4
        pango
      ];
      env = {
        LD_LIBRARY_PATH = lib.makeLibraryPath finalAttrs.runtimeLibs;
      };
    });
  };
}
