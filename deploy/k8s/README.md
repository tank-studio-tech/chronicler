# Chronicler Kubernetes manifests

These manifests deploy the Chronicler API and worker components using the published
container image from the project registry.

## Quick start

Apply the manifests as-is:

```sh
kubectl apply -k deploy/k8s
```

## Set a specific version

Update the image tag in both deployment manifests before applying:

- `deploy/k8s/api-deployment.yaml`
- `deploy/k8s/worker-deployment.yaml`

Example of setting a specific release tag:

```yaml
image: ghcr.io/tank-studio-tech/chronicler:v0.1.0
```

Then apply the manifests:

```sh
kubectl apply -k deploy/k8s
```
