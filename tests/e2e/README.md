# E2E Tests

End-to-end tests for the Scality CSI Driver for S3 that validate functionality in real Kubernetes environments.

## Quick Start

```bash
# Full workflow: load credentials, install driver, run tests
S3_ENDPOINT_URL=https://your-s3-endpoint.com mage e2e:all
```

## Available Commands

| Command | Description |
|---------|-------------|
| `make e2e-all` | Install driver + run all tests |
| `make e2e` | Run tests on existing driver |
| `make e2e-go` | Run only Go-based tests |

## Configuration

### Required

- **S3_ENDPOINT_URL**: Your S3 endpoint URL
- **Credentials**: Loaded automatically from `integration_config.json` by `mage e2e:all`

### Optional

- **KUBECONFIG**: Path to kubeconfig (default: `~/.kube/config`)
- **CSI_NAMESPACE**: Kubernetes namespace (default: `kube-system`)

## Examples

```bash
# Full workflow (loads credentials from integration_config.json automatically)
S3_ENDPOINT_URL=http://10.200.4.125:8000 mage e2e:all

# With custom kubeconfig
KUBECONFIG=/path/to/config S3_ENDPOINT_URL=https://s3.example.com mage e2e:all

# Run only Go tests
S3_ENDPOINT_URL=https://s3.example.com mage e2e:goTest
```

## Credential Configuration

Credentials are loaded automatically from `tests/e2e/integration_config.json` by `mage e2e:all`.
The Mage target reads the JSON file and sets `ACCOUNT1_ACCESS_KEY` and `ACCOUNT1_SECRET_KEY`
environment variables.

## Running Specific Test Suites

You can run specific test suites using ginkgo's `--focus` flag. Below are all available test suites:

### Available Test Suites (--focus options)

| Focus Pattern | Description | Prerequisites |
|---------------|-------------|---------------|
| `"credentials"` | Authentication scenarios and credential handling | Multi-account credentials loaded |
| `"mountoptions"` | Mount option validation and behavior | Standard credentials |
| `"multivolume"` | Multiple volume mounting scenarios | Standard credentials |
| `"cache"` | Local cache functionality testing | Standard credentials |
| `"filepermissions"` | File permission handling on mounted volumes | Standard credentials |
| `"directorypermissions"` | Directory permission handling | Standard credentials |
| `"CSI Volumes"` | **All test suites** (includes standard CSI compliance + custom tests) | Standard credentials |

### Running Specific Test Suites

**Prerequisites (for all test suites):**

1. A running Kubernetes cluster with the CSI driver installed
2. S3 credentials set as environment variables (or use `mage e2e:all` which loads them automatically)
3. `S3_ENDPOINT_URL` environment variable set
4. `KUBECONFIG` pointing to your cluster

**Basic setup:**

```bash
# Set environment variables
export KUBECONFIG=~/.kube/config
export S3_ENDPOINT_URL="http://s3.example.com:8000"

# Navigate to e2e directory
cd tests/e2e
```

**Examples:**

```bash
# Run credentials tests
ginkgo run -v --focus "credentials" .

# Run mount options tests
ginkgo run -v --focus "mountoptions" .

# Run ALL test suites (includes standard CSI compliance + custom tests)
ginkgo run -v --focus "CSI Volumes" .

# Run multiple test suites (using regex pattern)
ginkgo run -v --focus "credentials|mountoptions" .

# Alternative: Run with S3 endpoint as flag
ginkgo run -v --focus "credentials" . -- --s3-endpoint-url=http://s3.example.com:8000
```

## Troubleshooting

- **Authentication errors**: Check credentials in `integration_config.json`
- **Network issues**: Verify S3 endpoint is accessible
- **KUBECONFIG errors**: Ensure kubectl can connect to your cluster

## E2E Test Image

The e2e suite is also published as a container image, so other CI systems (for example
Scality Integration, which tests S3 Connector builds) run the same tests without copying them:

