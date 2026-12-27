import hashlib
import io
import json
import stat
import tempfile
import unittest
import warnings
import zipfile
from pathlib import Path
from unittest.mock import patch

import sso_oidc_archive as archive


def metadata_records():
    run = {
        "id": archive.RUN_ID,
        "run_attempt": archive.RUN_ATTEMPT,
        "head_sha": archive.HEAD,
        "event": "pull_request",
        "status": "completed",
        "conclusion": "success",
        "path": ".github/workflows/ci.yml",
        "head_repository": {"id": archive.REPOSITORY_ID, "full_name": archive.REPOSITORY},
        "pull_requests": [{"number": 2, "head_sha": archive.HEAD, "base_sha": archive.BASE}],
    }
    job = {
        "id": archive.JOB_ID,
        "run_id": archive.RUN_ID,
        "run_attempt": archive.RUN_ATTEMPT,
        "head_sha": archive.HEAD,
        "status": "completed",
        "conclusion": "success",
    }
    records = {"run.json": run, "job.json": job}
    for artifact_id, expected in archive.ARTIFACT_METADATA.items():
        records[f"{artifact_id}.json"] = {
            "id": artifact_id,
            "name": expected["name"],
            "size_in_bytes": expected["size"],
            "expired": False,
            "workflow_run": {
                "id": archive.RUN_ID,
                "head_sha": archive.HEAD,
                "head_repository_id": archive.REPOSITORY_ID,
                "repository_id": archive.REPOSITORY_ID,
            },
        }
    return records


def zip_bytes(entries):
    output = io.BytesIO()
    with zipfile.ZipFile(output, "w", compression=zipfile.ZIP_DEFLATED) as zipped:
        for name, content in entries:
            zipped.writestr(name, content)
    return output.getvalue()


class ArchiveMetadataTests(unittest.TestCase):
    def test_pinned_run_job_and_artifact_records_pass(self):
        archive._validate_metadata(metadata_records())

    def test_run_job_and_artifact_mutations_fail(self):
        mutations = (
            ("run.json", "id", 7),
            ("run.json", "run_attempt", 2),
            ("run.json", "head_sha", "0" * 40),
            ("run.json", "event", "push"),
            ("job.json", "id", 8),
            ("job.json", "run_id", 9),
            (f"{archive.ARCHIVE_ARTIFACT_ID}.json", "id", 10),
            (f"{archive.EVIDENCE_ARTIFACT_ID}.json", "expired", True),
        )
        for name, field, value in mutations:
            with self.subTest(name=name, field=field):
                records = metadata_records()
                records[name][field] = value
                with self.assertRaises(ValueError):
                    archive._validate_metadata(records)

    def test_metadata_rejects_repository_pull_request_and_artifact_identity_drift(self):
        mutations = (
            lambda records: records["run.json"]["head_repository"].__setitem__("id", 1),
            lambda records: records["run.json"]["pull_requests"][0].__setitem__("number", 3),
            lambda records: records["job.json"].__setitem__("conclusion", "failure"),
            lambda records: records[f"{archive.ARCHIVE_ARTIFACT_ID}.json"].__setitem__("name", "replacement"),
            lambda records: records[f"{archive.EVIDENCE_ARTIFACT_ID}.json"]["workflow_run"].__setitem__("head_sha", "0" * 40),
        )
        for mutate in mutations:
            records = metadata_records()
            mutate(records)
            with self.assertRaises(ValueError):
                archive._validate_metadata(records)


