#!/usr/bin/env python3
"""Validate the pinned OIDC producer transfer and emit its unchanged package archive."""

from __future__ import annotations

import argparse
import hashlib
import io
import json
import os
import re
import stat
import sys
import tarfile
import tempfile
import zipfile
from pathlib import Path, PurePosixPath
from typing import Any


HEAD = "962baba320395468081bd4311f520992945a3657"
BASE = "155bcd3e0d5e898e328c1c4e3c11d051410b0d90"
REPOSITORY = "kdlbs/kandev-plugin-oidc"
REPOSITORY_ID = 1503499339
RUN_ID = 51304292859
RUN_ATTEMPT = 1
JOB_ID = 158486916277
ARCHIVE_ARTIFACT_ID = 17651076530
EVIDENCE_ARTIFACT_ID = 17651186404
ARCHIVE_NAME = "kandev-plugin-oidc-validation.tar.gz"
ARCHIVE_SHA256 = "6f5b27262014c6d271dbec9eb4f67501ead2ea362424acc4e9bdefaa7cda84b1"
ARCHIVE_BYTES = 30_950_541
ARCHIVE_UNCOMPRESSED_BYTES = 86_868_674
EVIDENCE_SHA256 = "3446f974652ccb5819b3b1c155a84f235a469ffbe262d60b3db996ab3fbfb5f8"
MAX_COMPRESSED_BYTES = 50 * 1024 * 1024
MAX_UNCOMPRESSED_BYTES = 200 * 1024 * 1024
SDK_RECORD_SHA256 = "f675a9e47d8cdb6797bbe226b06416e4119d1cd8aaeaf5ab498a6f09d259701d"
LICENSE_SHA256 = "0d0caa55f91212b3944ce75243dc580dfe0b8f03c81c734903fc67ff28f56b99"
MANIFEST_SHA256 = "581a6ccd236fe477d9c0b9a86c84ad860f344faa12401b2c15511803e48ed73c"
EXPECTED_TREE_DIGEST = "sha256:b0cd6f053486344ac7f346bfbe36416ae931a06d5855e7a99948679009480e64"