- Image: `ghcr.io/scality/mountpoint-s3-csi-driver/e2e-tests:<tag>` (see [Image tags](#image-tags)).
  The image installs the driver image named by `CSI_IMAGE_TAG` (baked in at build time) with the
  Helm chart from the commit it was built from.
- Built from [`tests/e2e/Dockerfile`](Dockerfile) (build context: repository root). It contains
  Go with warm module and build caches, Mage, Ginkgo, kubectl and Helm; it needs no network
  access to Go servers at run time.
- Entrypoint `mage`, default command `e2e:all` (load credentials, `helm upgrade --install`
  the driver, run the Ginkgo suite). Working directory: `/workspace` (a copy of the repository
  files Mage needs).

### Image tags

| Tag | Published by | Driver image installed | Use |
|-----|--------------|------------------------|-----|
| `<sha>` (commit SHA) | E2E workflow, on every pull request and `main` push | dev image `<sha>` (amd64 only) | Trying a change before a release |
| `<release>` (for example `2.2.0`) | Release workflow | `<release>` | Pinning a released driver |

- Release tags are immutable: the release workflow fails rather than re-push an existing
  `<release>` image tag. A release whose `<release>` test image already exists ends with a red
  test image guard job and no test image build; the driver release itself completes.
- A test-only change (`tests/e2e`, `magefiles`, `tests/e2e/Dockerfile`) reaches the published
  image with the next driver release.
- A change to the test image contract (inputs, mounts, paths, entrypoint or default command) must
  be called out in the release notes, since consumers pin a tag and run it with fixed options.

### Inputs

| Input | How | Required |
|-------|-----|----------|
| Cluster access | Mount a kubeconfig and set `KUBECONFIG` to its path | Yes |
| S3 endpoint | `S3_ENDPOINT_URL`, for example `http://s3.example.com:8000` | Yes |
| Credentials | Mount a file over `/workspace/tests/e2e/integration_config.json` (same shape as the [default file](integration_config.json): `credentials.account.account1` and `account2` with `username`, `accessKey`, `secretKey`, `canonicalId`) | No (defaults to the CloudServer test accounts) |
| JUnit report | `JUNIT_REPORT=test-results/<name>.xml` (relative to `tests/e2e`) and mount a directory at `/workspace/tests/e2e/test-results` | No |
| Namespace | `CSI_NAMESPACE` (default `kube-system`) | No |
| Driver image | `CSI_IMAGE_REPOSITORY`, `CSI_IMAGE_TAG` override the baked-in values | No |

DNS is the caller's job: the S3 endpoint host name must resolve inside the test container (it
creates buckets) and inside the cluster pods (Mountpoint pods mount the buckets). With kind,
`mage e2e:configureCIDNS` adds the CoreDNS entry; for the container, use `--add-host`, the host's
`/etc/hosts` or the host network.

The exit code is the test result. Uninstall the driver (`mage e2e:uninstall` with the same image)
before a second run on the same cluster if you want a clean install; `e2e:all` upgrades an
existing release in place.

### Example

```bash
docker run --rm --network host \
  --add-host s3.example.com:<S3 host IP> \
  -v "$HOME/.kube/config:/kube/config:ro" -e KUBECONFIG=/kube/config \
  -e S3_ENDPOINT_URL=http://s3.example.com:8000 \
  -v "$PWD/integration_config.json:/workspace/tests/e2e/integration_config.json:ro" \
  -e JUNIT_REPORT=test-results/e2e-tests-results.xml \
  -v "$PWD/test-results:/workspace/tests/e2e/test-results" \
  ghcr.io/scality/mountpoint-s3-csi-driver/e2e-tests:2.2.0
```

`nerdctl run` takes the same options. To build the image locally:

```bash
docker build -f tests/e2e/Dockerfile --build-arg CSI_IMAGE_TAG=<driver tag> -t mountpoint-s3-csi-driver/e2e-tests:local .
```
