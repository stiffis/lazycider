# Dependency changes

Ask the project owner to review any pull request that adds a Go module or changes its version. Include the reason for the change and commit the corresponding `go.mod` and `go.sum` together. The CI checks module checksums, the tidy module graph, and reachable vulnerabilities.

Keep backend and provider tests hermetic. Use `checkHermetic` where the integration harness is available and isolate `HOME` and the XDG directories in provider tests. Configuration fields may describe data and connections. Executable configuration and new `os/exec` usage are prohibited by the package boundary tests.

Pin GitHub Actions to a full commit SHA and record the release tag next to it. Review Dependabot updates before merging.
