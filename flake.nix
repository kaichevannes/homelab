{
  inputs.nixpkgs.url = "github:NixOS/nixpkgs/nixpkgs-unstable";

  outputs =
    { nixpkgs, ... }:
    let
      system = "aarch64-darwin";
      pkgs = nixpkgs.legacyPackages.${system};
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
        ];
      };
    };
}
