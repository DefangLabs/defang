{
  pkgs ? import <nixpkgs> { },
}:
let
  go_1_26_12 = pkgs.go_1_26.overrideAttrs (_: {
    version = "1.26.12";
    src = pkgs.fetchurl {
      url = "https://go.dev/dl/go1.26.12.src.tar.gz";
      hash = "sha256-e6hJwtfQxIXHm+RGcKNpMQbmwWrbNz2NUPkvW9EAPAE=";
    };
  });
in
pkgs.callPackage ./pkgs/defang/cli.nix { inherit go_1_26_12; }
