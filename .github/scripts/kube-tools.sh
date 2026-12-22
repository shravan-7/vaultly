#!/bin/sh
# Installs the tools the Helm chart is tested and released with: CI, the
# release workflow and `make ci` use this. The repository allows few
# third-party actions, and those that install these aren't among them.
#
#   kube-tools.sh DIR [helm]     helm, kind and kubectl into DIR; or helm only
#
# Go checks helm and kind against its checksum database, and kubectl is checked
# against its published checksum. Needs Go, curl and openssl.
set -eu

helm=v4.3.3
kind=v0.33.0
kubectl=v1.37.0

dir=${1:?usage: kube-tools.sh DIR [helm]}
mkdir -p "$dir"
dir=$(CDPATH='' cd -- "$dir" && pwd)
GOBIN=$dir go install "helm.sh/helm/v4/cmd/helm@$helm"
[ "${2:-}" != helm ] || exit 0
GOBIN=$dir go install "sigs.k8s.io/kind@$kind"

if [ ! -x "$dir/kubectl-$kubectl" ]; then
	url="https://dl.k8s.io/release/$kubectl/bin/$(go env GOOS)/$(go env GOARCH)/kubectl"
	curl -fsSL -o "$dir/kubectl.new" "$url"
	want=$(curl -fsSL "$url.sha256")
	got=$(openssl dgst -sha256 -r "$dir/kubectl.new" | cut -d' ' -f1)
	[ "$got" = "$want" ] || {
		echo "kube-tools: kubectl's checksum is $got, not $want" >&2
		exit 1
	}
	chmod +x "$dir/kubectl.new"
	mv "$dir/kubectl.new" "$dir/kubectl-$kubectl"
fi
ln -sf "kubectl-$kubectl" "$dir/kubectl"
