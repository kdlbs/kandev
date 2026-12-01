const officialID = "kandev-plugin-oidc";
const officialRepo = `kdlbs/${officialID}`;
const stableTag = /^v(?:0|[1-9]\d*)\.(?:0|[1-9]\d*)\.(?:0|[1-9]\d*)$/;
const digestPattern = /^[a-f0-9]{64}$/;
const repoPattern = /^[A-Za-z0-9-]+\/[A-Za-z0-9_.-]+$/;

function isOfficial(spec) {
  return (
    spec.id === officialID ||
    (typeof spec.repo === "string" && spec.repo.toLowerCase() === officialRepo)
  );
}

export function requiresApprovedRelease(spec) {
  return (
    isOfficial(spec) ||
    Object.hasOwn(spec, "approved_release_tag") ||
    Object.hasOwn(spec, "approved_package_sha256")
  );
}

export function approvedRelease(spec) {
  if (!requiresApprovedRelease(spec)) return null;
  if (
    isOfficial(spec) &&
    (spec.id !== officialID || spec.repo !== officialRepo)
  ) {
    throw new Error(
      "official OIDC approval must use its exact ID and repository",
    );
  }
  if (
    (spec.kind && spec.kind !== "plugin") ||
    typeof spec.repo !== "string" ||
    !repoPattern.test(spec.repo) ||
    typeof spec.approved_release_tag !== "string" ||
    !stableTag.test(spec.approved_release_tag) ||
    typeof spec.approved_package_sha256 !== "string" ||
    !digestPattern.test(spec.approved_package_sha256)
  ) {
    throw new Error(
      "release approval requires an exact Stable tag and lowercase package digest",
    );
  }
  const tag = spec.approved_release_tag;
  const version = tag.slice(1);
  return {
    tag,
    version,
    digest: spec.approved_package_sha256,
    packageURL: `https://github.com/${spec.repo}/releases/download/${tag}/${spec.id}-${version}.tar.gz`,
  };
}

export function matchesApprovedRelease(record, pin) {
  return (
    record.approved_release_tag === pin.tag &&
    record.version === pin.version &&
    record.package_sha256 === pin.digest &&
    record.package_url === pin.packageURL
  );
}

export function admitsPinnedRelease(release, pin) {
  return (
    release?.tag_name === pin.tag &&
    release.immutable === true &&
    release.draft === false &&
    release.prerelease === false &&
    Number.isFinite(Date.parse(release.published_at))
  );
}

export class RegistryHTTPError extends Error {
  constructor(url, response) {
    super(`GET ${url} -> ${response.status}`);
    this.transient =
      response.status === 408 ||
      response.status === 429 ||
      response.status >= 500 ||
      (response.status === 403 &&
        (response.headers.get("x-ratelimit-remaining") === "0" ||
          response.headers.has("retry-after")));
  }
}

export function transientRegistryFailure(error) {
  return error instanceof RegistryHTTPError
    ? error.transient
    : error.name === "AbortError" ||
        (error instanceof TypeError && error.message === "fetch failed");
}