INPUT_FILES = frozenset(
    {
        "run.json",
        "job.json",
        f"{ARCHIVE_ARTIFACT_ID}.json",
        f"{EVIDENCE_ARTIFACT_ID}.json",
        f"{ARCHIVE_ARTIFACT_ID}.zip",
        f"{EVIDENCE_ARTIFACT_ID}.zip",
    }
)
ARTIFACT_METADATA = {
    ARCHIVE_ARTIFACT_ID: {
        "name": f"oidc-development-validation-{HEAD}",
        "size": 30_807_625,
        "zip_sha256": "8ce6371b068486b3ac94bb43da856d846565b0b5ca9e4b5787480ef6966de801",
    },
    EVIDENCE_ARTIFACT_ID: {
        "name": f"oidc-development-evidence-{HEAD}",
        "size": 7_716,
        "zip_sha256": "18a6e8d0891054643b388a49d1a76e748a1149fe53767c5b4fceefdf0a1ae7c1",
    },
}
EVIDENCE_MEMBERS = frozenset(
    {
        "archive.sha256",
        "evidence.json",
        "archive.metrics.json",
        "archive.name",
        "evidence.sha256",
        "license.sha256",
        "negative-invalid-action.json",
        "negative-malformed-package-pass.json",
        "no-match.json",
        "node-tests.txt",
        "package-verifier.json",
        "protocol.json",
        "race.txt",
        "sdk-record.sha256",
    }
)
PACKAGE_FILES = {
    "LICENSE": (LICENSE_SHA256, 0o644),
    "checksums.txt": ("f75ef37668a0729a2ebd2d0edb22509429f198efe7b5cfd308847004db727553", 0o644),
    "manifest.yaml": (MANIFEST_SHA256, 0o644),
    "server/plugin-darwin-amd64": ("1a328456549d2b7503bc3ea035746c01697e24fe20ab6a6a0a0ab2c835ee0c4d", 0o755),
    "server/plugin-darwin-arm64": ("9728bbe30e3f688e0711c560436c65af3307fd5f4420d0c1edea63c56314bf7a", 0o755),
    "server/plugin-linux-amd64": ("0cf8e3ccf1dd9268a9d8fb9324cc7b4b90c62925d97c618108d7246d55e377dd", 0o755),
    "server/plugin-linux-arm64": ("cfd8917b64ff4a2b6607ce39534c740108948aeb569e785bbdf251bbfcd65891", 0o755),
    "server/plugin-windows-amd64.exe": ("fa82736b980d4ff1a293b5e2dea33e8d3554c979b893bf2c4e3e390811fa333c", 0o755),
}
SANITIZED_EVIDENCE_SHA256 = {
    "protocol.json": "e1badf07cae8fe09ed771bf0ebcd2c7d540d48adc2b0b2887177c1f60cb62ed1",
    "no-match.json": "96455a1529b40813efe40406d09990ed597a4662e48d2d8bb2583cada441a911",
    "negative-malformed-package-pass.json": "c9ee4f06fe60029980babd2fcf16c97b44d87be9cf2b431bad3fc9cc71ea47ed",
    "negative-invalid-action.json": "8faacbdbcaf173f220b0bb9f29e45e641b489d902429c89115e525eb8d3dd9cc",
    "package-verifier.json": "bbac7a8f018c1dabff5d724438bc4b91437cbc713d6733eb2e5fef1219fc6e2d",
    "archive.sha256": "54c27455876feb56b32113c62e8bede84d2eedf85034402c9b0352bbb30c6201",
    "archive.name": "9a382d117b3e21c74c02367d534174ca23e55e0daf407c256aee7dbe745e5e17",
    "archive.metrics.json": "aef389bda539393f760df114ffbf87f29234b14c76e2a4e15d90eb691da12bb0",
    "license.sha256": "4639b12dc4fc1b0edfe1fe889d660cb187557a866c14c3cae824994fcfab511e",
    "sdk-record.sha256": "e7616a1e936c762d85a64047e180cbf25fcb74e69e7cf83925219ebd70e6434e",
    "race.txt": "2700165975f68815c97d605c56eca8e90d497ade1264b6282401d13fee99ac27",
    "node-tests.txt": "2700165975f68815c97d605c56eca8e90d497ade1264b6282401d13fee99ac27",
}
PROTOCOL_GROUPS = (
    ("authorization_request", ()),
    ("key_rotation", ()),
    ("invalid_binding", ()),
    ("stale_revision", ()),
    ("invalid_config", ("issuer", "client_id", "secret")),
    ("invalid_extra_scopes", ("characters", "count", "token_length", "input_size", "offline_access")),
    ("invalid_token", ("issuer", "audience", "authorized_party", "signature", "time", "nonce")),
    ("unavailable", ()),
    ("cancelled", ()),
    ("concurrent_finish", ()),
    ("complete_nonempty", ()),
    ("complete_empty", ()),
    ("absent_groups", ()),
    ("malformed_groups", ()),
    ("uncertain_groups", ("unconfirmed_coverage", "hasgroups", "distributed_claim", "continuation", "malformed_metadata")),
    ("over_limit", ("group_count", "group_bytes", "response_bytes")),
    ("source_mismatch", ()),
    ("userinfo_subject_mismatch", ()),
    ("userinfo_unapproved_endpoint", ()),
    ("userinfo_identity", ()),
    ("userinfo_conflict", ()),
    ("userinfo_domain_case", ()),
    ("userinfo_partial_pair", ()),
    ("replay", ()),
    ("restart", ()),
    ("redaction", ()),
)


def sha256(data: bytes) -> str:
    return hashlib.sha256(data).hexdigest()


