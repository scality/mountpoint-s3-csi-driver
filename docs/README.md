# Scality Container Storage Interface Driver for S3 Documentation

The Scality Container Storage Interface (CSI) Driver for S3 allows Kubernetes applications to access Scality S3 objects through a file system interface.
This driver is a fork of the [Mountpoint for Amazon S3 CSI Driver](https://github.com/awslabs/mountpoint-s3-csi-driver).
It has been engineered and optimized specifically for use with Scality S3-compatible storage solutions.

Scality CSI driver presents an S3 bucket as a storage volume accessible by containers in Kubernetes clusters using [Mountpoint for Amazon S3](https://github.com/awslabs/mountpoint-s3).
It implements the [CSI specification](https://github.com/container-storage-interface/spec/blob/master/spec.md) for container orchestrators to manage storage volumes.

---

## Key Features

- **Static Provisioning**: Integrate existing S3 buckets as persistent storage in Kubernetes.
- **Dynamic provisioning**: Create S3 buckets with dynamic provisioning and integrate new S3 buckets as persistent storage in Kubernetes.
- **Familiar File Access**: Access S3 objects as files and directories, simplifying application integration.
- **Customizable Mounts**: Fine-tune volume mounts with a variety of supported options for performance and behavior.
- **Scality Integration**: Optimized for Scality S3 storage solutions like [Scality RING](https://www.scality.com/ring/).

---

## Documentation Overview

| Topic | Description | Documentation |
|-------|-------------|---------------|
| **Driver Deployment** | | |
| Prerequisites | Kubernetes cluster, RING storage, credentials, and network requirements before installation | [Prerequisites](driver-deployment/prerequisites.md) |
| Quick Start | Three commands to install the driver and mount a test bucket | [Quick Start Guide](driver-deployment/quick-start.md) |
| Installation Guide | Step‑by‑step Helm install with custom values, upgrades, and rollbacks | [Installation Guide](driver-deployment/installation-guide.md) |
| Uninstallation | Safely remove driver pods, CRDs, and secrets from the cluster | [Uninstallation Guide](driver-deployment/uninstallation.md) |

## Container Images

Container images for the Scality CSI Driver for S3 are hosted on GHCR:

| Driver Version | Image URL                                                                 |
|---------------|----------------------------------------------------------------------------|
| 2.2.1         | `ghcr.io/scality/mountpoint-s3-csi-driver:2.2.1`                           |

Review [release notes](release-notes.md) for overview of changes and the [releases page](https://github.com/scality/mountpoint-s3-csi-driver/releases) for complete changelog details.

??? note "Previous Images"
    | Driver Version | Image URL                                                                 |
    |---------------|----------------------------------------------------------------------------|
    | 2.2.0         | `ghcr.io/scality/mountpoint-s3-csi-driver:2.2.0`                           |
    | 2.1.1         | `ghcr.io/scality/mountpoint-s3-csi-driver:2.1.1`                           |
    | 2.1.0         | `ghcr.io/scality/mountpoint-s3-csi-driver:2.1.0`                           |
    | 2.0.1         | `ghcr.io/scality/mountpoint-s3-csi-driver:2.0.1`                           |
    | 2.0.0         | `ghcr.io/scality/mountpoint-s3-csi-driver:2.0.0`                           |
    | 1.2.0         | `ghcr.io/scality/mountpoint-s3-csi-driver:1.2.0`                           |
    | 1.1.1         | `ghcr.io/scality/mountpoint-s3-csi-driver:1.1.1`                           |
    | 1.1.0         | `ghcr.io/scality/mountpoint-s3-csi-driver:1.1.0`                           |
    | 1.0.1         | `ghcr.io/scality/mountpoint-s3-csi-driver:1.0.1`                           |
    | 1.0.0         | `ghcr.io/scality/mountpoint-s3-csi-driver:1.0.0`                           |

## Support and Community

For issues follow the [Troubleshooting Guide](troubleshooting.md) or contact [Scality Support](https://support.scality.com/)
