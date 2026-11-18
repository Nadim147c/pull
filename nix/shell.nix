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
        glib
        libGL
        gtk3
        pango
      ];
      env = {
        LD_LIBRARY_PATH = lib.makeLibraryPath finalAttrs.buildInputs;
      };
    });
  };
}