class ArchiveContainerTests(unittest.TestCase):
    def test_zip_reader_accepts_exact_regular_inventory(self):
        data = zip_bytes([("one", b"1"), ("two", b"2")])
        self.assertEqual({"one": b"1", "two": b"2"}, archive._zip_members(data, frozenset({"one", "two"}), "fixture", 10))

    def test_zip_reader_rejects_unexpected_and_duplicate_members(self):
        unexpected = zip_bytes([("one", b"1"), ("extra", b"2")])
        with self.assertRaisesRegex(ValueError, "inventory mismatch"):
            archive._zip_members(unexpected, frozenset({"one", "two"}), "fixture", 10)
        with warnings.catch_warnings():
            warnings.simplefilter("ignore", UserWarning)
            duplicate = zip_bytes([("one", b"1"), ("one", b"2")])
        with self.assertRaisesRegex(ValueError, "duplicate ZIP"):
            archive._zip_members(duplicate, frozenset({"one"}), "fixture", 10)

    def test_zip_reader_rejects_path_escape_link_and_oversize(self):
        traversal = zip_bytes([("../escape", b"x")])
        with self.assertRaisesRegex(ValueError, "unsafe archive path"):
            archive._zip_members(traversal, frozenset({"../escape"}), "fixture", 10)

        output = io.BytesIO()
        link_info = zipfile.ZipInfo("link")
        link_info.create_system = 3
        link_info.external_attr = (stat.S_IFLNK | 0o777) << 16
        with zipfile.ZipFile(output, "w") as zipped:
            zipped.writestr(link_info, "target")
        with self.assertRaisesRegex(ValueError, "not a regular file"):
            archive._zip_members(output.getvalue(), frozenset({"link"}), "fixture", 20)

        oversized = zip_bytes([("large", b"0123456789")])
        with self.assertRaisesRegex(ValueError, "exceeds size limit"):
            archive._zip_members(oversized, frozenset({"large"}), "fixture", 5)

    def test_input_directory_rejects_links_and_non_private_permissions(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory) / "input"
            root.mkdir(mode=0o700)
            for name in archive.INPUT_FILES:
                (root / name).write_bytes(b"not inspected")
                (root / name).chmod(0o600)
            target = root / next(iter(archive.INPUT_FILES))
            target.unlink()
            target.symlink_to(root / "missing")
            with self.assertRaisesRegex(ValueError, "not a regular file"):
                archive.validate_input(root)

        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory) / "input"
            root.mkdir(mode=0o755)
            with self.assertRaisesRegex(ValueError, "permissions are not private"):
                archive.validate_input(root)

    def test_input_directory_requires_exact_six_files(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory) / "input"
            root.mkdir(mode=0o700)
            for name in archive.INPUT_FILES:
                path = root / name
                path.write_bytes(b"not inspected")
                path.chmod(0o600)
            extra = root / "replacement.zip"
            extra.write_bytes(b"x")
            extra.chmod(0o600)
            with self.assertRaisesRegex(ValueError, "exactly four records and two archives"):
                archive.validate_input(root)

    def test_artifact_zip_bytes_require_exact_length_and_digest(self):
        payload = b"synthetic artifact zip"
        expected = {
            "name": "fixture",
            "size": len(payload),
            "zip_sha256": hashlib.sha256(payload).hexdigest(),
        }
        artifact_id = 123
        with patch.dict(archive.ARTIFACT_METADATA, {artifact_id: expected}, clear=False):
            archive._validate_artifact_bytes(artifact_id, payload)
            for label, changed in (
                ("truncated", payload[:-1]),
                ("appended", payload + b"x"),
                ("same-length", payload[:-1] + bytes([payload[-1] ^ 1])),
            ):
                with self.subTest(label=label), self.assertRaisesRegex(ValueError, "reviewed pin"):
                    archive._validate_artifact_bytes(artifact_id, changed)

    def test_pinned_buffer_rejects_truncation_append_and_same_length_trailer_change(self):
        original = b"synthetic pinned archive bytes"
        with patch.object(archive, "ARCHIVE_BYTES", len(original)), patch.object(
            archive, "ARCHIVE_SHA256", hashlib.sha256(original).hexdigest()
        ):
            with self.assertRaisesRegex(ValueError, "valid gzip tar"):
                archive._check_package_archive(original)
            for label, changed in (
                ("truncated", original[:-1]),
                ("appended", original + b"x"),
                ("trailer-changed", original[:-1] + bytes([original[-1] ^ 1])),
            ):
                with self.subTest(label=label), self.assertRaisesRegex(ValueError, "reviewed pin"):
                    archive._check_package_archive(changed)


class ProducerReportTests(unittest.TestCase):
    def test_protocol_report_requires_all_49_exact_names_and_one_pass_each(self):
        names = archive._required_protocol_names()
        self.assertEqual(49, len(names))
        self.assertEqual(len(names), len(set(names)))
        report = {
            "schema": 1,
            "commit": archive.HEAD,
            "package": "kandev-plugin-oidc/server",
            "sdk": "pluginsdk/v0.10.0",
            "required": names,
            "ok": True,
            "errors": [],
            "observed": {
                "package": {"run": 0, "pass": 1, "fail": 0, "skip": 0},
                "tests": {
                    name: {"run": 1, "terminals": {"pass": 1, "fail": 0, "skip": 0}, "terminal": "pass"}
                    for name in names
                },
            },
        }
        archive._check_protocol_report(report, "fixture")

        duplicate = dict(report, required=[*names, names[-1]])
        with self.assertRaisesRegex(ValueError, "required tests mismatch"):
            archive._check_protocol_report(duplicate, "fixture")
        missing = dict(report, observed={"package": report["observed"]["package"], "tests": {k: v for k, v in report["observed"]["tests"].items() if k != names[-1]}})
        with self.assertRaisesRegex(ValueError, "observed test set mismatch"):
            archive._check_protocol_report(missing, "fixture")

    def test_negative_report_identity_and_exact_diagnostic_are_checked(self):
        report = {
            "schema": 1,
            "commit": archive.HEAD,
            "package": "kandev-plugin-oidc/server",
            "sdk": "pluginsdk/v0.10.0",
            "ok": False,
            "errors": ["missing_root"],
        }
        archive._check_negative_protocol_report(report, "negative", ["missing_root"])
        report["errors"] = ["other"]
        with self.assertRaisesRegex(ValueError, "expected negative outcome mismatch"):
            archive._check_negative_protocol_report(report, "negative", ["missing_root"])

    def test_protocol_report_rejects_unhashable_required_name_without_crashing(self):
        names = archive._required_protocol_names()
        report = {
            "schema": 1,
            "commit": archive.HEAD,
            "package": "kandev-plugin-oidc/server",
            "sdk": "pluginsdk/v0.10.0",
            "required": [*names[:-1], {"name": names[-1]}],
            "ok": True,
            "errors": [],
            "observed": {
                "package": {"run": 0, "pass": 1, "fail": 0, "skip": 0},
                "tests": {},
            },
        }
        with self.assertRaisesRegex(ValueError, "required tests mismatch"):
            archive._check_protocol_report(report, "malformed protocol")


if __name__ == "__main__":
    unittest.main()
