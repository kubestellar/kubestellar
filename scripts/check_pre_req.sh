#!/usr/bin/env bash

# Copyright 2024 The KubeStellar Authors.
#
# Licensed under the Apache License, Version 2.0 (the "License");
# you may not use this file except in compliance with the License.
# You may obtain a copy of the License at
#
#     http://www.apache.org/licenses/LICENSE-2.0
#
# Unless required by applicable law or agreed to in writing, software
# distributed under the License is distributed on an "AS IS" BASIS,
# WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
# See the License for the specific language governing permissions and
# limitations under the License.

DOC_VERSION="0-30-0"

set -e # exit on error

echoerr() {
    echo "$@" 1>&2;
}

is_installed() {
    # $1 == name
    # $2 == command name to search
    # $3 == command to get the version, unstructured
    # $4 == command to get the version for lexicographic comparison
    # $5 == help
    # $6 == min required version (empty string to use only $7 and $8)
    # (optional) $7 == another, numerically higher lexically lower, min version (covering case of roll from 9 to 10)
    # (optional) $8 == exclusive upper bound on version (required if $7 given)
    wantver="$6"
    addlver="$7"
    exclver="$8"
    if which $2 > /dev/null ; then
        if [ $# -gt 2 ]; then
            gotver=$(eval "$4" 2> /dev/null)
            echo -e "\033[0;32m\xE2\x9C\x94\033[0m $1 ($gotver)"
            echov "  version (unstructured): $(eval "$3" 2> /dev/null)"
            if [ -n "$wantver" ] && ! [[ "$gotver" < "$wantver" ]]; then : OK, easy case
            elif [ -n "$exclver" ] && [[ "$gotver" < "$exclver" ]] && ! [[ "$gotver" < "$addlver" ]]; then : OK, hard case
            else # failed, now report it reasonably
                if [ -z "$exclver" ]; then
                    echo -e "\033[0;31mX\033[0m  structured version '$gotver' is less than required minimum '$wantver'" >&2
                elif [ -z "$wantver" ]; then
                    echo -e "\033[0;31mX\033[0m  structured version '$gotver' is not between '$addlver' (inclusive) and '$exclver' (exclusive)" >&2
                else
                    echo -e "\033[0;31mX\033[0m  structured version '$gotver' is either less than '$wantver' or not between '$addlver' (inclusive) and '$exclver' (exclusive)" >&2
		fi
                exit 2
            fi
        else
            echo -e "\033[0;32m\xE2\x9C\x94\033[0m $1"
        fi
        echov "     path: $(which $2)"
    else
        echo -e "\033[0;31mX\033[0m $1"
        if [ $# -gt 3 ]; then
            if [ -n "$wantver" ]; then
                echov "  how to install: $5; get at least version $wantver"
            else
                echov "  how to install: $5; get a version at least $addlver and less than $exclver"
            fi
        fi
        if [ "$assert" == "true" ]; then
            exit 2
        fi
    fi
}

check_sysctl() {
    name="$1"
    minval="$2"
    # because the OS running this script might not be the Linux that runs the containers, use `docker run` to interrogate that Linux
    if report=$(docker run --rm busybox sysctl "$name"); then
        val=$(cut -d= -f2 <<<$report | awk '{ print $1 }')
        if [[ $val -ge "$minval" ]]; then
            echo -e "\033[0;32m\xE2\x9C\x94\033[0m $name is $val"
        else
            echo -e "\033[0;31mX\033[0m sysctl ${name} is only $val but must be at least $minval (see https://kind.sigs.k8s.io/docs/user/known-issues#pod-errors-due-to-too-many-open-files)" >&2
             echo -e "\033[0;31mX\033[0m sysctl ${name} is only $val but must be at least $minval (see https://docs-${DOC_VERSION}--kubestellar-docs.netlify.app/docs/user-guide/usage/known-issues/kind-host-configuration)" >&2
            [ "$assert" == "true" ] && exit 4
        fi
    else
        echo -e "\033[0;31mX\033[0m Failed to extract sysctl ${name}" >&2
        [ "$assert" == "true" ] &&  exit 3
    fi
}

is_installed_argo() {
    is_installed 'ArgoCD CLI' \
        'argocd' \
        'argocd version --short --client' \
        'argocd version --short --client -o json | jq -r .client.argocd' \
        'https://argo-cd.readthedocs.io/en/stable/cli_installation/' \
        v2
}

is_installed_brew() {
    is_installed 'Home Brew' \
        'brew' \
        'brew --version' \
        'brew --version | grep "^Homebrew "' \
        '/bin/bash -c "$(curl -fsSL https://raw.githubusercontent.com/Homebrew/install/HEAD/install.sh)"' \
        'Homebrew 4'
}

is_installed_docker() {
    is_installed 'Docker' \
        'docker' \
        'docker --version' \
        'docker --version' \
        'https://docs.docker.com/engine/install/' \
        'Docker version 20'
}

GO_MIN_VERSION="1.26" # keep in sync with go.mod (go 1.26.12); this script must stay self-contained for curl-to-bash use

version_lt() {
    # returns 0 iff dotted-numeric $1 is less than $2; handles 1.9 vs 1.26 and missing components
    local IFS=.
    local -a a b
    a=($1)
    b=($2)
    local i x y
    i=0
    while [ "$i" -lt "${#b[@]}" ]; do
        x=$((10#${a[i]:-0}))
        y=$((10#${b[i]:-0}))
        if [ "$x" -lt "$y" ]; then return 0; fi
        if [ "$x" -gt "$y" ]; then return 1; fi
        i=$((i+1))
    done
    return 1
}

bare_dotted_version() {
    # $1 = raw version line, $2 = field number holding the version token
    echo "$1" | awk -v f="$2" '{print $f}' | sed -E 's/^(go|v)//; s/[^0-9.].*//'
}

is_installed_go() {
    if ! which go > /dev/null; then
        echo -e "\033[0;31mX\033[0m Go"
        echov "  how to install: https://go.dev/doc/install; get at least version $GO_MIN_VERSION"
        if [ "$assert" == "true" ]; then exit 2; fi
        return 0
    fi
    local raw bare
    raw=$(go version 2>/dev/null)
    bare=$(bare_dotted_version "$raw" 3)
    if [ "$bare" == "" ]; then bare=$(bare_dotted_version "$raw" 4); fi
    echo -e "\033[0;32m\xE2\x9C\x94\033[0m Go ($raw)"
    if version_lt "$bare" "$GO_MIN_VERSION"; then
        echo -e "\033[0;31mX\033[0m  structured version '$bare' is less than required minimum '$GO_MIN_VERSION'" >&2
        exit 2
    fi
    echov "     path: $(which go)"
}

is_installed_ginkgo() {
    is_installed 'Ginkgo' \
        'ginkgo' \
        'ginkgo version' \
        'ginkgo version' \
        'go install github.com/onsi/ginkgo/v2/ginkgo@v2.22.2' \
        'Ginkgo Version 2.0'
}

is_installed_helm() {
    local log
    is_installed 'Helm' \
        'helm' \
        'helm version' \
        'helm version --template={{.Version}}' \
        'https://helm.sh/docs/intro/install/' \
        'v3'
    if log=$(helm show chart oci://ghcr.io/kubestellar/kubestellar/core-chart 2>&1)
    then echo -e "\033[0;32m\xE2\x9C\x94\033[0m helm can fetch public charts"
    else
        echo "$log" >&2
        echo >&2
        echo -e "\033[0;31mX\033[0m helm can not fetch public charts!" >&2
        [ "$assert" == "true" ] && exit 5
    fi
    
}

is_installed_jq() {
    is_installed 'jq' \
        'jq' \
        'jq --version' \
        'jq --version' \
        'https://jqlang.github.io/jq/download/' \
        'jq-1.5'
}

is_installed_kcp() {
    is_installed 'kcp' \
        'kcp' \
        'kcp version' \
        'echo dontcare' \
        'https://docs.kcp.io/kcp/main/' \
        'dontcare'
}

KFLEX_MIN_VERSION="0.9.8" # keep in sync with kubeflex-operator pin in core-chart/Chart.yaml

is_installed_kflex() {
    if ! which kflex > /dev/null; then
        echo -e "\033[0;31mX\033[0m KubeFlex"
        echov "  how to install: https://github.com/kubestellar/kubeflex; get at least version $KFLEX_MIN_VERSION"
        if [ "$assert" == "true" ]; then exit 2; fi
        return 0
    fi
    local raw bare
    raw=$(kflex version 2>/dev/null | grep "^Kubeflex version:")
    bare=$(bare_dotted_version "$raw" 3)
    echo -e "\033[0;32m\xE2\x9C\x94\033[0m KubeFlex ($raw)"
    if version_lt "$bare" "$KFLEX_MIN_VERSION"; then
        echo -e "\033[0;31mX\033[0m  structured version '$bare' is less than required minimum '$KFLEX_MIN_VERSION'" >&2
        exit 2
    fi
    echov "     path: $(which kflex)"
}

is_installed_kind() {
    is_installed 'Kind' \
        'kind' \
        'kind version' \
        'kind version' \
        'https://kind.sigs.k8s.io/docs/user/quick-start/#installation' \
        'kind v0.20'
    check_sysctl fs.inotify.max_user_watches 524288
    check_sysctl fs.inotify.max_user_instances 512
}

is_installed_k3d() {
    is_installed 'k3d' \
        'k3d' \
        'k3d --version' \
        'k3d --version' \
        'https://k3d.io/#installation' \
        'k3d version v5.7.4'
}

is_installed_ko() {
    is_installed 'KO' \
        'ko' \
        'ko version' \
        'ko version' \
        'https://ko.build/install/' \
        '0.15'
}

is_installed_kubectl() {
    is_installed 'kubectl' \
        'kubectl' \
        'kubectl version --client | head -1' \
        "kubectl version --client -o json 2> /dev/null | grep gitVersion | cut '-d\"' -f4" \
        'https://kubernetes.io/docs/tasks/tools/install-kubectl-linux/' \
        v1.29
}

is_installed_make() {
    is_installed 'GNU Make' \
        'make' \
        'make --version | head -1' \
        'make --version | grep "^GNU Make "' \
        'sudo apt-get install make or brew install make or install XCode Command Line Tools' \
        'GNU Make 3.5'
}

# Before 1.3.0, `clusteradm version` reports an empty client version for a
# `go install` build (open-cluster-management-io/clusteradm#537). Prefer the
# module version from the binary's Go build info, which also skips the server
# request `clusteradm version` makes (slow when no cluster is reachable), and
# fall back to `clusteradm version` for builds without one, such as releases.
clusteradm_version() {
    local ver=""
    if which go > /dev/null; then
        ver=$(go version -m "$(which clusteradm)" 2> /dev/null | awk '$1 == "mod" { print $3 }')
    fi
    case "$ver" in
        (v*) echo ":$ver";;
        (*) clusteradm version 2> /dev/null | grep ^client | awk '{ print $3 }';;
    esac
}

is_installed_ocm() {
    is_installed 'OCM CLI' \
        'clusteradm' \
        'clusteradm version 2> /dev/null | grep ^client' \
        clusteradm_version \
        'bash <(curl -L https://raw.githubusercontent.com/open-cluster-management-io/clusteradm/refs/tags/v1.0.0/install.sh) 1.0.0' \
        "" \
        :v1.0 \
        :v1.1
}

is_installed_yq() {
    is_installed 'yq' \
        'yq' \
        'yq --version' \
        "yq --version | sed 's/.*\(version .*\)$/\1/'" \
        'brew install yq or snap install yq' \
        'version v4'
}


# Global constants
PROGRAMS="@(argo|brew|docker|go|helm|jq|kflex|kind|ko|kubectl|make|ocm|yq|k3d|ginkgo)"

# Global parameters
assert="false"  # true => exit on missing program
list="false"    # true => display the list of programs and exit
verbose="false" # true => display verbose information about the programs: version, path, install info
programs=()

# Parse command line arguments
shopt -s extglob
while (( $# > 0 )); do
    case "$1" in
    (--assert|-A)
        assert="true";;
    (--list|-L)
        list="true";;
    (--verbose|-V)
        verbose="true";;
    (-X)
        set -x;;
    (--help|-help|-h)
        echo "Usage: $0 [-A|--assert] [-L|--list] [-V|--verbose] [-X] [program1] [program2] ..."
        exit 0;;
    ($PROGRAMS)
        programs+=("$1");;
    (-*)
        echoerr "$0: unknown flag \"$1\""
        exit 1;;
    (*)
        echoerr "$0: unknown positional argument \"$1\""
        exit 1;;
    esac
    shift
done

# Define the echov function based on verbosity
if [ "$verbose" == "true" ]; then
    echov() { echo "$@" ; }
else
    echov() { :; }
fi

# Display the list of programs, if requested
if [ "$list" == "true" ]; then
    IFS='@|()' read -r -a programs <<< "$(echo "$PROGRAMS" | sed -e "s/^@(//" -e "s/)//")"
    echo "${programs[@]}"
    exit 0
fi

if [ ${#programs[@]} -eq 0 ]; then
    echo "Checking pre-requisites for using KubeStellar:"
    is_installed_docker
    is_installed_kubectl
    is_installed_kflex
    is_installed_ocm
    is_installed_helm
    echo "Checking additional pre-requisites for running the examples:"
    is_installed_kind
    is_installed_k3d
    is_installed_argo
    echo "Checking pre-requisites for building KubeStellar:"
    is_installed_make
    is_installed_go
    is_installed_ko
else
    echov "Checking pre-requisites for KubeStellar:"
    for p in ${programs[@]} ; do
        eval "is_installed_$p"
    done
fi
