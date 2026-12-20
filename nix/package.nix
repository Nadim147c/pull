{
  lib,
  stdenv,
  makeWrapper,
  buildGoModule,
  nix-update-script,
  pkg-config,
  aria2,
  glib,
  libGL,
  gtk4,
  pango,
}:

buildGoModule (finalAttrs: {
  pname = "pull";
  version = "0-unstable-2026-12-20";

  src = lib.cleanSource (
    lib.fileset.toSource {
      root = ../.;
      fileset = lib.fileset.unions [
        ../internal
        ../main.go
        ../go.mod
        ../go.sum
      ];
    }
  );

  vendorHash = "sha256-h5ea7NQHS5fw2jyE23/pQGpBe/V64DRTFuAaxK7HemE=";

  ldflags = [
    "-s"
    "-w"
  ];

  nativeBuildInputs = [
    makeWrapper
  ];

  buildInputs = [

    aria2
    glib
    libGL
    gtk4
    pango
  ];

  postInstall = ''
    wrapProgram $out/bin/pull \
        --set MYGO_NATIVE_A2W ${finalAttrs.passthru.liba2w}/lib/liba2w.so \
        --prefix LD_LIBRARY_PATH : ${lib.makeLibraryPath finalAttrs.buildInputs}
  '';

  preCheck = ''
    export MYGO_NATIVE_A2W=${finalAttrs.passthru.liba2w}/lib/liba2w.so
  '';

  passthru = {
    updateScript = nix-update-script { };
    liba2w = stdenv.mkDerivation {
      pname = "${finalAttrs.pname}-liba2w";
      inherit (finalAttrs) version;
      src = "${finalAttrs.src}/internal/aria2/wrapper";
      dontUnpack = true;
      nativeBuildInputs = [ pkg-config ];
      buildInputs = [ aria2 ];
      buildPhase = ''
        runHook preBuild
        cp -r "$src"/. .
        chmod -R u+w .
        g++ \
          -std=c++11 \
          -Wall -Wextra \
          -O2 \
          -fPIC -shared \
          $(pkg-config --cflags libaria2) \
          aria2_wrapper.cpp \
          $(pkg-config --libs libaria2) \
          -o liba2w.so
        runHook postBuild
      '';
      installPhase = ''
        runHook preInstall
        mkdir -p "$out/lib"
        cp liba2w.so "$out/lib/liba2w.so"
        runHook postInstall
      '';
      meta = {
        inherit (finalAttrs.meta) license maintainers platforms;
        description = "Actually stupidly fast library wrapper";
      };
    };
  };

  meta = {
    description = "Stupidly fast download manager";
    license = lib.licenses.gpl3Only;
    mainProgram = "pull";
    maintainers = with lib.maintainers; [ Nadim147c ];
    platforms = [
      "x86_64-linux"
      "aarch64-linux"
    ];
  };
})
