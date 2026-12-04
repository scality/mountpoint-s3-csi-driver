# syntax=docker/dockerfile:1
#
# E2E test image: runs the driver's own e2e suite (`mage e2e:all`) against any
# Kubernetes cluster and S3 endpoint, so other CI systems reuse the same test code.
#
# Build from the repository root:
#   docker build -f tests/e2e/Dockerfile --build-arg CSI_IMAGE_TAG=<driver tag> -t <image> .
#
# No OS package manager is used: tools come from `go install`, a pinned upstream
# image and checksum-verified release tarballs.

ARG GO_IMAGE=docker.io/library/golang:1.25.0-trixie
ARG KUBECTL_IMAGE=registry.k8s.io/kubectl:v1.32.13@sha256:fbfd671cd51f0be98174170f2000cbb97d2788e2270bc1697323d401558307e1
ARG HELM_VERSION=v3.22.1
ARG TARGETARCH

FROM ${KUBECTL_IMAGE} AS kubectl

FROM scratch AS helm-amd64
ARG HELM_VERSION
ADD --checksum=sha256:896cf63684a42a723d61c980369d6e588330927deb13676ca0d85006dd6da0ea \
    https://get.helm.sh/helm-${HELM_VERSION}-linux-amd64.tar.gz /helm.tar.gz

FROM scratch AS helm-arm64
ARG HELM_VERSION
ADD --checksum=sha256:4c29e286b279d170fa048ddfc3e4e83dcd069ca9c52102766ba672d7149e694d \
    https://get.helm.sh/helm-${HELM_VERSION}-linux-arm64.tar.gz /helm.tar.gz

FROM helm-${TARGETARCH} AS helm

FROM ${GO_IMAGE}
ARG TARGETARCH
ARG MAGE_VERSION=v1.17.2
ARG GINKGO_VERSION=v2.25.2

COPY --from=kubectl /bin/kubectl /usr/local/bin/kubectl
RUN --mount=type=bind,from=helm,target=/tmp/helm \
    tar -xzf /tmp/helm/helm.tar.gz -C /usr/local/bin --strip-components=1 "linux-${TARGETARCH}/helm"

RUN GOBIN=/usr/local/bin go install "github.com/magefile/mage@${MAGE_VERSION}" && \
    GOBIN=/usr/local/bin go install "github.com/onsi/ginkgo/v2/ginkgo@${GINKGO_VERSION}"

WORKDIR /workspace

# Warm the module cache for the e2e module. The root module only provides the
# magefile dependencies, which `mage -compile` below downloads (a full
# `go mod download` of the root module would add the driver's dependencies).
COPY go.mod go.sum ./
COPY tests/e2e/go.mod tests/e2e/go.sum tests/e2e/
RUN cd tests/e2e && go mod download

# Only what `mage e2e:*` needs: Mage targets, the Helm chart and the e2e tests.
COPY magefiles magefiles
COPY charts charts
COPY tests/e2e tests/e2e

# Warm the module and build caches: compile the magefile (`mage -l` does not
# compile) and the e2e test packages, so Mage's and ginkgo's compiles at run
# time are fast and need no network.
RUN mage -compile /tmp/mage-bin && \
    rm -f /tmp/mage-bin && \
    cd tests/e2e && \
    go vet ./... && \
    go test -c -o /tmp/e2e-bin/ ./... && \
    rm -rf /tmp/e2e-bin

# Run time: no toolchain download, no module download.
ENV GOTOOLCHAIN=local \
    GOPROXY=off

# The image installs the driver version it was built for.
ARG CSI_IMAGE_REPOSITORY=ghcr.io/scality/mountpoint-s3-csi-driver
ARG CSI_IMAGE_TAG
ENV CSI_IMAGE_REPOSITORY=${CSI_IMAGE_REPOSITORY} \
    CSI_IMAGE_TAG=${CSI_IMAGE_TAG}

ARG VCS_REF=unknown
LABEL org.opencontainers.image.title="mountpoint-s3-csi-driver/e2e-tests" \
      org.opencontainers.image.description="E2E tests for the Scality CSI Driver for S3 (mage e2e:all)" \
      org.opencontainers.image.source="https://github.com/scality/mountpoint-s3-csi-driver" \
      org.opencontainers.image.revision="${VCS_REF}" \
      org.opencontainers.image.licenses="Apache-2.0"

ENTRYPOINT ["mage"]
CMD ["e2e:all"]
