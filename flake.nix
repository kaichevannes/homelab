{
  inputs.nixpkgs.url = "github:NixOS/nixpkgs/nixpkgs-unstable";

  outputs =
    { nixpkgs, ... }:
    let
      system = "aarch64-darwin";
      pkgs = nixpkgs.legacyPackages.${system};

      teleport = pkgs.stdenvNoCC.mkDerivation rec {
        pname = "teleport-bin";
        version = "19.0.3";
        src = pkgs.fetchurl {
          url = "https://cdn.teleport.dev/teleport-v${version}-darwin-arm64-bin.tar.gz";
          hash = "sha256-KdR0+3SnLa9akZ4zFjdPOP6YAW2AsxER/ETs+v1lwt8=";
        };
        installPhase = ''
          mkdir -p $out/bin $out/Applications
          cp tbot $out/bin/
          cp -R tsh.app tctl.app $out/Applications/
          ln -s $out/Applications/tsh.app/Contents/MacOS/tsh $out/bin/tsh
          ln -s $out/Applications/tctl.app/Contents/MacOS/tctl $out/bin/tctl
        '';
      };
    in
    {
      devShells.${system}.default = pkgs.mkShell {
        packages = with pkgs; [
          go
          (runCommand "pulumi-with-go" { } ''
            mkdir -p $out/bin
            cp ${pulumi}/bin/* $out/bin/
            cp ${pulumiPackages.pulumi-go}/bin/* $out/bin/
          '')
          crd2pulumi
          kubernetes-helm
          yq-go
          teleport
        ];
      };
    };
}
