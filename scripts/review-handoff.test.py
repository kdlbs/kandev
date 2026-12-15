import hashlib
import json
from handoff_fixture import HandoffFixture
import unittest


class ReviewTest(HandoffFixture):
    def setUp(self):
        super().setUp()
        self.private = self.root / "private"
        self.private.mkdir()
        (self.root / ".git/info/exclude").write_text("/private/\n")
        self.report = self.private / "review.json"

    def artifact(self, name):
        path = self.private / name
        path.write_text("review " + name)
        return dict(path=str(path), sha256=hashlib.sha256(path.read_bytes()).hexdigest())

    def prepare(self, surfaces):
        self.scenario["surfaces"] = surfaces
        self.package(done=True)
        implementation = self.handoff()
        self.layouts = {
            key: dict(capture=self.artifact(key.replace("/", "-")), environment="emulated",
                      simplicity=dict(verdict="pass", reason="one tap"),
                      visual=dict(verdict="pass", reason="label fits"),
                      clipped=False, obstructed=False, reachable=True,
                      control_bottom=471, visible_bottom=544)
            for key in surfaces
        }
        self.case = dict(action="click Cancel", expected="closed", observed="closed",
                         verdict="pass", proof=self.artifact("flow"), layouts=self.layouts)
        self.data = dict(version=1, identity=implementation["identity"],
                         judgments={k: dict(verdict="pass", reason="confirmed by browser run")
                                    for k in ("correctness", "coverage", "regression", "evidence")},
                         orders={"01-check": {"cancel": self.case}},
                         probe=dict(order="01-check", scenario="cancel", action="press Escape",
                                    expected="draft retained", observed="title retained",
                                    verdict="pass", proof=self.artifact("escape")))

    def verify(self, ok=True):
        self.report.write_text(json.dumps(self.data))
        result = self.cli("review-handoff.py", self.folder, "--base", self.base,
                          "--report", self.report, ok=ok)
        self.assertEqual(result["action"], "approved" if ok else "blocked")

    def test_review_handoff(self):
        self.prepare([])
        self.verify()
        for field in list(self.data["judgments"]):
            value = self.data["judgments"].pop(field)
            self.verify(False)
            self.data["judgments"][field] = value
        probe = self.data.pop("probe")
        self.verify(False)
        self.data["probe"] = probe
        probe["proof"] = self.case["proof"]
        self.verify(False)
        probe["proof"] = self.artifact("escape")
        probe["action"] = self.scenario["action"]
        probe["expected"] = "no new task"
        probe["observed"] = "API count unchanged"
        self.verify()
        probe["observed"] = self.case["observed"]
        probe["expected"] = self.case["expected"]
        self.verify(False)
        probe["input"] = "a draft with two attachments"
        self.verify()
        probe["action"] = "press Escape"
        self.case["proof"] = dict(path=str(self.proof), sha256=hashlib.sha256(self.proof.read_bytes()).hexdigest())
        self.verify(False)
        self.case["proof"] = self.artifact("flow")
        self.source.write_text("another change")
        self.package(done=True)
        self.verify(False)
        self.data["identity"] = self.handoff()["identity"]
        self.verify()
        (self.private / "escape").write_text("different")
        self.verify(False)

    def test_strict_scope_and_malformed_report(self):
        self.prepare([])
        self.data["orders"]["unexpected"] = {}
        self.verify(False)
        del self.data["orders"]["unexpected"]
        self.report.write_text('{"version":1,' + json.dumps(self.data)[1:])
        result = self.cli("review-handoff.py", self.folder, "--base", self.base,
                          "--report", self.report, ok=False)
        self.assertIn("duplicate JSON field", str(result))
        self.data["probe"]["scenario"] = "missing"
        self.report.write_text(json.dumps(self.data))
        result = self.cli("review-handoff.py", self.folder, "--base", self.base,
                          "--report", self.report, ok=False)
        self.assertIn("probe: unknown scenario 01-check/missing", str(result))

    def test_layout_handoff(self):
        self.prepare(["desktop", "phone/overlay", "phone/resized"])
        overlay = self.layouts.pop("phone/overlay")
        self.verify(False)
        self.layouts["phone/overlay"] = overlay
        for field, value in [("control_bottom", 565), ("clipped", True), ("obstructed", True),
                             ("reachable", False), ("visual", {"verdict": "blocked", "reason": "not inspected"}),
                             ("simplicity", {"verdict": "fail", "reason": "buried"})]:
            previous = overlay[field]
            overlay[field] = value
            self.verify(False)
            overlay[field] = previous
        self.verify()
        self.case["findings"] = [dict(issue="covered Cancel", verdict="blocked", correction="moved footer",
                                      recheck="tapped Cancel above keyboard", proof=self.artifact("recheck"))]
        self.verify(False)
        self.case["findings"][0]["verdict"] = "pass"
        self.verify()


if __name__ == "__main__":
    unittest.main()
