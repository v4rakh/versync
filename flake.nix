{
  description = "Check and raise the version that several files of a repository hold";

  inputs.nixpkgs.url = "github:nixos/nixpkgs/nixos-unstable";

  outputs =
    { nixpkgs, ... }:
    let
      forAllSystems =
        f:
        nixpkgs.lib.genAttrs [
          "x86_64-linux"
          "aarch64-linux"
          "x86_64-darwin"
          "aarch64-darwin"
        ] (system: f nixpkgs.legacyPackages.${system});
    in
    {
      packages = forAllSystems (pkgs: {
        default = pkgs.buildGoModule {
          pname = "versync";
          version = "0.2.0";
          src = ./.;
          vendorHash = "sha256-DCp9LMbw8It+HtwVdcUkEV/zQGEzPjOaqSAUMRhKvEg=";
        };
      });

      devShells = forAllSystems (pkgs: {
        default = pkgs.mkShell {
          packages = with pkgs; [
            curl
            git-cliff
            gnumake
            go
            golangci-lint
            govulncheck
            grype
            jq
            openssh
          ];
        };
      });
    };
}
