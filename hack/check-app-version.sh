#!/usr/bin/env bash
# Each chart's appVersion must equal the appVersion of the upstream archive
# it vendors. The release workflow leaves appVersion alone for a chart that
# packages software we do not build, so this is the only thing keeping it
# honest when renovate moves the dependency.
#
# One exception: a chart whose values.yaml sets the upstream's
# `global.image.tag`, to ship a patch release no upstream chart carries yet.
# Then appVersion must equal that tag, and the tag must be NEWER than the
# vendored appVersion: once the upstream catches up, the override is removed,
# so it can never hold an install back.
set -euo pipefail

root="$(cd "$(dirname "$0")/.." && pwd)"
fail=0

for chart_dir in "$root"/charts/*/; do
  chart="$(basename "$chart_dir")"
  # A chart with no vendored upstream (cd-delivery) records no upstream
  # release in appVersion; nor does one that only packages its siblings
  # (cd-company, cd-project), which has no appVersion to hold.
  ls "$chart_dir"charts/*.tgz >/dev/null 2>&1 || continue
  want="$(yq '.appVersion' "$chart_dir/Chart.yaml")"
  if [ "$want" = null ]; then
    for archive in "$chart_dir"charts/*.tgz; do
      top="$(tar -tzf "$archive" | sed -n 1p | cut -d/ -f1)"
      if [ "$(tar -xzOf "$archive" "$top/Chart.yaml" | yq '.appVersion')" != null ]; then
        echo "$chart: no appVersion, but the vendored $top records an upstream release" >&2
        fail=1
      fi
    done
    continue
  fi
  archive="$(ls "$chart_dir"charts/*.tgz)"
  # The archive's own top-level Chart.yaml, not a subchart's (argo-cd
  # vendors redis-ha, which has an appVersion of its own).
  top="$(tar -tzf "$archive" | sed -n 1p | cut -d/ -f1)"
  have="$(tar -xzOf "$archive" "$top/Chart.yaml" | yq '.appVersion')"
  # The wrapper's key for the upstream is the archive's chart name.
  override="$(KEY="$top" yq '.[strenv(KEY)].global.image.tag' "$chart_dir/values.yaml")"
  if [ "$override" != null ]; then
    if [ "$want" != "$override" ]; then
      echo "$chart: appVersion is $want but values.yaml sets the image tag $override" >&2
      fail=1
    fi
    if [ "$override" = "$have" ] ||
         [ "$(printf '%s\n%s\n' "$have" "$override" | sort -V | tail -n 1)" != "$override" ]; then
      echo "$chart: the image tag $override in values.yaml is not newer than the vendored upstream's $have — remove it and set appVersion to $have" >&2
      fail=1
    fi
  elif [ "$want" != "$have" ]; then
    echo "$chart: appVersion is $want but the vendored upstream says $have" >&2
    fail=1
  fi
done

[ "$fail" = 0 ] && echo "appVersion matches what every chart installs"
exit $fail
