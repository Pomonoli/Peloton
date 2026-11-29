# Security policy

## Supported versions

Use the latest stable Peloton release from [GitHub Releases](https://github.com/Pomonoli/Peloton/releases).
Its container image uses `ghcr.io/pomonoli/peloton`. Builds from main identify
themselves with a development version and commit.

## Reporting a vulnerability

Send suspected Peloton vulnerabilities privately to the repository owner.
Use **Report a vulnerability** on the GitHub Security tab when private reporting
is enabled. If the button is unavailable, contact your Peloton instance operator privately. Include the affected version or commit and enough detail to reproduce
the issue. Keep credentials and member data out of the report.

[Peloton Security](https://github.com/Pomonoli/Peloton/security) · [Pomonoli on GitHub](https://github.com/Pomonoli)

Report issues in upstream provider workers through the respective worker's
security process. Report issues in Garmin or Strava services to those vendors.

## Verifying images

Each release includes an image digest, keyless cosign signature, GitHub
provenance attestation and SPDX SBOM. Use the verification commands in the
release notes against the published digest.