def _read_regular_file(path: Path, limit: int) -> bytes:
    flags = os.O_RDONLY | getattr(os, "O_NOFOLLOW", 0)
    try:
        fd = os.open(path, flags)
    except OSError as error:
        raise ValueError(f"cannot open regular input {path.name}: {error.strerror}") from error
    try:
        info = os.fstat(fd)
        if not stat.S_ISREG(info.st_mode):
            raise ValueError(f"input is not a regular file: {path.name}")
        if info.st_size > limit:
            raise ValueError(f"input exceeds bounded size: {path.name}")
        chunks: list[bytes] = []
        remaining = limit + 1
        while remaining:
            chunk = os.read(fd, min(1024 * 1024, remaining))
            if not chunk:
                break
            chunks.append(chunk)
            remaining -= len(chunk)
        data = b"".join(chunks)
        if len(data) > limit:
            raise ValueError(f"input exceeds bounded size: {path.name}")
        return data
    finally:
        os.close(fd)


def _json_record(data: bytes, label: str) -> dict[str, Any]:
    try:
        value = json.loads(data)
    except (UnicodeDecodeError, json.JSONDecodeError) as error:
        raise ValueError(f"{label}: invalid JSON record") from error
    if not isinstance(value, dict):
        raise ValueError(f"{label}: JSON record must be an object")
    return value


def _check_path(name: str, label: str) -> None:
    path = PurePosixPath(name)
    if path.is_absolute() or not name or any(part in ("", ".", "..") for part in path.parts):
        raise ValueError(f"{label}: unsafe archive path {name!r}")
    if "\\" in name or name.startswith("/"):
        raise ValueError(f"{label}: unsafe archive path {name!r}")


def _zip_members(data: bytes, expected: frozenset[str], label: str, total_limit: int) -> dict[str, bytes]:
    try:
        archive = zipfile.ZipFile(io.BytesIO(data))
    except (OSError, zipfile.BadZipFile) as error:
        raise ValueError(f"{label}: invalid ZIP") from error
    with archive:
        infos = archive.infolist()
        names = [info.filename for info in infos]
        if len(names) != len(set(names)):
            raise ValueError(f"{label}: duplicate ZIP member")
        if set(names) != set(expected):
            raise ValueError(f"{label}: ZIP member inventory mismatch")
        total_size = 0
        for info in infos:
            _check_path(info.filename, label)
            unix_mode = info.external_attr >> 16
            file_type = stat.S_IFMT(unix_mode)
            if info.is_dir() or (file_type and not stat.S_ISREG(unix_mode)):
                raise ValueError(f"{label}: ZIP member is not a regular file: {info.filename}")
            if info.flag_bits & 0x1:
                raise ValueError(f"{label}: encrypted ZIP member: {info.filename}")
            if info.file_size < 0 or info.file_size > total_limit:
                raise ValueError(f"{label}: ZIP member exceeds size limit: {info.filename}")
            total_size += info.file_size
            if total_size > total_limit:
                raise ValueError(f"{label}: ZIP uncompressed size exceeds limit")
        result: dict[str, bytes] = {}
        for info in infos:
            try:
                with archive.open(info, "r") as stream:
                    chunks: list[bytes] = []
                    remaining = info.file_size + 1
                    while remaining:
                        chunk = stream.read(min(1024 * 1024, remaining))
                        if not chunk:
                            break
                        chunks.append(chunk)
                        remaining -= len(chunk)
                    content = b"".join(chunks)
            except (OSError, RuntimeError, zipfile.BadZipFile) as error:
                raise ValueError(f"{label}: cannot read ZIP member {info.filename}") from error
            if len(content) != info.file_size:
                raise ValueError(f"{label}: ZIP member size mismatch: {info.filename}")
            result[info.filename] = content
        return result


def _required_protocol_names() -> list[str]:
    names = ["TestOIDCExchange"]
    for parent, children in PROTOCOL_GROUPS:
        names.append(f"TestOIDCExchange/{parent}")
        names.extend(f"TestOIDCExchange/{parent}/{child}" for child in children)
    return names


def _expect_json_value(record: dict[str, Any], key: str, expected: Any, label: str) -> None:
    if record.get(key) != expected:
        raise ValueError(f"{label}: {key} mismatch")


def _check_protocol_report(report: dict[str, Any], label: str, positive: bool = True) -> None:
    expected_names = _required_protocol_names()
    if report.get("schema") != 1 or report.get("commit") != HEAD:
        raise ValueError(f"{label}: protocol identity mismatch")
    if report.get("package") != "kandev-plugin-oidc/server" or report.get("sdk") != "pluginsdk/v0.10.0":
        raise ValueError(f"{label}: package or SDK mismatch")
    if positive:
        required = report.get("required")
        if (
            not isinstance(required, list)
            or any(not isinstance(name, str) for name in required)
            or len(required) != len(set(required))
            or set(required) != set(expected_names)
        ):
            raise ValueError("protocol report required tests mismatch")
        if report.get("ok") is not True or report.get("errors") != []:
            raise ValueError("protocol report did not pass")
        observed = report.get("observed")
        if not isinstance(observed, dict) or observed.get("package") != {"run": 0, "pass": 1, "fail": 0, "skip": 0}:
            raise ValueError("protocol report package result mismatch")
        tests = observed.get("tests")
        if not isinstance(tests, dict) or set(tests) != set(expected_names):
            raise ValueError("protocol report observed test set mismatch")
        for name, result in tests.items():
            if result != {"run": 1, "terminals": {"pass": 1, "fail": 0, "skip": 0}, "terminal": "pass"}:
                raise ValueError(f"protocol report test result mismatch: {name}")
    else:
        if report.get("ok") is not False or not isinstance(report.get("errors"), list):
            raise ValueError(f"{label}: negative control shape mismatch")


def _check_negative_protocol_report(report: dict[str, Any], label: str, expected_errors: list[str]) -> None:
    _check_protocol_report(report, label, positive=False)
    if report.get("errors") != expected_errors:
        raise ValueError(f"{label}: expected negative outcome mismatch")


def _check_evidence_archive(data: bytes) -> None:
    members = _zip_members(data, EVIDENCE_MEMBERS, "evidence archive", 2 * 1024 * 1024)
    evidence_bytes = members["evidence.json"]
    if sha256(evidence_bytes) != EVIDENCE_SHA256:
        raise ValueError("evidence JSON digest mismatch")
    evidence = _json_record(evidence_bytes, "evidence.json")
    _expect_json_value(evidence, "schema", 1, "evidence")
    _expect_json_value(evidence, "kind", "validation-only-public-sdk", "evidence")
    _expect_json_value(evidence, "repository", REPOSITORY, "evidence")
    _expect_json_value(evidence, "plugin_sha", HEAD, "evidence")
    _expect_json_value(evidence, "gowork", "off", "evidence")
    _expect_json_value(evidence, "tooling_ref", "2414ef406edbf9efdad0f32394a96f1385e61e52", "evidence")
    _expect_json_value(evidence, "tooling_pluginsdk_tree", "1210d553e62977f38a6c7df9581153273931c180", "evidence")
    sdk = evidence.get("sdk")
    if sdk != {
        "module": "github.com/kdlbs/kandev/pluginsdk",
        "identity": "pluginsdk/v0.10.0",
        "version": "v0.10.0",
        "host_release": "0.110.0",
        "min_kandev_version": "0.110.0",
        "record_digest": SDK_RECORD_SHA256,
    }:
        raise ValueError("evidence SDK identity mismatch")
    archive_record = evidence.get("archive")
    expected_archive_record = {
        "name": ARCHIVE_NAME,
        "sha256": ARCHIVE_SHA256,
        "compressed_bytes": ARCHIVE_BYTES,
        "uncompressed_payload_bytes": ARCHIVE_UNCOMPRESSED_BYTES,
        "largest_regular_file_bytes": 18_046_464,
        "regular_file_count": 8,
        "license_notice": {"path": "LICENSE", "sha256": LICENSE_SHA256},
        "release_size_limits": {
            "promotion_client_max_bytes": MAX_COMPRESSED_BYTES,
            "compressed_within_promotion_client_cap": True,
            "pkgtar_max_package_file_bytes": MAX_UNCOMPRESSED_BYTES,
            "pkgtar_max_package_total_bytes": MAX_UNCOMPRESSED_BYTES,
            "largest_file_within_pkgtar_limit": True,
            "uncompressed_payload_within_pkgtar_limit": True,
            "release_size_limits_met": True,
            "release_scope": "development_validation_only_not_release_evidence",
        },
    }
    if archive_record != expected_archive_record:
        raise ValueError("evidence archive identity or size report mismatch")
    checks = evidence.get("checks")
    if checks != {"node_tests": "passed", "race": "passed", "development_archive_verified": True}:
        raise ValueError("evidence producer check results mismatch")
    protocol_reports = evidence.get("protocol_reports")
    if protocol_reports != {
        "protocol": {"ok": True, "required_count": 49, "errors": []},
        "no_match": {"ok": False, "errors": ["missing_root"]},
        "malformed_package_pass": {"ok": False, "errors": ["invalid_test_shape", "missing_package_pass"]},
        "invalid_action": {"ok": False, "errors": ["invalid_action"]},
    }:
        raise ValueError("evidence protocol outcome summary mismatch")

    bound_files = evidence.get("sanitized_evidence_sha256")
    if bound_files != SANITIZED_EVIDENCE_SHA256:
        raise ValueError("evidence sanitized file digest map mismatch")
    for name, expected_digest in SANITIZED_EVIDENCE_SHA256.items():
        if sha256(members[name]) != expected_digest:
            raise ValueError(f"evidence digest mismatch: {name}")
    if members["archive.sha256"] != (ARCHIVE_SHA256 + "\n").encode():
        raise ValueError("archive SHA-256 sidecar mismatch")
    if members["archive.name"] != (ARCHIVE_NAME + "\n").encode():
        raise ValueError("archive name sidecar mismatch")
    if members["evidence.sha256"] != (EVIDENCE_SHA256 + "  evidence.json\n").encode():
        raise ValueError("evidence SHA-256 sidecar mismatch")
    if members["license.sha256"] != (LICENSE_SHA256 + "\n").encode():
        raise ValueError("license notice sidecar mismatch")
    if members["sdk-record.sha256"] != (SDK_RECORD_SHA256 + "\n").encode():
        raise ValueError("SDK record sidecar mismatch")
    if members["race.txt"] != b"passed\n" or members["node-tests.txt"] != b"passed\n":
        raise ValueError("producer race or Node check did not pass")
    if _json_record(members["package-verifier.json"], "package-verifier.json") != {
        "kind": "plugin", "id": "kandev-plugin-oidc", "version": "0.1.0", "sha256": ARCHIVE_SHA256,
    }:
        raise ValueError("producer package verifier identity mismatch")

    metrics = _json_record(members["archive.metrics.json"], "archive.metrics.json")
    expected_metrics = {
        "compressed_bytes": ARCHIVE_BYTES,
        "compressed_within_promotion_client_cap": True,
        "development_only": True,
        "largest_file_within_pkgtar_limit": True,
        "largest_regular_file_bytes": 18_046_464,
        "pkgtar_max_package_file_bytes": MAX_UNCOMPRESSED_BYTES,
        "pkgtar_max_package_total_bytes": MAX_UNCOMPRESSED_BYTES,
        "promotion_client_max_bytes": MAX_COMPRESSED_BYTES,
        "regular_file_count": 8,
        "release_scope": "development_validation_only_not_release_evidence",
        "release_size_limits_met": True,
        "uncompressed_payload_bytes": ARCHIVE_UNCOMPRESSED_BYTES,
        "uncompressed_payload_within_pkgtar_limit": True,
    }
    if metrics != expected_metrics:
        raise ValueError("producer archive metrics mismatch")
    protocol = _json_record(members["protocol.json"], "protocol.json")
    _check_protocol_report(protocol, "protocol.json")
    negative_expected = {
        "no-match.json": ["missing_root"],
        "negative-malformed-package-pass.json": ["invalid_test_shape", "missing_package_pass"],
        "negative-invalid-action.json": ["invalid_action"],
    }
    for name, errors in negative_expected.items():
        report = _json_record(members[name], name)
        _check_negative_protocol_report(report, name, errors)


def _valid_executable(path: str, data: bytes) -> bool:
    if path.endswith("linux-amd64") or path.endswith("linux-arm64"):
        if len(data) < 20 or data[:4] != b"\x7fELF" or data[5] != 1:
            return False
        machine = int.from_bytes(data[18:20], "little")
        return machine == (62 if path.endswith("linux-amd64") else 183)
    if path.endswith("darwin-amd64") or path.endswith("darwin-arm64"):
        if len(data) < 8 or data[:4] != b"\xcf\xfa\xed\xfe":
            return False
        cputype = int.from_bytes(data[4:8], "little")
        return cputype == (0x01000007 if path.endswith("darwin-amd64") else 0x0100000C)
    if path.endswith("windows-amd64.exe"):
        if len(data) < 0x40 or data[:2] != b"MZ":
            return False
        offset = int.from_bytes(data[0x3C:0x40], "little")
        return offset + 6 <= len(data) and data[offset:offset + 4] == b"PE\0\0" and int.from_bytes(data[offset + 4:offset + 6], "little") == 0x8664
    return False


def _check_package_archive(data: bytes) -> None:
    if len(data) != ARCHIVE_BYTES or sha256(data) != ARCHIVE_SHA256:
        raise ValueError("validation archive bytes do not match the reviewed pin")
    if len(data) > MAX_COMPRESSED_BYTES:
        raise ValueError("validation archive exceeds compressed size limit")
    try:
        tar = tarfile.open(fileobj=io.BytesIO(data), mode="r:gz")
    except (OSError, tarfile.TarError) as error:
        raise ValueError("validation archive is not a valid gzip tar") from error
    payloads: dict[str, bytes] = {}
    with tar:
        members = tar.getmembers()
        names = [member.name for member in members]
        if len(names) != len(set(names)) or set(names) != set(PACKAGE_FILES):
            raise ValueError("validation archive package member inventory mismatch")
        total = 0
        for member in members:
            _check_path(member.name, "validation tar")
            if not member.isreg() or member.linkname:
                raise ValueError(f"validation tar member is not a regular file: {member.name}")
            expected_digest, expected_mode = PACKAGE_FILES[member.name]
            if member.mode & 0o7777 != expected_mode:
                raise ValueError(f"validation tar mode mismatch: {member.name}")
            if member.size < 0 or member.size > MAX_UNCOMPRESSED_BYTES:
                raise ValueError(f"validation tar member exceeds size limit: {member.name}")
            total += member.size
            if total > MAX_UNCOMPRESSED_BYTES:
                raise ValueError("validation tar exceeds uncompressed size limit")
            stream = tar.extractfile(member)
            if stream is None:
                raise ValueError(f"validation tar member cannot be read: {member.name}")
            with stream:
                content = stream.read(member.size + 1)
            if len(content) != member.size or sha256(content) != expected_digest:
                raise ValueError(f"validation tar member digest mismatch: {member.name}")
            payloads[member.name] = content
    if total != ARCHIVE_UNCOMPRESSED_BYTES:
        raise ValueError("validation archive uncompressed size mismatch")

    checksum_lines = payloads["checksums.txt"].decode("ascii").splitlines()
    expected_checksum_lines = [
        f"{digest}  {name}" for name, (digest, _) in PACKAGE_FILES.items() if name != "checksums.txt"
    ]
    if checksum_lines != expected_checksum_lines:
        raise ValueError("validation archive checksums.txt mismatch")
    manifest = payloads["manifest.yaml"].decode("utf-8")
    for expected in (
        "id: kandev-plugin-oidc",
        "api_version: 2",
        'version: "0.1.0"',
        'min_kandev_version: "0.110.0"',
        "auth_contract: 2",
        "auth: true",
    ):
        if expected not in manifest:
            raise ValueError(f"validation archive manifest is missing {expected!r}")
    for path in PACKAGE_FILES:
        if path.startswith("server/") and not _valid_executable(path, payloads[path]):
            raise ValueError(f"validation archive executable format mismatch: {path}")

    digest = hashlib.sha256()
    for path in sorted(payloads):
        encoded_path = path.encode("utf-8")
        content = payloads[path]
        digest.update(str(len(encoded_path)).encode() + b":" + encoded_path + b"\0")
        digest.update(str(len(content)).encode() + b"\0")
        digest.update(content)
    if "sha256:" + digest.hexdigest() != EXPECTED_TREE_DIGEST:
        raise ValueError("validation archive package tree digest mismatch")


def _validate_metadata(records: dict[str, dict[str, Any]]) -> None:
    run = records["run.json"]
    head_repository = run.get("head_repository")
    if not isinstance(head_repository, dict):
        raise ValueError("run metadata has no head repository object")
    if (
        run.get("id") != RUN_ID
        or run.get("run_attempt") != RUN_ATTEMPT
        or run.get("head_sha") != HEAD
        or run.get("event") != "pull_request"
        or run.get("status") != "completed"
        or run.get("conclusion") != "success"
        or not isinstance(run.get("path"), str)
        or ".github/workflows/ci.yml" not in run.get("path", "").split("@", 1)[0]
        or head_repository.get("id") != REPOSITORY_ID
        or head_repository.get("full_name") != REPOSITORY
    ):
        raise ValueError("run metadata does not match the pinned successful producer run")
    pull_requests = run.get("pull_requests")
    if not isinstance(pull_requests, list) or len(pull_requests) != 1 or not isinstance(pull_requests[0], dict):
        raise ValueError("run metadata does not match pinned plugin PR #2")
    pull_request = pull_requests[0]
    pull_head = pull_request.get("head_sha")
    if not isinstance(pull_head, str) and isinstance(pull_request.get("head"), dict):
        pull_head = pull_request["head"].get("sha")
    pull_base = pull_request.get("base_sha")
    if not isinstance(pull_base, str) and isinstance(pull_request.get("base"), dict):
        pull_base = pull_request["base"].get("sha")
    if (pull_request.get("number"), pull_head, pull_base) != (2, HEAD, BASE):
        raise ValueError("run metadata does not match pinned plugin PR #2")

    job = records["job.json"]
    if (
        job.get("id") != JOB_ID
        or job.get("run_id") != RUN_ID
        or job.get("run_attempt") != RUN_ATTEMPT
        or job.get("head_sha") != HEAD
        or job.get("status") != "completed"
        or job.get("conclusion") != "success"
    ):
        raise ValueError("job metadata does not match the pinned successful producer job")

    for artifact_id, expected in ARTIFACT_METADATA.items():
        artifact = records[f"{artifact_id}.json"]
        workflow_run = artifact.get("workflow_run")
        if not isinstance(workflow_run, dict):
            raise ValueError(f"artifact {artifact_id} has no workflow-run identity")
        if (
            artifact.get("id") != artifact_id
            or artifact.get("name") != expected["name"]
            or artifact.get("size_in_bytes") != expected["size"]
            or artifact.get("expired") is not False
            or workflow_run.get("id") != RUN_ID
            or workflow_run.get("head_sha") != HEAD
            or workflow_run.get("head_repository_id") != REPOSITORY_ID
            or workflow_run.get("repository_id") != REPOSITORY_ID
        ):
            raise ValueError(f"artifact {artifact_id} metadata does not match the pinned producer")


def _validate_artifact_bytes(artifact_id: int, data: bytes) -> None:
    expected = ARTIFACT_METADATA[artifact_id]
    if len(data) != expected["size"] or sha256(data) != expected["zip_sha256"]:
        raise ValueError(f"artifact {artifact_id} ZIP bytes do not match the reviewed pin")


def validate_input(input_dir: Path) -> bytes:
    if input_dir.is_symlink() or not input_dir.is_dir():
        raise ValueError("OIDC input must be a private regular directory")
    if input_dir.stat(follow_symlinks=False).st_mode & 0o077:
        raise ValueError("OIDC input directory permissions are not private")
    entries = list(os.scandir(input_dir))
    names = [entry.name for entry in entries]
    if len(names) != len(set(names)) or set(names) != set(INPUT_FILES):
        raise ValueError("OIDC input inventory must contain exactly four records and two archives")
    for entry in entries:
        if entry.is_symlink() or not entry.is_file(follow_symlinks=False):
            raise ValueError(f"OIDC input member is not a regular file: {entry.name}")
        if entry.stat(follow_symlinks=False).st_mode & 0o077:
            raise ValueError(f"OIDC input file permissions are not private: {entry.name}")

    records: dict[str, dict[str, Any]] = {}
    for name in ("run.json", "job.json", f"{ARCHIVE_ARTIFACT_ID}.json", f"{EVIDENCE_ARTIFACT_ID}.json"):
        records[name] = _json_record(_read_regular_file(input_dir / name, 1024 * 1024), name)
    _validate_metadata(records)

    zip_data: dict[int, bytes] = {}
    for artifact_id, expected in ARTIFACT_METADATA.items():
        name = f"{artifact_id}.zip"
        data = _read_regular_file(input_dir / name, MAX_COMPRESSED_BYTES)
        _validate_artifact_bytes(artifact_id, data)
        zip_data[artifact_id] = data
    _check_evidence_archive(zip_data[EVIDENCE_ARTIFACT_ID])
    validation_members = _zip_members(
        zip_data[ARCHIVE_ARTIFACT_ID], frozenset({ARCHIVE_NAME}), "validation artifact", MAX_COMPRESSED_BYTES
    )
    archive_bytes = validation_members[ARCHIVE_NAME]
    _check_package_archive(archive_bytes)
    return archive_bytes


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--input", type=Path, required=True)
    parser.add_argument("--output", type=Path, required=True)
    args = parser.parse_args(argv)
    try:
        archive_bytes = validate_input(args.input)
        if args.output.exists() or args.output.is_symlink():
            raise ValueError("output path already exists")
        args.output.parent.mkdir(parents=True, exist_ok=True)
        fd, temporary_name = tempfile.mkstemp(prefix=f".{args.output.name}.", suffix=".tmp", dir=args.output.parent)
        temporary = Path(temporary_name)
        try:
            with os.fdopen(fd, "wb") as stream:
                stream.write(archive_bytes)
                stream.flush()
                os.fsync(stream.fileno())
            os.replace(temporary, args.output)
            os.chmod(args.output, 0o600)
        except Exception:
            temporary.unlink(missing_ok=True)
            raise
        print(f"verified unchanged archive sha256={ARCHIVE_SHA256} bytes={ARCHIVE_BYTES}")
        return 0
    except (OSError, ValueError, tarfile.TarError, zipfile.BadZipFile) as error:
        print(f"OIDC archive verification failed: {error}", file=sys.stderr)
        return 1


if __name__ == "__main__":
    raise SystemExit(main())
